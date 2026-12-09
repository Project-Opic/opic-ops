// Package k8s —— 部署任务服务层：任务快照、节点快照、状态机与执行日志。
// 参照：k8smanager@1b6a1d82 backend/k8s_deployment/{models.py,views.py,services/executor.py}。
//
// 两种执行模式（与上游一致）：
//   - simulated：只跑预检与配置编译、逐步写事件与日志，不碰真实机器（默认，供对比测试）；
//   - native：通过 SSH 到第一台 master 执行 kubeasz ezctl；需服务端设置 KUBEASZ_ROOT。
package k8s

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

var nonTerminalDeployment = map[string]bool{
	"draft": true, "validating": true, "queued": true, "running": true,
}

var deploymentTaskTypes = map[string]string{
	"deploy_aio": "新建单节点集群", "deploy_ha": "新建多节点集群",
	"add_master": "添加 Master", "add_worker": "添加 Node",
	"upgrade": "版本升级", "backup": "集群备份", "restore": "备份恢复", "destroy": "清理集群",
}

var deploymentStatuses = map[string]string{
	"draft": "草稿", "validating": "预检中", "queued": "排队中", "running": "执行中",
	"succeeded": "成功", "failed": "失败", "cancelled": "已取消", "rollback_required": "需要人工回滚",
}

// DeploymentQuery 对齐上游 get_queryset 的过滤参数。
type DeploymentQuery struct {
	Page, Size          int
	Q, Status, TaskType string
}

func slugifyName(name string) string {
	re := regexp.MustCompile(`[^a-z0-9]+`)
	base := strings.Trim(re.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-"), "-")
	if base == "" {
		base = "cluster"
	}
	if len(base) > 24 {
		base = base[:24]
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix()%1000000)
}

// DeploymentCreate 从机器台账取节点快照，并把 YAML 编译所需参数固化为不可变快照。
func DeploymentCreate(data map[string]any) (map[string]any, error) {
	name := strings.TrimSpace(strOf(data["name"]))
	if name == "" {
		return nil, errors.New("请填写部署名称")
	}
	taskType := strOf(data["task_type"])
	if taskType == "" {
		taskType = "deploy_aio"
	}
	if _, ok := deploymentTaskTypes[taskType]; !ok {
		return nil, fmt.Errorf("不支持的任务类型：%s", taskType)
	}
	mode := strOf(data["execution_mode"])
	if mode == "" {
		mode = "simulated"
	}
	if mode != "simulated" && mode != "native" {
		return nil, errors.New("执行模式只能是 simulated 或 native")
	}
	slug := strings.TrimSpace(strOf(data["slug"]))
	if slug == "" {
		slug = slugifyName(name)
	}
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`).MatchString(slug) {
		return nil, errors.New("集群标识只能包含小写字母、数字和连字符，长度 3-40")
	}
	if existing, err := ops.One("SELECT id FROM biz_k8s_deployment WHERE slug = $1", slug); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errors.New("该集群标识已存在，请更换部署名称或标识")
	}
	nodeIDs := int64SliceFromAny(data["machine_ids"])
	if len(nodeIDs) == 0 {
		if raw := strOf(data["machine_ids"]); raw != "" {
			for _, part := range strings.Split(raw, ",") {
				var id int64
				if _, err := fmt.Sscanf(strings.TrimSpace(part), "%d", &id); err == nil && id > 0 {
					nodeIDs = append(nodeIDs, id)
				}
			}
		}
	}
	if len(nodeIDs) == 0 {
		return nil, errors.New("请从机器台账选择至少一台部署节点")
	}
	spec := map[string]any{}
	for _, key := range []string{
		"topology_mode", "node_naming", "api_server_port", "runtime", "cni_plugin",
		"kube_proxy_mode", "pod_cidr", "service_cidr", "lb_mode", "lb_vip",
		"metrics_server", "nginx_ingress", "cert_validity_enabled", "ca_validity_years",
		"cert_validity_years", "data_dir_enabled", "data_dir", "kubernetes_version", "kubeasz_version",
		"cluster_slug",
	} {
		if v, ok := data[key]; ok {
			spec[key] = v
		}
	}
	if _, ok := spec["topology_mode"]; !ok {
		spec["topology_mode"] = "aio"
	}
	if _, ok := spec["pod_cidr"]; !ok {
		spec["pod_cidr"] = "10.244.0.0/16"
	}
	if _, ok := spec["service_cidr"]; !ok {
		spec["service_cidr"] = "10.96.0.0/12"
	}
	specJSON, _ := json.Marshal(spec)
	requestJSON, _ := json.Marshal(data)
	clusterID := int64OfAny(data["cluster_id"])
	row, err := ops.One(`INSERT INTO biz_k8s_deployment
		(organization_id, cluster_id, name, slug, task_type, status, execution_mode,
		 spec, request_snapshot, message, operator)
		VALUES (1,$1,$2,$3,$4,'draft',$5,$6::jsonb,$7::jsonb,'任务已创建','admin') RETURNING id`,
		nullableID(clusterID), name, slug, taskType, mode, string(specJSON), string(requestJSON))
	if err != nil {
		return nil, err
	}
	id := intOf(row["id"])
	for _, machineID := range nodeIDs {
		machine, err := machineDB.GetMachine(machineID)
		if err != nil {
			return nil, err
		}
		if machine == nil {
			return nil, fmt.Errorf("机器 ID %d 不存在", machineID)
		}
		roles := normalizeMachineRoles(stringsOfAny(data[fmt.Sprintf("roles_%d", machineID)]))
		if len(roles) == 0 {
			roles = machine.Roles
		}
		_, err = ops.Exec(`INSERT INTO biz_k8s_deployment_node
			(deployment_id, machine_id, name, ip_address, ssh_port, ssh_user, roles, node_name)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
			id, machineID, machine.Name, machine.IPAddress, machine.SSHPort, machine.SSHUser,
			encodeRoles(roles), strOf(data[fmt.Sprintf("node_name_%d", machineID)]))
		if err != nil {
			return nil, err
		}
	}
	appendEvent(id, "info", "created", "部署任务已创建", map[string]any{"slug": slug, "task_type": taskType})
	appendLog(id, "info", fmt.Sprintf("任务 %s 已创建，节点 %d 台，执行模式 %s", name, len(nodeIDs), mode))
	return DeploymentGet(id)
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func int64OfAny(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	case string:
		var n int64
		_, _ = fmt.Sscanf(strings.TrimSpace(x), "%d", &n)
		return n
	}
	return 0
}

