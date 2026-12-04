package fs3

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"gitcode.com/opic-ontology/opic-techbase/internal/service/k8s"
	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

const installJobColumns = `id, k8s_cluster_id, cluster_pk, namespace, release_name, status, stage, message,
 log, params, created_by, COALESCE(started_at,'') AS started_at, COALESCE(finished_at,'') AS finished_at,
 COALESCE(created_at,'') AS created_at, COALESCE(updated_at,'') AS updated_at`

func helmPath() string {
	if p := strings.TrimSpace(os.Getenv("FS3_HELM_PATH")); p != "" {
		return p
	}
	if _, err := os.Stat("/app/bin/helm"); err == nil {
		return "/app/bin/helm"
	}
	return "helm"
}

func chartPath() string {
	if p := strings.TrimSpace(os.Getenv("FS3_CHART_PATH")); p != "" {
		return p
	}
	return "/app/charts/3fs/chart"
}

func manifestsPath() string {
	if p := strings.TrimSpace(os.Getenv("FS3_MANIFESTS_PATH")); p != "" {
		return p
	}
	return "/app/charts/3fs/manifests"
}

func installValuesPath() string {
	if p := strings.TrimSpace(os.Getenv("FS3_INSTALL_VALUES")); p != "" {
		return p
	}
	return ""
}

// InstallPlan 根据 K8s 集群生成 3FS 安装方案（含前置检查、命令清单）。
func InstallPlan(k8sID int64, params map[string]any) (map[string]any, error) {
	if _, err := k8sClusterGet(k8sID); err != nil {
		return nil, err
	}
	c, err := k8sConnector(k8sID)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	ns := strOf(params["namespace"])
	if ns == "" {
		ns = "3fs"
	}
	release := strOf(params["release_name"])
	if release == "" {
		release = "3fs"
	}

	preflight := map[string]any{}
	nodeOut, nodeErr := c.run("", "get", "nodes", "-o", "jsonpath={.items[*].metadata.name}")
	nodes := []string{}
	if nodeErr == nil {
		nodes = strings.Fields(nodeOut)
	}
	preflight["node_count"] = len(nodes)
	preflight["node_count_ok"] = len(nodes) >= 3
	preflight["node_names"] = nodes

	helmBin := helmPath()
	_, helmErr := os.Stat(helmBin)
	if helmBin == "helm" {
		_, helmErr = exec.LookPath("helm")
	}
	preflight["helm_available"] = helmErr == nil
	preflight["helm_path"] = helmBin

	chart := chartPath()
	_, chartErr := os.Stat(chart)
	preflight["chart_available"] = chartErr == nil
	preflight["chart_path"] = chart

	manifests := manifestsPath()
	_, manifestsErr := os.Stat(manifests)
	preflight["manifests_available"] = manifestsErr == nil
	preflight["manifests_path"] = manifests

	valuesFile := installValuesPath()
	if valuesFile != "" {
		if _, err := os.Stat(valuesFile); err != nil {
			valuesFile = ""
		}
	}

	warnings := []string{}
	if !preflight["node_count_ok"].(bool) {
		warnings = append(warnings, fmt.Sprintf("当前仅 %d 个节点，3FS HA 生产部署至少需要 3 个节点", len(nodes)))
	}
	if !preflight["helm_available"].(bool) {
		warnings = append(warnings, "未找到 helm 二进制，安装步骤将由平台生成命令，请手动执行")
	}
	if !preflight["chart_available"].(bool) {
		warnings = append(warnings, "未找到 3FS chart，请确认 FS3_CHART_PATH 或挂载 /app/charts/3fs/chart")
	}
	if !preflight["manifests_available"].(bool) {
		warnings = append(warnings, "未找到依赖 manifests，请确认 FS3_MANIFESTS_PATH 或挂载 /app/charts/3fs/manifests")
	}

	steps := []map[string]any{
		{"name": "节点准备确认", "manual": true,
			"description": "确认每节点已格式化并挂载 /mnt/data0、/mnt/data1；eRDMA 驱动 compat_mode=Y；fs.aio-max-nr >= 67108864"},
		{"name": "安装 local-path-provisioner", "command": fmt.Sprintf("kubectl apply -f %s/local-path-provisioner.yaml", manifests)},
		{"name": "安装 FDB CRD", "command": fmt.Sprintf("kubectl apply -f %s/fdb-operator/apps.foundationdb.org_foundationdbclusters.yaml", manifests)},
		{"name": "安装 FDB operator", "command": fmt.Sprintf("kubectl apply -f %s/fdb-operator.yaml", manifests)},
		{"name": "等待 FDB operator 就绪", "command": fmt.Sprintf("kubectl -n fdb wait --for=condition=ready pod -l app=fdb-kubernetes-operator-controller-manager --timeout=300s")},
		{"name": "安装 3FS", "command": fmt.Sprintf("helm install %s %s -n %s --create-namespace --timeout 30m", release, chart, ns)},
		{"name": "等待 admin-cli 就绪", "command": fmt.Sprintf("kubectl -n %s wait --for=condition=Ready pod %s --timeout=300s", ns, "admin-cli-3fs")},
		{"name": "自动纳管", "description": "平台将调用 3FS 纳管接口完成同步"},
	}
	if valuesFile != "" {
		steps[5]["command"] = fmt.Sprintf("helm install %s %s -n %s --create-namespace -f %s --timeout 30m", release, chart, ns, valuesFile)
	}

	return map[string]any{
		"k8s_cluster_id": k8sID,
		"namespace":      ns,
		"release_name":   release,
		"preflight":      preflight,
		"warnings":       warnings,
		"steps":          steps,
		"manual":         !preflight["helm_available"].(bool) || !preflight["chart_available"].(bool) || !preflight["manifests_available"].(bool),
	}, nil
}

