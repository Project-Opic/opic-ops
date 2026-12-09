package fs3

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gitcode.com/opic-ontology/opic-techbase/internal/service/k8s"
	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

var (
	numericIDPattern  = regexp.MustCompile(`^[0-9]+$`)
	devicePathPattern = regexp.MustCompile(`^/dev/[A-Za-z0-9._/-]+$`)
	mountPathPattern  = regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`)
	fsTypePattern     = regexp.MustCompile(`^[a-z0-9]+$`)
	// commandTokenPattern 用于替换进 admin_cli 模板的字符串，禁止空白与引号，避免拆分参数或注入新命令。
	commandTokenPattern = regexp.MustCompile(`^[^\s'"]+$`)
	// shellSafeTokenPattern 用于 pod/sh 执行模式下的 {pool_name} 替换，白名单更严格，防止命令注入。
	shellSafeTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

func requireNumericID(name, value string) error {
	if !numericIDPattern.MatchString(value) {
		return paramErr(name + " 必须是数字")
	}
	return nil
}

// AddNodeLifecycle registers a node into 3FS topology, and optionally kicks off a K8s add_worker task.
// This is a high-risk operation and is kept behind manual confirmation.
func AddNodeLifecycle(clusterID int64, data map[string]any, operator string) (map[string]any, error) {
	cluster, err := rawCluster(clusterID)
	if err != nil {
		return nil, err
	}
	nodeID := strings.TrimSpace(strOf(data["node_id"]))
	nodeType := strings.TrimSpace(strOf(data["node_type"]))
	if nodeID == "" {
		return nil, paramErr("node_id 不能为空")
	}
	if err := requireNumericID("node_id", nodeID); err != nil {
		return nil, err
	}
	allowed := map[string]bool{"MGMTD": true, "META": true, "STORAGE": true, "CLIENT": true}
	if !allowed[nodeType] {
		return nil, paramErr("node_type 必须是 MGMTD/META/STORAGE/CLIENT 之一")
	}

	// 先完成 K8s 扩容任务创建，避免 3FS 已注册但 K8s 节点未加入造成半成品。
	var deploymentID int64
	if machineID := intOf(data["machine_id"]); machineID > 0 {
		k8sID := intOf(cluster["k8s_cluster_id"])
		if k8sID <= 0 {
			return nil, stateErr("该 3FS 集群未关联 K8s 集群，无法创建 add_worker 扩容任务")
		}
		dep, depErr := createAddWorkerTask(k8sID, machineID, operator)
		if dep != nil {
			deploymentID = intOf(dep["id"])
		}
		if depErr != nil {
			audit(clusterID, "node:lifecycle:add:k8s", nodeID, "failed", truncate(depErr.Error(), 400), operator)
			return nil, depErr
		}
		audit(clusterID, "node:lifecycle:add:k8s", nodeID, "success", fmt.Sprintf("创建 K8s 扩容任务 #%d", deploymentID), operator)
	}

	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	out, err := c.admin(fmt.Sprintf("register-node %s %s", nodeID, nodeType))
	if err != nil {
		audit(clusterID, "node:lifecycle:add", nodeID, "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), "encounter error") {
			err := stateErr(strings.TrimSpace(line))
			audit(clusterID, "node:lifecycle:add", nodeID, "failed", truncate(line, 400), operator)
			return nil, err
		}
	}
	audit(clusterID, "node:lifecycle:add", nodeID, "success", truncate(out, 400), operator)

	_, _ = SyncCluster(clusterID)
	result := map[string]any{"node_id": nodeID, "action": "register", "output": truncate(out, 2000)}
	if deploymentID > 0 {
		result["k8s_deployment_id"] = deploymentID
	}
	return result, nil
}

// RemoveNodeLifecycle evicts targets, unregisters the node from 3FS, and optionally removes it from K8s.
// This is a high-risk operation and is kept behind manual confirmation.
func RemoveNodeLifecycle(clusterID int64, nodeID string, removeFromK8s bool, confirmNodeID, operator string) (map[string]any, error) {
	cluster, err := rawCluster(clusterID)
	if err != nil {
		return nil, err
	}
	if err := requireNumericID("node_id", nodeID); err != nil {
		return nil, err
	}
	node, err := store.One(nil, `SELECT node_id, node_type, hostname FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, notFound("节点")
	}
	nodeType := strOf(node["node_type"])
	hostname := strOf(node["hostname"])
	if strings.TrimSpace(confirmNodeID) != nodeID {
		audit(clusterID, "node:lifecycle:remove", nodeID, "rejected", "确认节点 ID 不匹配，操作未执行", operator)
		return nil, paramErr("请输入正确的节点 ID 以确认销毁")
	}
	if nodeType == "MGMTD" {
		audit(clusterID, "node:lifecycle:remove", nodeID, "rejected", "MGMTD 节点不允许直接销毁", operator)
		return nil, stateErr("MGMTD 节点承载集群管理服务，不能直接销毁；请先完成 mgmtd 迁移并调整配置")
	}

	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	// 1. Evict all targets on this node to avoid data unavailability.
	targets, _ := store.List(nil,
		`SELECT target_id FROM biz_fs3_target WHERE cluster_pk=$1 AND node_id=$2 ORDER BY target_id`,
		clusterID, nodeID)
	evicted := []string{}
	failed := []string{}
	for _, t := range targets {
		tid := strOf(t["target_id"])
		// Best-effort offline first, then force remove.
		_, _ = c.admin(fmt.Sprintf("offline-target --node-id %s --target-id %s --force", nodeID, tid))
		if _, err := c.admin(fmt.Sprintf("remove-target --node-id %s --target-id %s --force", nodeID, tid)); err != nil {
			failed = append(failed, tid)
			audit(clusterID, "target:remove", tid, "failed", truncate(err.Error(), 400), operator)
		} else {
			evicted = append(evicted, tid)
			audit(clusterID, "target:remove", tid, "success", "节点销毁前驱逐目标", operator)
		}
	}

	// 2. 若有目标未能移除，中止注销，避免留下无法调度的数据。
	if len(failed) > 0 {
		audit(clusterID, "node:lifecycle:remove", nodeID, "failed",
			fmt.Sprintf("%d 个目标移除失败，已中止注销：%s", len(failed), strings.Join(failed, ",")), operator)
		return nil, stateErr(fmt.Sprintf("有 %d 个目标移除失败（%s），已中止注销；请先排查目标状态后重试",
			len(failed), strings.Join(failed, ",")))
	}

	// 3. Unregister node from 3FS.
	out, err := c.admin(fmt.Sprintf("unregister-node %s %s", nodeID, nodeType))
	if err != nil {
		audit(clusterID, "node:lifecycle:remove", nodeID, "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), "encounter error") {
			err := stateErr(strings.TrimSpace(line))
			audit(clusterID, "node:lifecycle:remove", nodeID, "failed", truncate(line, 400), operator)
			return nil, err
		}
	}
	audit(clusterID, "node:lifecycle:remove", nodeID, "success", truncate(out, 400), operator)

	result := map[string]any{
		"node_id":      nodeID,
		"action":       "unregister",
		"output":       truncate(out, 2000),
		"evicted":      evicted,
		"evict_failed": failed,
	}

	// 4. Optionally remove from K8s.
	if removeFromK8s {
		if hostname == "" {
			result["k8s_remove_error"] = "节点 hostname 为空，无法定位 K8s node"
			audit(clusterID, "node:lifecycle:remove:k8s", nodeID, "failed", "节点 hostname 为空，跳过 K8s 移除", operator)
		} else if k8sID := intOf(cluster["k8s_cluster_id"]); k8sID > 0 {
			k8sOut, k8sErr := removeK8sNode(k8sID, hostname)
			if k8sErr != nil {
				audit(clusterID, "node:lifecycle:remove:k8s", nodeID, "failed", truncate(k8sErr.Error(), 400), operator)
				result["k8s_remove_error"] = truncate(k8sErr.Error(), 400)
			} else {
				audit(clusterID, "node:lifecycle:remove:k8s", nodeID, "success", truncate(k8sOut, 400), operator)
				result["k8s_output"] = truncate(k8sOut, 2000)
			}
		} else {
			result["k8s_remove_skipped"] = "该 3FS 集群未关联 K8s 集群"
		}
	}

	_, _ = SyncCluster(clusterID)
	return result, nil
}

// diskChainSlot 是一条待加入 chain table 的新 target。
type diskChainSlot struct {
	ChainID  string
	TargetID string
}

// 3FS 标准 target id 编码规则（deploy/data_placement/src/setup/gen_chain_table.py）：
// targetId = ((prefix * 1e6 + nodeId) * 1000 + (diskIndex+1)) * 100 + (targetIndex+1)
const (
	targetIDPrefixUnit = 100_000_000_000
	targetIDNodeUnit   = 100_000
	targetIDDiskUnit   = 100
)

func formatTargetID(prefix, nodeID, diskIndex, targetIndex int64) string {
	return strconv.FormatInt(((prefix*1_000_000+nodeID)*1_000+(diskIndex+1))*100+(targetIndex+1), 10)
}

// parseTargetID 解出标准 target id；不符合标准编码的历史手工 ID 返回 ok=false。
func parseTargetID(id string) (prefix, nodeID, diskIndex, targetIndex int64, ok bool) {
	v, err := strconv.ParseInt(id, 10, 64)
	if err != nil || v <= 0 {
		return 0, 0, 0, 0, false
	}
	prefix = v / targetIDPrefixUnit
	nodeID = (v / targetIDNodeUnit) % 1_000_000
	diskIndex = (v/targetIDDiskUnit)%1_000 - 1
	targetIndex = v%100 - 1
	if diskIndex < 0 || targetIndex < 0 {
		return 0, 0, 0, 0, false
	}
	return prefix, nodeID, diskIndex, targetIndex, true
}

// chainDiskIndex 从 chain id 中解出磁盘序号：
// chainId = (chainIdPrefix * 1000 + diskIndex+1) * 100000 + chainIndex。
func chainDiskIndex(chainID string) (int64, bool) {
	v, err := strconv.ParseInt(chainID, 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	diskIndex := (v/100_000)%1_000 - 1
	if diskIndex < 0 {
		return 0, false
	}
	return diskIndex, true
}

// planDiskChainSlots 为一颗新磁盘/新节点规划 target：
//   - 只考察 chain id 中磁盘序号与 diskIndex 相同的 chain；
//   - 跳过已包含该节点副本的 chain（重复执行时幂等跳过）；
//   - target id 按集群既有标准编码分配，并避开该节点该磁盘已使用的序号。
//
// 返回空列表表示所有相关 chain 都已有该节点副本，直接 create-targets 重建即可。
func planDiskChainSlots(c *connector, nodeID string, diskIndex int64) ([]diskChainSlot, error) {
	nodeNum, err := strconv.ParseInt(nodeID, 10, 64)
	if err != nil || nodeNum <= 0 {
		return nil, paramErr("node_id 必须是正整数")
	}
	out, err := c.admin("list-chains")
	if err != nil {
		return nil, err
	}
	var prefix int64 = 1
	prefixFound := false
	used := map[int64]bool{}
	candidates := make([]string, 0, 32)
	for _, ch := range parseChains(out) {
		d, ok := chainDiskIndex(ch.ChainID)
		if !ok || d != int64(diskIndex) {
			continue
		}
		hasNode := false
		for _, raw := range ch.Targets {
			tid := strings.TrimSpace(raw)
			if i := strings.IndexByte(tid, '('); i >= 0 {
				tid = tid[:i]
			}
			p, n, dd, idx, ok := parseTargetID(tid)
			if !ok {
				continue
			}
			if !prefixFound {
				prefix, prefixFound = p, true
			}
			if n == nodeNum && dd == int64(diskIndex) {
				hasNode = true
				used[idx] = true
			}
		}
		if !hasNode {
			candidates = append(candidates, ch.ChainID)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	sort.Strings(candidates)
	slots := make([]diskChainSlot, 0, len(candidates))
	next := int64(0)
	for _, chainID := range candidates {
		for used[next] {
			next++
		}
		if next >= 100 {
			return nil, stateErr("该磁盘可用的 target 序号已耗尽（每个磁盘最多 99 个）")
		}
		slots = append(slots, diskChainSlot{
			ChainID:  chainID,
			TargetID: formatTargetID(prefix, nodeNum, int64(diskIndex), next),
		})
		used[next] = true
		next++
	}
	return slots, nil
}

// addDiskChainSlots 把规划好的 target 写入 chain table；必须早于 create-targets，
// 否则 create-targets 遍历不到这些 target。
func addDiskChainSlots(c *connector, slots []diskChainSlot) error {
	for _, slot := range slots {
		out, err := c.admin(fmt.Sprintf("update-chain --mode add %s %s", slot.ChainID, slot.TargetID))
		if err != nil {
			return err
		}
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(strings.ToLower(line), "encounter error") {
				return stateErr(strings.TrimSpace(line))
			}
		}
	}
	return nil
}

// AddDiskLifecycle formats and mounts a disk on the storage node, then creates targets via admin_cli.
func AddDiskLifecycle(clusterID int64, data map[string]any, operator string) (map[string]any, error) {
	cluster, err := rawCluster(clusterID)
	if err != nil {
		return nil, err
	}
	nodeID := strings.TrimSpace(strOf(data["node_id"]))
	diskIndex := intOf(data["disk_index"])
	device := strings.TrimSpace(strOf(data["device"]))
	fsType := strings.ToLower(strings.TrimSpace(strOf(data["filesystem"])))
	mountPath := strings.TrimSpace(strOf(data["mount_path"]))
	confirmDevice := strings.TrimSpace(strOf(data["confirm_device"]))
	target := fmt.Sprintf("%s-disk%d", nodeID, diskIndex)

	if nodeID == "" {
		return nil, paramErr("node_id 不能为空")
	}
	if err := requireNumericID("node_id", nodeID); err != nil {
		return nil, err
	}
	if diskIndex < 0 {
		return nil, paramErr("disk_index 不能为负数")
	}
	if device == "" {
		return nil, paramErr("device 不能为空")
	}
	if !devicePathPattern.MatchString(device) {
		return nil, paramErr("device 必须是 /dev/ 下的合法路径")
	}
	if strings.Contains(device, "..") {
		return nil, paramErr("device 不能包含 .. 路径段")
	}
	if fsType == "" {
		fsType = "ext4"
	}
	if !fsTypePattern.MatchString(fsType) {
		return nil, paramErr("filesystem 只能包含小写字母和数字")
	}
	if mountPath == "" {
		mountPath = fmt.Sprintf("/mnt/data%d", diskIndex)
	}
	if !mountPathPattern.MatchString(mountPath) {
		return nil, paramErr("mount_path 必须是绝对路径，且只能包含字母、数字、. _ / -")
	}
	if strings.Contains(mountPath, "..") {
		return nil, paramErr("mount_path 不能包含 .. 路径段")
	}
	if confirmDevice != device {
		audit(clusterID, "disk:lifecycle:format", target, "rejected", "确认设备路径不匹配，操作未执行", operator)
		return nil, paramErr("请再次输入正确的设备路径以确认格式化")
	}

	// Find the storage pod running on this node (hostname matches node hostname).
	node, err := store.One(nil, `SELECT hostname, node_type FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, notFound("节点")
	}
	if nodeType := strOf(node["node_type"]); nodeType != "STORAGE" {
		return nil, stateErr("只有 STORAGE 节点可以执行磁盘格式化")
	}
	hostname := strOf(node["hostname"])
	if hostname == "" {
		return nil, stateErr("节点 hostname 为空，无法定位存储 Pod")
	}

	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	podName, err := findStoragePod(c, hostname)
	if err != nil {
		return nil, err
	}

	// 已挂载到目标路径时跳过格式化，避免重复执行时误删数据；挂载到其他路径则直接拒绝。
	script := fmt.Sprintf(`set -e
mkdir -p %[1]s
mounted_at="$(findmnt -rn -S %[2]s -o TARGET | head -n1)"
if [ -n "$mounted_at" ]; then
  if [ "$mounted_at" != %[1]s ]; then
    echo "device %[2]s is already mounted at $mounted_at" >&2
    exit 3
  fi
  echo "already mounted at %[1]s, skip mkfs"
else
  %[3]s
  mount -t %[4]s %[2]s %[1]s
  echo OK
fi`, mountPath, device, mkfsCommand(fsType, device), fsType)

	formatOut, formatErr := c.execPodTimeout(podName, 10*time.Minute, "sh", "-c", script)
	if formatErr != nil {
		audit(clusterID, "disk:lifecycle:format", target, "failed", truncate(formatErr.Error(), 400), operator)
		return nil, fmt.Errorf("格式化/挂载失败: %v (output: %s)", formatErr, truncate(formatOut, 400))
	}
	audit(clusterID, "disk:lifecycle:format", target, "success", truncate(formatOut, 400), operator)

	// create-targets 只遍历已经存在于 chain table/routing info 的 target。新节点/新磁盘
	// 需要先按标准 ID 规则把目标加入对应 chain，再创建；重复执行时已加入的 chain 会被跳过。
	slots, err := planDiskChainSlots(c, nodeID, diskIndex)
	if err != nil {
		audit(clusterID, "disk:lifecycle:plan-targets", target, "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	if len(slots) > 0 {
		if err := addDiskChainSlots(c, slots); err != nil {
			audit(clusterID, "disk:lifecycle:update-chain", target, "failed", truncate(err.Error(), 400), operator)
			return nil, err
		}
		audit(clusterID, "disk:lifecycle:update-chain", target, "success",
			fmt.Sprintf("已将 %d 个 target 加入 chain table", len(slots)), operator)
	}

	out, err := c.admin(fmt.Sprintf("create-targets --node-id %s --disk-index %d --allow-existing-target", nodeID, diskIndex))
	if err != nil {
		audit(clusterID, "disk:lifecycle:create-targets", target, "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	if !strings.Contains(out, "succeeded") {
		audit(clusterID, "disk:lifecycle:create-targets", target, "failed", "create-targets 未创建任何目标: "+truncate(out, 300), operator)
		return nil, stateErr("create-targets 未创建任何目标，请检查节点配置、路由信息与 chain table 是否包含该磁盘的 target")
	}
	audit(clusterID, "disk:lifecycle:create-targets", target, "success", truncate(out, 400), operator)

	_, _ = SyncCluster(clusterID)
	return map[string]any{
		"node_id":       nodeID,
		"disk_index":    diskIndex,
		"device":        device,
		"mount_path":    mountPath,
		"chain_updates": len(slots),
		"format_out":    truncate(formatOut, 1000),
		"output":        truncate(out, 2000),
	}, nil
}

// mkfsCommand 针对常见文件系统拼接非交互式格式化命令。
func mkfsCommand(fsType, device string) string {
	switch fsType {
	case "xfs":
		return fmt.Sprintf("mkfs.xfs -f %s", device)
	case "btrfs":
		return fmt.Sprintf("mkfs.btrfs -f %s", device)
	case "ext2", "ext3", "ext4":
		return fmt.Sprintf("mkfs.%s -F %s", fsType, device)
	default:
		return fmt.Sprintf("mkfs -t %s %s", fsType, device)
	}
}

// DestroyPoolLifecycle removes a pool registration after cleaning its chain table.
// Upstream admin_cli has no built-in chain table delete command, so an environment-specific
// command must be provided via FS3_DROP_CHAIN_TABLE_CMD; without it the destroy is refused and
// callers should use the metadata-only delete path instead.
func DestroyPoolLifecycle(poolID int64, confirmName, operator string) (map[string]any, error) {
	pool, err := store.One(nil, `SELECT id, cluster_pk, name, chain_table_id, chain_table_version FROM biz_fs3_pool WHERE id=$1`, poolID)
	if err != nil {
		return nil, err
	}
	if pool == nil {
		return nil, notFound("存储池")
	}
	clusterID := intOf(pool["cluster_pk"])
	cluster, err := rawCluster(clusterID)
	if err != nil {
		return nil, err
	}

	chainTableID := intOf(pool["chain_table_id"])
	chainTableVersion := intOf(pool["chain_table_version"])
	poolName := strOf(pool["name"])

	if strings.TrimSpace(confirmName) != poolName {
		audit(clusterID, "pool:lifecycle:destroy", poolName, "rejected", "确认存储池名称不匹配，操作未执行", operator)
		return nil, paramErr("请输入正确的存储池名称以确认销毁")
	}

	// 同一个 chain table 可能被多个业务存储池登记，必须确保没有其他池仍引用它。
	if chainTableID > 0 {
		others, err := store.Count(nil, `SELECT COUNT(*) FROM biz_fs3_pool
			WHERE cluster_pk=$1 AND chain_table_id=$2 AND id<>$3`, clusterID, chainTableID, poolID)
		if err != nil {
			return nil, err
		}
		if others > 0 {
			return nil, stateErr(fmt.Sprintf("chain table #%d 仍被另外 %d 个存储池引用，请先处理这些登记", chainTableID, others))
		}
	}

	result := map[string]any{
		"pool_id": poolID, "pool_name": poolName,
		"chain_table_id": chainTableID, "chain_table_version": chainTableVersion,
		"admin_cli_executed": false,
	}

	tpl := strings.TrimSpace(getConfig("FS3_DROP_CHAIN_TABLE_CMD"))
	if chainTableID > 0 {
		if tpl == "" {
			audit(clusterID, "pool:lifecycle:destroy", poolName, "rejected",
				"未配置 FS3_DROP_CHAIN_TABLE_CMD，拒绝销毁", operator)
			return nil, stateErr("未配置 FS3_DROP_CHAIN_TABLE_CMD，无法销毁 chain table；如只需删除平台登记，请使用「删除」操作")
		}
		if strings.Contains(tpl, "{pool_name}") && !commandTokenPattern.MatchString(poolName) {
			return nil, paramErr("存储池名称包含空格或引号，无法安全替换进 FS3_DROP_CHAIN_TABLE_CMD")
		}
		c, err := newConnector(cluster)
		if err != nil {
			return nil, err
		}
		cmd := expandDropChainTableCommand(tpl, chainTableID, chainTableVersion, poolName)
		// 执行器二选一：默认经 admin_cli stdin 执行；配置 FS3_DROP_CHAIN_TABLE_POD 后
		// 改为在该 Pod 内以 sh -c 执行（用于 fdbcli 等环境专用工具）。
		podName := strings.TrimSpace(getConfig("FS3_DROP_CHAIN_TABLE_POD"))
		executor := dropChainTableExecutor(podName)
		var out string
		var runErr error
		if podName != "" {
			if strings.Contains(tpl, "{pool_name}") && !shellSafeTokenPattern.MatchString(poolName) {
				c.Close()
				return nil, paramErr("存储池名称包含 shell 特殊字符，无法安全替换进 FS3_DROP_CHAIN_TABLE_CMD")
			}
			// FDB 协调器可能瞬时不可达（环境抖动）：超时/失败后重试一次。
			// clearrange 幂等，重复执行无副作用。
			out, runErr = c.execPodTimeout(podName, 120*time.Second, "sh", "-c", cmd)
			if runErr != nil || strings.Contains(strings.ToLower(out), "drop_chain_table_failed") {
				time.Sleep(5 * time.Second)
				out, runErr = c.execPodTimeout(podName, 120*time.Second, "sh", "-c", cmd)
			}
		} else {
			out, runErr = c.admin(cmd)
		}
		c.Close()
		if runErr != nil {
			audit(clusterID, "pool:lifecycle:destroy", poolName, "failed", truncate(runErr.Error(), 400), operator)
			return nil, runErr
		}
		if strings.Contains(strings.ToLower(out), "encounter error") ||
			strings.Contains(strings.ToLower(out), "drop_chain_table_failed") ||
			strings.Contains(strings.ToLower(out), "unsupported_id") {
			audit(clusterID, "pool:lifecycle:destroy", poolName, "failed", truncate(out, 400), operator)
			return nil, stateErr(strings.TrimSpace(out))
		}
		result["admin_cli_executed"] = true
		result["executor"] = executor
		result["admin_cli_output"] = truncate(out, 2000)
		audit(clusterID, "pool:lifecycle:destroy", poolName, "success", truncate(out, 400), operator)
	} else {
		audit(clusterID, "pool:lifecycle:destroy", poolName, "success",
			"存储池未绑定 chain table，仅删除平台元数据", operator)
	}

	if err := DeletePool(poolID); err != nil {
		return nil, err
	}

	_, _ = SyncCluster(clusterID)
	return result, nil
}

// expandDropChainTableCommand 支持 {chain_table_id} / {version} / {pool_name} 占位符。
func expandDropChainTableCommand(tpl string, chainTableID, chainTableVersion int64, poolName string) string {
	cmd := strings.ReplaceAll(tpl, "{chain_table_id}", fmt.Sprint(chainTableID))
	cmd = strings.ReplaceAll(cmd, "{version}", fmt.Sprint(chainTableVersion))
	cmd = strings.ReplaceAll(cmd, "{pool_name}", poolName)
	return cmd
}

// dropChainTableExecutor 返回销毁命令的执行器标识：配置 Pod 时为 pod:<name>，否则为 admin_cli。
func dropChainTableExecutor(podName string) string {
	if name := strings.TrimSpace(podName); name != "" {
		return "pod:" + name
	}
	return "admin_cli"
}

// createAddWorkerTask creates a K8s deployment task to add a worker node.
func createAddWorkerTask(k8sID, machineID int64, operator string) (map[string]any, error) {
	machine, err := k8s.MachineGet(machineID)
	if err != nil {
		return nil, err
	}
	k8sCluster, err := k8s.ClusterGet(k8sID)
	if err != nil {
		return nil, err
	}
	clusterSlug := strings.TrimSpace(strOf(k8sCluster["slug"]))
	if clusterSlug == "" {
		// 导入集群可能没有 slug；cluster_name 字段通常就是 kubeasz 目录名。
		clusterSlug = strings.TrimSpace(strOf(k8sCluster["cluster_name"]))
	}
	if clusterSlug == "" {
		// 若机器已绑定到某个集群目录，则以机器绑定为准。
		clusterSlug = strings.TrimSpace(strOf(machine["cluster_name"]))
	}
	if clusterSlug == "" {
		return nil, stateErr("K8s 集群缺少 kubeasz slug，无法执行 add-node；请确认集群由平台部署或机器已绑定集群")
	}
	if machineCluster := strings.TrimSpace(strOf(machine["cluster_name"])); machineCluster != "" && machineCluster != clusterSlug {
		return nil, stateErr(fmt.Sprintf("机器已归属集群 %s，与目标 K8s 集群 %s 不一致", machineCluster, clusterSlug))
	}
	machineName := strOf(machine["name"])
	if machineName == "" {
		machineName = fmt.Sprintf("%d", machineID)
	}
	data := map[string]any{
		"name":                             fmt.Sprintf("扩容节点 %s", machineName),
		"slug":                             fmt.Sprintf("aw-%s-%s", strconv.FormatInt(machineID, 36), strconv.FormatInt(time.Now().UnixNano(), 36)),
		"task_type":                        "add_worker",
		"execution_mode":                   "native",
		"machine_ids":                      []int64{machineID},
		"cluster_id":                       k8sID,
		"cluster_slug":                     clusterSlug,
		fmt.Sprintf("roles_%d", machineID): []string{"node"},
	}
	dep, err := k8s.DeploymentCreate(data)
	if err != nil {
		return nil, err
	}
	id := intOf(dep["id"])
	if err := k8s.DeploymentStart(id); err != nil {
		return dep, err
	}
	return dep, nil
}

// removeK8sNode drains and deletes a K8s node by name.
func removeK8sNode(k8sID int64, nodeName string) (string, error) {
	c, err := k8sConnector(k8sID)
	if err != nil {
		return "", err
	}
	defer c.Close()

	var out strings.Builder
	drain, err := c.run("", "drain", nodeName, "--ignore-daemonsets", "--delete-emptydir-data", "--force", "--timeout=300s")
	if err != nil {
		return out.String(), fmt.Errorf("drain 失败: %v: %s", err, truncate(drain, 400))
	}
	out.WriteString(drain)

	del, err := c.run("", "delete", "node", nodeName, "--wait=false")
	if err != nil {
		return out.String(), fmt.Errorf("delete node 失败: %v: %s", err, truncate(del, 400))
	}
	out.WriteString(del)
	return out.String(), nil
}

// findStoragePod returns the name of the storage pod running on the given K8s node.
func findStoragePod(c *connector, nodeName string) (string, error) {
	ns := strOf(c.cluster["namespace"])
	if ns == "" {
		ns = "3fs"
	}
	label := strings.TrimSpace(os.Getenv("FS3_STORAGE_POD_LABEL"))
	if label == "" {
		label = "app.kubernetes.io/component=storage"
	}

	type podItem struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			NodeName string `json:"nodeName"`
		} `json:"spec"`
	}
	type podList struct {
		Items []podItem `json:"items"`
	}
	load := func(args ...string) (*podList, error) {
		out, err := c.run("", args...)
		if err != nil {
			return nil, err
		}
		var list podList
		if err := json.Unmarshal([]byte(out), &list); err != nil {
			return nil, err
		}
		return &list, nil
	}

	list, err := load("-n", ns, "get", "pods", "-l", label, "-o", "json")
	if err != nil {
		return "", fmt.Errorf("无法列出 storage pod: %v", err)
	}
	pick := func(items []podItem) string {
		for _, p := range items {
			if p.Spec.NodeName == nodeName {
				return p.Metadata.Name
			}
		}
		return ""
	}
	if name := pick(list.Items); name != "" {
		return name, nil
	}

	// 不同 Chart 的标签可能不同：标签未命中时退回按 Pod 名称匹配（通常形如 storage-xxxx）。
	list, err = load("-n", ns, "get", "pods", "-o", "json")
	if err != nil {
		return "", fmt.Errorf("无法列出 pods: %v", err)
	}
	for _, p := range list.Items {
		if p.Spec.NodeName == nodeName && strings.Contains(strings.ToLower(p.Metadata.Name), "storage") {
			return p.Metadata.Name, nil
		}
	}
	return "", fmt.Errorf("在节点 %s 上未找到 storage pod", nodeName)
}

// getConfig reads an environment variable (placeholder for a real config service).
func getConfig(key string) string {
	return os.Getenv(key)
}