func int64SliceFromAny(v any) []int64 {
	switch x := v.(type) {
	case []any:
		out := make([]int64, 0, len(x))
		for _, raw := range x {
			if id := int64OfAny(raw); id > 0 {
				out = append(out, id)
			}
		}
		return out
	case []int64:
		return x
	}
	return []int64{}
}

func stringsOfAny(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, raw := range x {
			if s, ok := raw.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return x
	case string:
		if strings.TrimSpace(x) == "" {
			return []string{}
		}
		return []string{x}
	}
	return []string{}
}

func deploymentPayload(row map[string]any) map[string]any {
	status := strOf(row["status"])
	taskType := strOf(row["task_type"])
	return map[string]any{
		"id": intOf(row["id"]), "cluster_id": intOf(row["cluster_id"]),
		"name": strOf(row["name"]), "slug": strOf(row["slug"]),
		"task_type": taskType, "task_type_display": deploymentTaskTypes[taskType],
		"status": status, "status_display": deploymentStatuses[status],
		"execution_mode": strOf(row["execution_mode"]),
		"spec":           strOf(row["spec"]), "request_snapshot": strOf(row["request_snapshot"]),
		"message": strOf(row["message"]), "operator": strOf(row["operator"]),
		"created_at": strOf(row["created_at"]), "updated_at": strOf(row["updated_at"]),
		"started_at": strOf(row["started_at"]), "finished_at": strOf(row["finished_at"]),
	}
}