// CreateInstallJob 创建异步安装任务并启动执行。
func CreateInstallJob(k8sID int64, params map[string]any, operator string) (map[string]any, error) {
	plan, err := InstallPlan(k8sID, params)
	if err != nil {
		return nil, err
	}
	if plan["manual"].(bool) {
		return nil, stateErr("环境缺少 helm/chart/manifests，无法自动执行，请参考 install-plan 手动安装")
	}
	if !plan["preflight"].(map[string]any)["node_count_ok"].(bool) {
		return nil, paramErr("节点数不足 3，不满足 3FS HA 安装条件")
	}

	ns := strOf(params["namespace"])
	if ns == "" {
		ns = "3fs"
	}
	release := strOf(params["release_name"])
	if release == "" {
		release = "3fs"
	}

	id, err := store.Exec(nil, `INSERT INTO biz_fs3_install_job
		(k8s_cluster_id, namespace, release_name, status, stage, message, params, created_by)
		VALUES ($1,$2,$3,'pending','pending','等待执行',$4,$5)`,
		k8sID, ns, release, jsonText(params), operator)
	if err != nil {
		return nil, err
	}
	go runInstallJob(id, k8sID, ns, release, params)
	return GetInstallJob(id)
}

// GetInstallJob 读取安装任务。
func GetInstallJob(id int64) (map[string]any, error) {
	row, err := store.One(nil, "SELECT "+installJobColumns+" FROM biz_fs3_install_job WHERE id=$1", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("安装任务不存在")
	}
	return scanInstallJob(row), nil
}

// ListInstallJobs 列出某 K8s 集群的安装任务。
func ListInstallJobs(k8sID int64, page, size int) (map[string]any, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 10
	}
	total, err := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_install_job WHERE k8s_cluster_id=$1", k8sID)
	if err != nil {
		return nil, err
	}
	rows, err := store.List(nil, "SELECT "+installJobColumns+" FROM biz_fs3_install_job WHERE k8s_cluster_id=$1 ORDER BY id DESC LIMIT $2 OFFSET $3",
		k8sID, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	list := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		list = append(list, scanInstallJob(r))
	}
	return map[string]any{"list": list, "total": total, "page": page, "size": size}, nil
}

func scanInstallJob(m map[string]any) map[string]any {
	return map[string]any{
		"id":             intOf(m["id"]),
		"k8s_cluster_id": intOf(m["k8s_cluster_id"]),
		"cluster_pk":     intOf(m["cluster_pk"]),
		"namespace":      strOf(m["namespace"]),
		"release_name":   strOf(m["release_name"]),
		"status":         strOf(m["status"]),
		"stage":          strOf(m["stage"]),
		"message":        strOf(m["message"]),
		"log":            strOf(m["log"]),
		"params":         strOf(m["params"]),
		"created_by":     strOf(m["created_by"]),
		"started_at":     strOf(m["started_at"]),
		"finished_at":    strOf(m["finished_at"]),
		"created_at":     strOf(m["created_at"]),
		"updated_at":     strOf(m["updated_at"]),
	}
}

func updateInstallJob(id int64, status, stage, message string) error {
	sets := "status=$1, stage=$2, message=$3, updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS')"
	args := []any{status, stage, message, id}
	if status == "running" {
		sets += ", started_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS')"
	}
	if status == "succeeded" || status == "failed" || status == "cancelled" {
		sets += ", finished_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS')"
	}
	_, err := store.Exec(nil, "UPDATE biz_fs3_install_job SET "+sets+" WHERE id=$4", args...)
	return err
}

func appendInstallJobLog(id int64, text string) {
	if text == "" {
		return
	}
	_, _ = store.Exec(nil, `UPDATE biz_fs3_install_job
		SET log = log || $1,
		    updated_at = to_char(now(),'YYYY-MM-DD HH24:MI:SS')
		WHERE id=$2`, text, id)
}

var installMu sync.Mutex

