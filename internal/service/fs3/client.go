package fs3

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"gitcode.com/opic-ontology/opic-techbase/internal/service/k8s"
	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

var colRe = regexp.MustCompile(`\s{2,}`)

type connector struct {
	cluster    map[string]any
	kubeconfig string
	tmpFile    string
	kubectl    string
}

func kubectlPath() string {
	if p := strings.TrimSpace(os.Getenv("FS3_KUBECTL_PATH")); p != "" {
		return p
	}
	if _, err := os.Stat("/app/bin/kubectl"); err == nil {
		return "/app/bin/kubectl"
	}
	return "kubectl"
}

func writeTempKubeconfig(plain string) (string, error) {
	f, err := os.CreateTemp("", "fs3-kubeconfig-*.yaml")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(plain); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	f.Close()
	_ = os.Chmod(f.Name(), 0o600)
	return f.Name(), nil
}

func kubeconfigFromK8sCluster(k8sID int64) (string, error) {
	if k8sID <= 0 {
		return "", stateErr("未关联 K8s 集群")
	}
	m, err := k8s.RevealKubeconfig(k8sID)
	if err != nil {
		return "", err
	}
	plain := strOf(m["kubeconfig"])
	if strings.TrimSpace(plain) == "" {
		return "", stateErr("K8s 集群凭据为空")
	}
	return writeTempKubeconfig(plain)
}

func newConnector(cluster map[string]any) (*connector, error) {
	c := &connector{cluster: cluster, kubectl: kubectlPath()}
	path := strOf(cluster["kubeconfig_path"])
	if enc := strOf(cluster["kubeconfig_encrypted"]); enc != "" {
		ci := cipher()
		if ci == nil {
			return nil, stateErr("未配置 SECRET_KEY，无法解密 kubeconfig")
		}
		plain := ci.Decrypt(enc)
		if strings.TrimSpace(plain) == "" {
			return nil, stateErr("kubeconfig 解密失败")
		}
		f, err := writeTempKubeconfig(plain)
		if err != nil {
			return nil, err
		}
		c.kubeconfig = f
		c.tmpFile = f
	} else if k8sID := intOf(cluster["k8s_cluster_id"]); k8sID > 0 {
		f, err := kubeconfigFromK8sCluster(k8sID)
		if err != nil {
			return nil, err
		}
		c.kubeconfig = f
		c.tmpFile = f
	} else {
		if path == "" {
			return nil, stateErr("未配置 kubeconfig，请先接入集群")
		}
		if _, err := os.Stat(path); err != nil {
			return nil, stateErr("kubeconfig 不可读: " + path)
		}
		c.kubeconfig = path
	}
	return c, nil
}

func (c *connector) Close() {
	if c.tmpFile != "" {
		_ = os.Remove(c.tmpFile)
	}
}

func (c *connector) run(stdin string, args ...string) (string, error) {
	return c.runTimeout(45*time.Second, stdin, args...)
}

// runTimeout 与 run 相同，但允许调用方指定更长的超时（例如 mkfs 可能耗时数分钟）。
func (c *connector) runTimeout(timeout time.Duration, stdin string, args ...string) (string, error) {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	requestTimeout := timeout - 5*time.Second
	if requestTimeout < 5*time.Second {
		requestTimeout = timeout
	}
	cmdArgs := append([]string{
		"--kubeconfig", c.kubeconfig,
		fmt.Sprintf("--request-timeout=%ds", int(requestTimeout.Seconds())),
	}, args...)
	cmd := exec.CommandContext(ctx, c.kubectl, cmdArgs...)
	// 始终显式提供 stdin（空串即立即 EOF）：kubectl exec -i 场景下远端进程
	// （如 fdbcli/sh）会等 stdin 关闭后才退出，继承进程 stdin 可能永不 EOF 造成挂起。
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("执行超时（%s）: kubectl %s", timeout, strings.Join(args, " "))
	}
	out := stdout.String()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(out)
		}
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return out, fmt.Errorf("kubectl 执行失败: %v: %s", err, msg)
	}
	return out, nil
}

func (c *connector) admin(cmds ...string) (string, error) {
	ns := strOf(c.cluster["namespace"])
	if ns == "" {
		ns = "3fs"
	}
	pod := strOf(c.cluster["admin_pod"])
	if pod == "" {
		pod = "admin-cli-3fs"
	}
	cfg := strOf(c.cluster["admin_config"])
	if cfg == "" {
		cfg = "/etc/3fs/admin_cli.toml"
	}
	clusterID := strOf(c.cluster["cluster_id"])
	if clusterID == "" {
		clusterID = "containerized"
	}
	args := []string{
		"-n", ns,
		"exec", "-i", pod,
		"--", "admin_cli",
		"--cfg=" + cfg,
		"--config.cluster_id=" + clusterID,
	}
	return c.run(strings.Join(cmds, "\n")+"\n", args...)
}