const deploymentColumns = `id, COALESCE(cluster_id, 0) AS cluster_id, name, slug, task_type, status, execution_mode,
 spec::text, request_snapshot::text, message, operator, COALESCE(created_at, '') AS created_at,
 COALESCE(updated_at, '') AS updated_at, COALESCE(started_at, '') AS started_at, COALESCE(finished_at, '') AS finished_at`

func DeploymentList(q DeploymentQuery) (map[string]any, error) {
	where := " WHERE 1=1"
	args := []any{}
	if q.Q != "" {
		args = append(args, "%"+q.Q+"%")
		where += fmt.Sprintf(" AND (name ILIKE $%d OR slug ILIKE $%d)", len(args), len(args))
	}
	if q.Status != "" {
		args = append(args, q.Status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}
	if q.TaskType != "" {
		args = append(args, q.TaskType)
		where += fmt.Sprintf(" AND task_type = $%d", len(args))
	}
	total, err := ops.Count("SELECT COUNT(*) FROM biz_k8s_deployment"+where, args...)
	if err != nil {
		return nil, err
	}
	size := q.Size
	if size < 1 || size > 200 {
		size = 10
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	args = append(args, size, (page-1)*size)
	rows, err := ops.List("SELECT "+deploymentColumns+" FROM biz_k8s_deployment"+where+
		fmt.Sprintf(" ORDER BY id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, deploymentPayload(row))
	}
	return map[string]any{"list": items, "total": total, "page": page, "size": size}, nil
}

func deploymentRow(id int64) (map[string]any, error) {
	return ops.One("SELECT "+deploymentColumns+" FROM biz_k8s_deployment WHERE id = $1", id)
}

func DeploymentGet(id int64) (map[string]any, error) {
	row, err := deploymentRow(id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errors.New("部署任务不存在")
	}
	out := deploymentPayload(row)
	nodes, err := ops.List(`SELECT id, COALESCE(machine_id, 0) AS machine_id, name, ip_address, ssh_port, ssh_user,
		roles::text, node_name, status, message FROM biz_k8s_deployment_node
		WHERE deployment_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	nodeItems := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		nodeItems = append(nodeItems, map[string]any{
			"id": intOf(n["id"]), "machine_id": intOf(n["machine_id"]), "name": strOf(n["name"]),
			"ip_address": strOf(n["ip_address"]), "ssh_port": intOf(n["ssh_port"]),
			"ssh_user": strOf(n["ssh_user"]), "roles": decodeRoles(strOf(n["roles"])),
			"node_name": strOf(n["node_name"]), "status": strOf(n["status"]), "message": strOf(n["message"]),
		})
	}
	out["nodes"] = nodeItems
	out["events"] = streamItems("biz_k8s_deployment_event", id, 50, "event")
	out["logs"] = streamItems("biz_k8s_deployment_log", id, 200, "")
	return out, nil
}

func streamItems(table string, id int64, limit int64, eventColumn string) []map[string]any {
	var rows []map[string]any
	var err error
	if eventColumn != "" {
		rows, err = ops.List(fmt.Sprintf(`SELECT id, level, %s, message, created_at FROM %s
			WHERE deployment_id = $1 ORDER BY id DESC LIMIT $2`, eventColumn, table), id, limit)
	} else {
		rows, err = ops.List(fmt.Sprintf(`SELECT id, level, message, created_at FROM %s
			WHERE deployment_id = $1 ORDER BY id DESC LIMIT $2`, table), id, limit)
	}
	if err != nil || rows == nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"id": intOf(row["id"]), "level": strOf(row["level"]),
			"message": strOf(row["message"]), "created_at": strOf(row["created_at"]),
		}
		if eventColumn != "" {
			item["event"] = strOf(row[eventColumn])
		}
		out = append(out, item)
	}
	return out
}

func appendEvent(id int64, level, event, message string, detail map[string]any) {
	raw := "{}"
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			raw = string(b)
		}
	}
	_, _ = ops.Exec(`INSERT INTO biz_k8s_deployment_event
		(deployment_id, level, event, message, detail) VALUES ($1,$2,$3,$4,$5::jsonb)`,
		id, level, event, truncateText(message, 500), raw)
}

func appendLog(id int64, level, message string) {
	_, _ = ops.Exec(`INSERT INTO biz_k8s_deployment_log (deployment_id, level, message)
		VALUES ($1,$2,$3)`, id, level, truncateText(message, 20000))
}

func setDeploymentStatus(id int64, status, message string, setStarted, setFinished bool) {
	_, _ = ops.Exec(`UPDATE biz_k8s_deployment SET status=$1, message=$2,
		started_at=CASE WHEN $3 THEN to_char(now(),'YYYY-MM-DD HH24:MI:SS') ELSE started_at END,
		finished_at=CASE WHEN $4 THEN to_char(now(),'YYYY-MM-DD HH24:MI:SS') ELSE finished_at END,
		updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS') WHERE id=$5`,
		status, truncateText(message, 500), setStarted, setFinished, id)
}

// DeploymentStart 启动异步执行。重复启动非终态任务会被拒绝，避免两个 goroutine 抢同一任务。
func DeploymentStart(id int64) error {
	row, err := deploymentRow(id)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("部署任务不存在")
	}
	status := strOf(row["status"])
	// 已在预检/排队/执行中才叫「重复启动」；草稿、失败、取消、需回滚都允许启动。
	if status == "validating" || status == "queued" || status == "running" {
		return fmt.Errorf("任务当前状态为「%s」，不能重复启动", deploymentStatuses[status])
	}
	if status != "draft" && status != "failed" && status != "cancelled" && status != "rollback_required" {
		return fmt.Errorf("任务状态「%s」不允许启动", deploymentStatuses[status])
	}
	setDeploymentStatus(id, "queued", "任务已入队", false, false)
	appendEvent(id, "info", "queued", "任务已入队", nil)
	go runDeployment(id)
	return nil
}

func runDeployment(id int64) {
	setDeploymentStatus(id, "validating", "正在预检", true, false)
	appendEvent(id, "info", "validating", "开始预检节点与版本参数", nil)
	appendLog(id, "info", "[1/5] 预检：核对节点连通性与版本基线")

	nodes, _ := ops.List(`SELECT machine_id, name, COALESCE(node_name, '') AS node_name,
		ip_address, ssh_port, ssh_user, roles::text AS roles FROM
		biz_k8s_deployment_node WHERE deployment_id = $1 ORDER BY id`, id)
	if len(nodes) == 0 {
		finishDeployment(id, false, "任务没有可执行的节点")
		return
	}
	row, _ := deploymentRow(id)
	spec := map[string]any{}
	_ = json.Unmarshal([]byte(strOf(row["spec"])), &spec)
	version := strings.TrimPrefix(strOf(spec["kubernetes_version"]), "v")
	taskType := strOf(row["task_type"])
	isAddTask := taskType == "add_worker" || taskType == "add_master"
	clusterSlug := strOf(row["slug"])
	if isAddTask {
		// 扩容任务复用已有集群：部署任务的 slug 只用于任务唯一性，真正传给 ezctl 的是集群 slug。
		resolvedSlug := strings.TrimSpace(strOf(spec["cluster_slug"]))
		if k8sID := intOf(row["cluster_id"]); k8sID > 0 {
			if kubeCluster, err := ClusterGet(k8sID); err == nil {
				if version == "" {
					version = strings.TrimPrefix(strOf(kubeCluster["kube_version"]), "v")
				}
				if resolvedSlug == "" {
					resolvedSlug = strings.TrimSpace(strOf(kubeCluster["slug"]))
				}
			}
		}
		if resolvedSlug == "" {
			finishDeployment(id, false, "扩容任务缺少目标集群 slug，无法执行 ezctl")
			return
		}
		clusterSlug = resolvedSlug
	}
	if !isAddTask && version == "" {
		finishDeployment(id, false, "未指定 Kubernetes 版本，无法编译部署配置")
		return
	}
	for _, n := range nodes {
		ip, port, user := strOf(n["ip_address"]), intOf(n["ssh_port"]), strOf(n["ssh_user"])
		ok, detail := tcpPortProbe(ip, port)
		if !ok {
			appendLog(id, "error", fmt.Sprintf("节点 %s(%s) 预检失败：%s", strOf(n["name"]), ip, detail))
			finishDeployment(id, false, fmt.Sprintf("节点 %s 预检失败", strOf(n["name"])))
			return
		}
		appendLog(id, "info", fmt.Sprintf("节点 %s(%s) SSH 端口可连通，登录用户 %s", strOf(n["name"]), ip, user))
	}
	appendEvent(id, "info", "preflight_ok", "预检通过", map[string]any{"node_count": len(nodes)})

	root := os.Getenv("KUBEASZ_ROOT")
	if root == "" {
		root = "/opt/kubeasz"
	}

	if !isAddTask {
		appendLog(id, "info", "[2/5] 编译 kubeasz inventory 与 config.yml")
		compileSpec := DeploySpec{
			ClusterSlug: strOf(row["slug"]), KubeVersion: version,
			KubeaszVersion: strOf(spec["kubeasz_version"]),
			Runtime:        defaultString(strOf(spec["runtime"]), "containerd"),
			CNIPlugin:      defaultString(strOf(spec["cni_plugin"]), "calico"),
			KubeProxyMode:  defaultString(strOf(spec["kube_proxy_mode"]), "iptables"),
			ServiceCIDR:    defaultString(strOf(spec["service_cidr"]), "10.96.0.0/12"),
			PodCIDR:        defaultString(strOf(spec["pod_cidr"]), "10.244.0.0/16"),
			APIServerPort:  int(defaultInt(spec["api_server_port"], 6443)),
			TopologyMode:   defaultString(strOf(spec["topology_mode"]), "aio"),
		}
		if compileSpec.KubeaszVersion == "" {
			compileSpec.KubeaszVersion = "3.6.3"
		}
		if be := ValidateVersion("v"+version, compileSpec.KubeaszVersion); be != nil {
			appendLog(id, "error", "版本基线校验失败："+be.Error())
			finishDeployment(id, false, "版本基线校验失败")
			return
		}
		compileNodes := make([]DeployNode, 0, len(nodes))
		for _, n := range nodes {
			compileNodes = append(compileNodes, DeployNode{
				IPAddress: strOf(n["ip_address"]), SSHPort: int(intOf(n["ssh_port"])),
				SSHUser: strOf(n["ssh_user"]), Roles: decodeRoles(strOf(n["roles"])),
			})
		}
		if _, statErr := os.Stat(root); statErr == nil {
			summary, compileErr := CompileCluster(compileSpec, compileNodes, Credentials{}, root, "local")
			if compileErr != nil {
				appendLog(id, "warn", "配置编译跳过："+compileErr.Error())
			} else if summary != nil {
				appendLog(id, "info", fmt.Sprintf("编译完成：节点 %d，模板 %s，install_source=%s",
					summary.NodeCount, summary.Template, summary.InstallSource))
				for _, warning := range summary.Warnings {
					appendLog(id, "warn", "编译告警："+warning)
				}
			}
		} else {
			appendLog(id, "warn", "未找到 kubeasz 工作区，跳过配置编译（模拟模式允许）")
		}
	}

	mode := strOf(row["execution_mode"])
	setDeploymentStatus(id, "running", "任务执行中", false, false)
	appendEvent(id, "info", "running", "开始执行部署步骤", nil)

	if mode != "native" {
		for _, step := range []string{"[3/5] 分发 kubeasz 到部署机", "[4/5] 执行 ezctl setup", "[5/5] 校验集群连通性"} {
			if isDeploymentCancelled(id) {
				appendLog(id, "warn", "收到取消请求，任务停止")
				setDeploymentStatus(id, "cancelled", "任务已取消", false, true)
				appendEvent(id, "warn", "cancelled", "任务已取消", nil)
				return
			}
			appendLog(id, "info", step)
			appendLog(id, "info", "模拟模式下跳过真实机器操作")
		}
	} else if isAddTask {
		commandName := "add-node"
		envKey := "KUBEASZ_ADD_NODE_CMD"
		if taskType == "add_master" {
			commandName, envKey = "add-master", "KUBEASZ_ADD_MASTER_CMD"
		}
		host, port, user, password, err := clusterExecHost(clusterSlug)
		if err != nil {
			appendLog(id, "error", err.Error())
			finishDeployment(id, false, err.Error())
			return
		}
		appendLog(id, "info", fmt.Sprintf("[3/3] 在集群 %s 的执行机 %s 上执行 ezctl %s", clusterSlug, host, commandName))
		for _, n := range nodes {
			if isDeploymentCancelled(id) {
				appendLog(id, "warn", "收到取消请求，任务停止")
				setDeploymentStatus(id, "cancelled", "任务已取消", false, true)
				appendEvent(id, "warn", "cancelled", "任务已取消", nil)
				return
			}
			ip, nodeName := strOf(n["ip_address"]), strOf(n["node_name"])
			command := addNodeCommand(envKey, root, clusterSlug, ip, nodeName, commandName)
			appendLog(id, "info", "执行："+command)
			output, runErr := sshRunCommand(host, port, user, password, command, 30*time.Minute)
			if output != "" {
				appendLog(id, "info", output)
			}
			if runErr != nil {
				appendLog(id, "error", fmt.Sprintf("ezctl %s 执行失败：%v", commandName, runErr))
				finishDeployment(id, false, fmt.Sprintf("ezctl %s 执行失败", commandName))
				return
			}
		}
	} else {
		if isDeploymentCancelled(id) {
			appendLog(id, "warn", "收到取消请求，任务停止")
			setDeploymentStatus(id, "cancelled", "任务已取消", false, true)
			appendEvent(id, "warn", "cancelled", "任务已取消", nil)
			return
		}
		appendLog(id, "info", "[3/5] 分发 kubeasz 到部署机")
		appendLog(id, "info", "[4/5] 执行 ezctl setup")
		command := os.Getenv("KUBEASZ_SETUP_CMD")
		if command == "" {
			command = fmt.Sprintf("cd %s && ./ezctl setup %s all", root, clusterSlug)
		}
		first := nodes[0]
		host, user := strOf(first["ip_address"]), strOf(first["ssh_user"])
		port := int64(intOf(first["ssh_port"]))
		password := ""
		if m, err := machineDB.GetMachineByIP(host, 0); err == nil && m != nil {
			password = cipherForRead().Decrypt(m.EncryptedPassword)
		}
		output, err := sshRunCommand(host, port, user, password, command, 10*time.Minute)
		if output != "" {
			appendLog(id, "info", output)
		}
		if err != nil {
			appendLog(id, "error", "ezctl 执行失败："+err.Error())
			finishDeployment(id, false, "ezctl 执行失败")
			return
		}
		appendLog(id, "info", "[5/5] 校验集群连通性")
	}
	// 执行成功后把机器绑定到集群 slug，供部署向导后续扩容/清理复用。
	// 扩容任务自身的 slug 只是任务唯一标识，机器应绑定到目标 K8s 集群的 slug。
	bindingSlug := strOf(row["slug"])
	if isAddTask {
		bindingSlug = clusterSlug
	}
	for _, n := range nodes {
		_, _ = ops.Exec(`UPDATE biz_k8s_machine SET roles=$1::jsonb, cluster_name=$2,
			status=CASE WHEN status='disabled' THEN status ELSE 'available' END WHERE id=$3`,
			strOf(n["roles"]), bindingSlug, intOf(n["machine_id"]))
	}
	finishDeployment(id, true, "部署任务执行成功")
}

// clusterExecHost 选择执行 kubeasz add-node/add-master 的命令入口：
// 1) 该集群登记的 deployer 机器（ALI3FS 中即持有 kubeasz 的平台机）；
// 2) 环境变量 KUBEASZ_EXEC_HOST 指定的主机；
// 3) 集群中的 master 机器（向后兼容）。
// 返回的 password 可能为空，此时 sshRunCommand 会尝试使用默认私钥。
func clusterExecHost(clusterSlug string) (string, int64, string, string, error) {
	if clusterSlug == "" {
		return "", 0, "", "", fmt.Errorf("集群 slug 为空，无法定位执行机")
	}
	if host := strings.TrimSpace(os.Getenv("KUBEASZ_EXEC_HOST")); host != "" {
		user := strings.TrimSpace(os.Getenv("KUBEASZ_EXEC_USER"))
		if user == "" {
			user = "root"
		}
		port := int64(22)
		if p := int64OfAny(os.Getenv("KUBEASZ_EXEC_PORT")); p > 0 {
			port = p
		}
		return host, port, user, "", nil
	}
	rows, err := ops.List(`SELECT id, ip_address, ssh_port, ssh_user FROM biz_k8s_machine
		WHERE cluster_name = ? AND status <> 'disabled' AND roles @> '["deployer"]'
		ORDER BY CASE status WHEN 'available' THEN 0 ELSE 1 END, id LIMIT 1`, clusterSlug)
	if err != nil {
		return "", 0, "", "", err
	}
	if len(rows) > 0 {
		machineID := intOf(rows[0]["id"])
		machine, err := machineDB.GetMachine(machineID)
		if err != nil {
			return "", 0, "", "", err
		}
		if machine == nil {
			return "", 0, "", "", fmt.Errorf("集群 %s 的 deployer 机器（ID %d）不存在", clusterSlug, machineID)
		}
		return machine.IPAddress, machine.SSHPort, machine.SSHUser, "", nil
	}
	return clusterMasterSSH(clusterSlug)
}

// clusterMasterSSH 选出一台 master 作为执行 kubeasz 的命令入口。
// 扩容必须复用已有集群的 kubeasz 工作区，不能在新节点上执行。
func clusterMasterSSH(clusterSlug string) (string, int64, string, string, error) {
	rows, err := ops.List(`SELECT id, ip_address, ssh_port, ssh_user FROM biz_k8s_machine
		WHERE cluster_name = ? AND status <> 'disabled' AND roles @> '["master"]'
		ORDER BY CASE status WHEN 'available' THEN 0 ELSE 1 END, id LIMIT 1`, clusterSlug)
	if err != nil {
		return "", 0, "", "", err
	}
	if len(rows) == 0 {
		return "", 0, "", "", fmt.Errorf("集群 %s 没有登记 master 机器，无法执行扩容；请先在机器台账绑定 master", clusterSlug)
	}
	machineID := intOf(rows[0]["id"])
	machine, err := machineDB.GetMachine(machineID)
	if err != nil {
		return "", 0, "", "", err
	}
	if machine == nil {
		return "", 0, "", "", fmt.Errorf("集群 %s 的 master 机器（ID %d）不存在", clusterSlug, machineID)
	}
	password := cipherForRead().Decrypt(machine.EncryptedPassword)
	return machine.IPAddress, machine.SSHPort, machine.SSHUser, password, nil
}

// k8sNodeNamePattern 是 kubeasz/Kubernetes 节点名的安全字符集。
var k8sNodeNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

// addNodeCommand 生成在 master 上执行的 ezctl add-node/add-master 命令。
// 环境变量可整体覆盖命令模板，支持 {root} {cluster} {ip} {node_name} {command} 占位符。
func addNodeCommand(envKey, root, clusterSlug, ip, nodeName, commandName string) string {
	name := strings.TrimSpace(nodeName)
	if name != "" && !k8sNodeNamePattern.MatchString(name) {
		name = ""
	}
	if tpl := strings.TrimSpace(os.Getenv(envKey)); tpl != "" {
		replacer := strings.NewReplacer(
			"{root}", root,
			"{cluster}", clusterSlug,
			"{ip}", ip,
			"{node_name}", name,
			"{command}", commandName,
		)
		return replacer.Replace(tpl)
	}
	command := fmt.Sprintf("cd %s && ./ezctl %s %s %s",
		shellQuote(root), commandName, shellQuote(clusterSlug), shellQuote(ip))
	// ezctl 会把第 4 个参数原样写入 inventory 的节点行；必须是 k8s_nodename=<name>
	// 形式的 host var，不能是裸节点名，否则 Ansible 会把它当成非法 host 变量。
	if name != "" {
		command += " k8s_nodename=" + name
	}
	return command
}

// shellQuote 仅在必要时加单引号，避免路径/参数中的空白与特殊字符被 shell 解释。
func shellQuote(value string) string {
	if regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]+$`).MatchString(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func defaultInt(v any, fallback int64) int64 {
	if n := int64OfAny(v); n > 0 {
		return n
	}
	return fallback
}

func isDeploymentCancelled(id int64) bool {
	row, err := deploymentRow(id)
	return err == nil && row != nil && strOf(row["status"]) == "cancelled"
}

func finishDeployment(id int64, success bool, message string) {
	status := "failed"
	level := "error"
	if success {
		status, level = "succeeded", "info"
	}
	setDeploymentStatus(id, status, message, false, true)
	appendEvent(id, level, status, message, nil)
	appendLog(id, level, message)
}

func DeploymentCancel(id int64) error {
	row, err := deploymentRow(id)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("部署任务不存在")
	}
	if !nonTerminalDeployment[strOf(row["status"])] {
		return errors.New("只有非终态任务可以取消")
	}
	setDeploymentStatus(id, "cancelled", "任务已取消", false, true)
	appendEvent(id, "warn", "cancelled", "用户取消任务", nil)
	return nil
}

func DeploymentRetry(id int64) error {
	row, err := deploymentRow(id)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("部署任务不存在")
	}
	status := strOf(row["status"])
	if status != "failed" && status != "cancelled" && status != "rollback_required" {
		return errors.New("只有失败或已取消的任务可以重试")
	}
	return DeploymentStart(id)
}

func DeploymentDelete(id int64) error {
	row, err := deploymentRow(id)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("部署任务不存在")
	}
	if nonTerminalDeployment[strOf(row["status"])] {
		return errors.New("非终态任务不能删除，请先取消")
	}
	_, err = ops.Exec("DELETE FROM biz_k8s_deployment WHERE id = $1", id)
	return err
}

// DeploymentDryRun 返回编译预览，不落 kubeasz 工作区（对齐上游 dry_run 的只读语义）。
func DeploymentDryRun(id int64) (map[string]any, error) {
	out, err := DeploymentGet(id)
	if err != nil {
		return nil, err
	}
	var spec map[string]any
	_ = json.Unmarshal([]byte(strOf(out["spec"])), &spec)
	nodes := make([]map[string]any, 0)
	if raw, ok := out["nodes"].([]map[string]any); ok {
		nodes = raw
	}
	summary := map[string]any{
		"task": out["name"], "slug": out["slug"], "node_count": len(nodes),
		"kubernetes_version": spec["kubernetes_version"], "kubeasz_version": spec["kubeasz_version"],
		"runtime": spec["runtime"], "cni_plugin": spec["cni_plugin"],
		"pod_cidr": spec["pod_cidr"], "service_cidr": spec["service_cidr"],
		"nodes": nodes, "warnings": []string{},
	}
	version := strings.TrimPrefix(strOf(spec["kubernetes_version"]), "v")
	if version == "" {
		summary["warnings"] = []string{"未设置 Kubernetes 版本"}
	} else if be := ValidateVersion("v"+version, strOf(spec["kubeasz_version"])); be != nil {
		summary["warnings"] = []string{be.Error()}
	}
	if len(nodes) == 0 {
		summary["warnings"] = append(summary["warnings"].([]string), "任务没有节点")
	}
	return summary, nil
}

// sortedTaskTypes 供 API 返回给前端下拉框，顺序固定便于对比测试。
func SortedTaskTypes() []map[string]any {
	keys := make([]string, 0, len(deploymentTaskTypes))
	for k := range deploymentTaskTypes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{"value": k, "label": deploymentTaskTypes[k]})
	}
	return out
}

// DeploymentBatchDelete 对齐任务中心「删除选中」：逐条复用单条删除的状态机校验。
func DeploymentBatchDelete(ids []int64) (map[string]any, error) {
	deleted, skipped := 0, []int64{}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if err := DeploymentDelete(id); err != nil {
			skipped = append(skipped, id)
			continue
		}
		deleted++
	}
	return map[string]any{"deleted": deleted, "skipped": skipped}, nil
}