func runInstallJob(id, k8sID int64, ns, release string, params map[string]any) {
	installMu.Lock()
	defer installMu.Unlock()

	logf := func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		if !strings.HasSuffix(line, "\n") {
			line += "\n"
		}
		appendInstallJobLog(id, "["+nowText()+"] "+line)
	}
	fail := func(stage, msg string, err error) {
		if err != nil {
			msg = msg + ": " + err.Error()
		}
		logf("[失败] %s", msg)
		_ = updateInstallJob(id, "failed", stage, msg)
	}

	_ = updateInstallJob(id, "running", "preflight", "开始安装 3FS")
	logf("开始安装任务：k8s_cluster_id=%d namespace=%s release=%s", k8sID, ns, release)

	c, err := k8sConnector(k8sID)
	if err != nil {
		fail("preflight", "获取 K8s 凭据失败", err)
		return
	}
	defer c.Close()

	// 前置：节点数
	nodeOut, err := c.run("", "get", "nodes", "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		fail("preflight", "获取 K8s 节点失败", err)
		return
	}
	if len(strings.Fields(nodeOut)) < 3 {
		fail("preflight", "节点数不足 3，终止安装", nil)
		return
	}
	logf("前置检查通过：%d 个节点", len(strings.Fields(nodeOut)))

	manifests := manifestsPath()
	chart := chartPath()

	steps := []struct {
		name    string
		command []string
	}{
		{"apply local-path-provisioner", []string{"apply", "-f", manifests + "/local-path-provisioner.yaml"}},
		{"apply fdb cluster crd", []string{"apply", "-f", manifests + "/fdb-operator/apps.foundationdb.org_foundationdbclusters.yaml"}},
		{"apply fdb backup crd", []string{"apply", "-f", manifests + "/fdb-operator/apps.foundationdb.org_foundationdbbackups.yaml"}},
		{"apply fdb restore crd", []string{"apply", "-f", manifests + "/fdb-operator/apps.foundationdb.org_foundationdbrestores.yaml"}},
		{"apply fdb operator", []string{"apply", "-f", manifests + "/fdb-operator.yaml"}},
		{"wait fdb operator", []string{"-n", "fdb", "wait", "--for=condition=ready", "pod", "-l", "app=fdb-kubernetes-operator-controller-manager", "--timeout=300s"}},
		{"helm install 3fs", helmInstallArgs(release, chart, ns, params)},
		{"wait admin-cli", []string{"-n", ns, "wait", "--for=condition=Ready", "pod", "admin-cli-3fs", "--timeout=300s"}},
	}

	for _, step := range steps {
		_ = updateInstallJob(id, "running", step.name, "执行中: "+step.name)
		logf("执行: %s", step.name)
		var out string
		var err error
		if step.name == "helm install 3fs" {
			out, err = runHelmLong(c.kubeconfig, step.command, 40*time.Minute)
		} else {
			out, err = runKubectlLong(c.kubeconfig, step.command, 8*time.Minute)
		}
		if out != "" {
			logf("%s\n%s", step.name, out)
		}
		if err != nil {
			fail(step.name, step.name+" 失败", err)
			return
		}
	}

	_ = updateInstallJob(id, "running", "onboard", "安装完成，执行自动纳管")
	cluster, err := OnboardFromK8s(k8sID, ns, "admin-cli-3fs", "", "install-job")
	if err != nil {
		fail("onboard", "自动纳管失败", err)
		return
	}
	clusterPK := intOf(cluster["id"])
	_, _ = store.Exec(nil, "UPDATE biz_fs3_install_job SET cluster_pk=$1 WHERE id=$2", clusterPK, id)
	logf("自动纳管完成，3FS 集群 id=%d", clusterPK)
	_ = updateInstallJob(id, "succeeded", "done", "3FS 安装并纳管成功")
}

func helmInstallArgs(release, chart, ns string, params map[string]any) []string {
	args := []string{"install", release, chart, "-n", ns, "--create-namespace", "--timeout", "30m"}
	if valuesFile := installValuesPath(); valuesFile != "" {
		args = append(args, "-f", valuesFile)
	}
	if set := strOf(params["helm_set"]); set != "" {
		for _, kv := range strings.Split(set, ",") {
			kv = strings.TrimSpace(kv)
			if kv != "" {
				args = append(args, "--set", kv)
			}
		}
	}
	return args
}

func runKubectlLong(kubeconfig string, args []string, timeout time.Duration) (string, error) {
	return runCommand(kubeconfig, kubectlPath(), args, timeout)
}

func runHelmLong(kubeconfig string, args []string, timeout time.Duration) (string, error) {
	return runCommand(kubeconfig, helmPath(), args, timeout)
}

func runCommand(kubeconfig, binary string, args []string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmdArgs := append([]string{"--kubeconfig", kubeconfig}, args...)
	cmd := exec.CommandContext(ctx, binary, cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return stdout.String(), fmt.Errorf("执行超时")
	}
	out := stdout.String()
	if stderr.Len() > 0 {
		out += "\nSTDERR:\n" + stderr.String()
	}
	return out, err
}

// k8sClusterGet 是 k8s.ClusterGet 的本地封装，用于确认集群存在。
func k8sClusterGet(id int64) (map[string]any, error) {
	return k8s.ClusterGet(id)
}