// execPod 在指定 Pod 内执行一次性命令（用于采集磁盘容量）。
func (c *connector) execPod(pod string, command ...string) (string, error) {
	return c.execPodTimeout(pod, 20*time.Second, command...)
}

// execPodTimeout 是 execPod 的可控超时版本，磁盘格式化等长任务使用更长的超时。
// 必须带 -i 且 runTimeout 会提供显式 stdin EOF：否则远端命令（fdbcli/sh 等）执行完
// 会阻塞等待 stdin 关闭，表现为 kubectl exec 挂起直至超时。
func (c *connector) execPodTimeout(pod string, timeout time.Duration, command ...string) (string, error) {
	ns := strOf(c.cluster["namespace"])
	if ns == "" {
		ns = "3fs"
	}
	args := []string{"-n", ns, "exec", "-i", pod, "--"}
	args = append(args, command...)
	return c.runTimeout(timeout, "", args...)
}

func tableRows(out string) [][]string {
	rows := make([][]string, 0, 64)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "IBDevice") || strings.Contains(trimmed, "ThreadPoolGroup") ||
			strings.Contains(trimmed, "Encounter error") || strings.Contains(trimmed, "Unknown method") {
			continue
		}
		rows = append(rows, colRe.Split(trimmed, -1))
	}
	return rows
}

// ---------- admin_cli 输出解析 ----------

type fsNode struct {
	NodeID, NodeType, Status, Hostname, Pid, Tags, Heartbeat, ConfigVersion, ReleaseVersion string
}

func parseNodes(out string) []fsNode {
	rows := tableRows(out)
	nodes := make([]fsNode, 0, len(rows))
	for i, r := range rows {
		if i == 0 || len(r) < 9 || r[0] == "Id" {
			continue
		}
		nodes = append(nodes, fsNode{
			NodeID: r[0], NodeType: r[1], Status: r[2], Hostname: r[3], Pid: r[4],
			Tags: r[5], Heartbeat: r[6], ConfigVersion: r[7], ReleaseVersion: r[8],
		})
	}
	return nodes
}

type fsChain struct {
	ChainID      string
	Version      int64
	Status       string
	ReferencedBy int64
	Preferred    string
	Targets      []string
}

func parseChains(out string) []fsChain {
	rows := tableRows(out)
	chains := make([]fsChain, 0, len(rows))
	for i, r := range rows {
		if i == 0 || len(r) < 5 || r[0] == "ChainId" {
			continue
		}
		targets := append([]string{}, r[5:]...)
		chains = append(chains, fsChain{
			ChainID: r[0], ReferencedBy: mustInt(r[1]), Version: mustInt(r[2]), Status: r[3],
			Preferred: r[4], Targets: targets,
		})
	}
	return chains
}

type fsTarget struct {
	TargetID, ChainID, Role, PublicState, LocalState, NodeID string
	DiskIndex                                                int64
	UsedSize                                                 int64
}

func parseTargets(out string) []fsTarget {
	rows := tableRows(out)
	targets := make([]fsTarget, 0, len(rows))
	for i, r := range rows {
		if i == 0 || len(r) < 8 || r[0] == "TargetId" {
			continue
		}
		targets = append(targets, fsTarget{
			TargetID: r[0], ChainID: r[1], Role: r[2], PublicState: r[3], LocalState: r[4],
			NodeID: r[5], DiskIndex: mustInt(r[6]), UsedSize: mustInt(r[7]),
		})
	}
	return targets
}

type fsChainTable struct {
	ID       int64
	Version  int64
	ChainNum int64
	Replicas int64
	Desc     string
}

func parseChainTables(out string) []fsChainTable {
	rows := tableRows(out)
	outRows := make([]fsChainTable, 0, len(rows))
	for i, r := range rows {
		if i == 0 || r[0] == "ChainTableId" || len(r) < 4 {
			continue
		}
		desc := ""
		if len(r) > 4 {
			desc = strings.Join(r[4:], "  ")
		}
		outRows = append(outRows, fsChainTable{
			ID: mustInt(r[0]), Version: mustInt(r[1]), ChainNum: mustInt(r[2]), Replicas: mustInt(r[3]), Desc: desc,
		})
	}
	return outRows
}

type fsDisk struct {
	NodeID     string
	DiskIndex  int64
	MountPath  string
	Device     string
	Filesystem string
	Capacity   int64
	Used       int64
	Available  int64
	UsagePct   float64
}

func parseDF(nodeID, out string) []fsDisk {
	disks := make([]fsDisk, 0, 8)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "IBDevice") {
			continue
		}
		r := strings.Fields(line)
		if len(r) < 6 || r[0] == "Filesystem" {
			continue
		}
		mount := r[5]
		idx := int64(0)
		if strings.HasPrefix(mount, "/mnt/data") {
			if n, err := strconv.ParseInt(strings.TrimPrefix(mount, "/mnt/data"), 10, 64); err == nil {
				idx = n
			}
		}
		capBytes, _ := strconv.ParseInt(r[1], 10, 64)
		usedBytes, _ := strconv.ParseInt(r[2], 10, 64)
		availBytes, _ := strconv.ParseInt(r[3], 10, 64)
		pct := 0.0
		if capBytes > 0 {
			pct = float64(usedBytes) * 100 / float64(capBytes)
		}
		disks = append(disks, fsDisk{
			NodeID: nodeID, DiskIndex: idx, MountPath: mount, Device: r[0], Filesystem: r[0],
			Capacity: capBytes, Used: usedBytes, Available: availBytes, UsagePct: pct,
		})
	}
	return disks
}

func mustInt(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func diskStatus(pct float64) string {
	switch {
	case pct >= 95:
		return "critical"
	case pct >= 85:
		return "warning"
	default:
		return "healthy"
	}
}

// ---------- 同步 ----------

type syncCounts struct {
	Nodes, StorageNodes, Targets, Chains, Clients int64
	TotalCapacity, UsedCapacity                   int64
	OfflineTargets, UnhealthyChains               int64
	NodeRows                                      []fsNode
	Disks                                         []fsDisk
	ChainTables                                   []fsChainTable
	ChainsRows                                    []fsChain
	TargetRows                                    []fsTarget
}

func collect(cluster map[string]any) (*syncCounts, error) {
	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	out, err := c.admin("list-nodes")
	if err != nil {
		return nil, err
	}
	nodes := parseNodes(out)
	if len(nodes) == 0 {
		return nil, fmt.Errorf("list-nodes 无有效数据")
	}
	sc := &syncCounts{Nodes: int64(len(nodes)), NodeRows: nodes}
	storageHosts := map[string]string{}
	for _, n := range nodes {
		if n.NodeType == "STORAGE" {
			sc.StorageNodes++
			storageHosts[n.NodeID] = n.Hostname
		}
	}

	out, err = c.admin("list-chains")
	if err != nil {
		return nil, err
	}
	sc.ChainsRows = parseChains(out)
	sc.Chains = int64(len(sc.ChainsRows))
	for _, ch := range sc.ChainsRows {
		if ch.Status != "SERVING" {
			sc.UnhealthyChains++
		}
	}

	out, err = c.admin("list-chain-tables")
	if err != nil {
		return nil, err
	}
	sc.ChainTables = parseChainTables(out)

	out, err = c.admin("list-targets")
	if err != nil {
		return nil, err
	}
	sc.TargetRows = parseTargets(out)
	sc.Targets = int64(len(sc.TargetRows))
	for _, t := range sc.TargetRows {
		if t.PublicState != "SERVING" || t.LocalState != "UPTODATE" {
			sc.OfflineTargets++
		}
	}

	if out, err = c.admin("list-clients"); err == nil {
		rows := tableRows(out)
		if len(rows) > 1 {
			sc.Clients = int64(len(rows) - 1)
		}
	}

	// 磁盘容量：逐个 storage Pod 执行 df（Pod 名与节点 hostname 一致）。
	for nodeID, host := range storageHosts {
		if host == "" {
			continue
		}
		out, err := c.execPod(host, "sh", "-c", "df -B1 /mnt/data0 /mnt/data1 2>/dev/null")
		if err != nil {
			continue
		}
		for _, d := range parseDF(nodeID, out) {
			sc.TotalCapacity += d.Capacity
			sc.UsedCapacity += d.Used
			sc.Disks = append(sc.Disks, d)
		}
	}
	return sc, nil
}

// SyncCluster 采集一次 3FS 实时状态并落快照。
func SyncCluster(id int64) (map[string]any, error) {
	cluster, err := rawCluster(id)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	sc, err := collect(cluster)
	if err != nil {
		_, _ = store.Exec(nil, `UPDATE biz_fs3_cluster SET status='unavailable', last_test_status='failed',
			last_test_message=$1, last_tested_at=$2, updated_at=$2 WHERE id=$3`, truncate(err.Error(), 280), nowText(), id)
		return nil, err
	}
	if err := persistSnapshot(id, sc); err != nil {
		return nil, err
	}
	latency := time.Since(start).Milliseconds()
	_, err = store.Exec(nil, `UPDATE biz_fs3_cluster SET status='available', last_test_status='success',
		last_test_message=$1, last_tested_at=$2, last_synced_at=$2, node_count=$3, storage_node_count=$4,
		target_count=$5, chain_count=$6, client_count=$7, total_capacity_bytes=$8, used_capacity_bytes=$9,
		updated_at=$2 WHERE id=$10`,
		fmt.Sprintf("同步成功，耗时 %dms", latency), nowText(), sc.Nodes, sc.StorageNodes, sc.Targets,
		sc.Chains, sc.Clients, sc.TotalCapacity, sc.UsedCapacity, id)
	if err != nil {
		return nil, err
	}
	_, _ = store.Exec(nil, `INSERT INTO biz_fs3_metric
		(cluster_pk, collected_at, node_count, storage_node_count, target_count, chain_count, client_count,
		 total_capacity_bytes, used_capacity_bytes, offline_target_count, unhealthy_chain_count)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		id, nowText(), sc.Nodes, sc.StorageNodes, sc.Targets, sc.Chains, sc.Clients,
		sc.TotalCapacity, sc.UsedCapacity, sc.OfflineTargets, sc.UnhealthyChains)
	return GetCluster(id)
}

func persistSnapshot(id int64, sc *syncCounts) error {
	return store.DB.Transaction(func(tx *gorm.DB) error {
		for _, sql := range []string{
			"DELETE FROM biz_fs3_node WHERE cluster_pk=$1",
			"DELETE FROM biz_fs3_chain WHERE cluster_pk=$1",
			"DELETE FROM biz_fs3_chain_table WHERE cluster_pk=$1",
			"DELETE FROM biz_fs3_target WHERE cluster_pk=$1",
			"DELETE FROM biz_fs3_disk WHERE cluster_pk=$1",
		} {
			if _, err := store.Exec(tx, sql, id); err != nil {
				return err
			}
		}
		now := nowText()
		for _, n := range sc.NodeRows {
			if _, err := store.Exec(tx, `INSERT INTO biz_fs3_node
				(cluster_pk,node_id,node_type,status,hostname,pid,tags,last_heartbeat,config_version,release_version,updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
				id, n.NodeID, n.NodeType, n.Status, n.Hostname, n.Pid, n.Tags, n.Heartbeat, n.ConfigVersion, n.ReleaseVersion, now); err != nil {
				return err
			}
		}
		for _, ch := range sc.ChainsRows {
			if _, err := store.Exec(tx, `INSERT INTO biz_fs3_chain
				(cluster_pk,chain_id,chain_version,status,referenced_by,preferred_order,targets,updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				id, ch.ChainID, ch.Version, ch.Status, ch.ReferencedBy, ch.Preferred, strings.Join(ch.Targets, " "), now); err != nil {
				return err
			}
		}
		for _, ct := range sc.ChainTables {
			if _, err := store.Exec(tx, `INSERT INTO biz_fs3_chain_table
				(cluster_pk,chain_table_id,version,chain_count,replica_count,description,updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7)`,
				id, ct.ID, ct.Version, ct.ChainNum, ct.Replicas, ct.Desc, now); err != nil {
				return err
			}
		}
		for _, t := range sc.TargetRows {
			if _, err := store.Exec(tx, `INSERT INTO biz_fs3_target
				(cluster_pk,target_id,chain_id,role,public_state,local_state,node_id,disk_index,used_size,updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
				id, t.TargetID, t.ChainID, t.Role, t.PublicState, t.LocalState, t.NodeID, t.DiskIndex, t.UsedSize, now); err != nil {
				return err
			}
		}
		type diskKey struct {
			node string
			disk int64
		}
		targetCounts := map[diskKey][2]int64{}
		for _, t := range sc.TargetRows {
			k := diskKey{t.NodeID, t.DiskIndex}
			v := targetCounts[k]
			v[0]++
			if t.PublicState == "SERVING" && t.LocalState == "UPTODATE" {
				v[1]++
			}
			targetCounts[k] = v
		}
		for _, d := range sc.Disks {
			tc := targetCounts[diskKey{d.NodeID, d.DiskIndex}]
			if _, err := store.Exec(tx, `INSERT INTO biz_fs3_disk
				(cluster_pk,node_id,disk_index,mount_path,device,filesystem,capacity_bytes,used_bytes,
				 available_bytes,usage_pct,status,target_count,serving_count,updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
				id, d.NodeID, d.DiskIndex, d.MountPath, d.Device, d.Filesystem, d.Capacity, d.Used,
				d.Available, d.UsagePct, diskStatus(d.UsagePct), tc[0], tc[1], now); err != nil {
				return err
			}
		}
		return nil
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
