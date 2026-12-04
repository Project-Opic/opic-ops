package fs3

import (
	"encoding/json"
	"fmt"
	"strings"

	"gitcode.com/opic-ontology/opic-techbase/internal/service/k8s"
	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

// k8sConnector 用 K8s 集群凭据构造一个只复用 kubectl 执行的 connector（不做 admin exec）。
func k8sConnector(k8sID int64) (*connector, error) {
	c := &connector{cluster: map[string]any{"k8s_cluster_id": k8sID}, kubectl: kubectlPath()}
	f, err := kubeconfigFromK8sCluster(k8sID)
	if err != nil {
		return nil, err
	}
	c.kubeconfig = f
	c.tmpFile = f
	return c, nil
}

// K8sClusterList 返回可用于 3FS 纳管的 K8s 集群列表，并附带是否已纳管。
func K8sClusterList(page, size int, q string) (map[string]any, error) {
	pageRes, err := k8s.ClusterList(k8s.ClusterQuery{Page: page, Size: size, Q: q})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(pageRes.List))
	for _, item := range pageRes.List {
		k8sID := intOf(item["id"])
		linked, _ := store.One(nil, "SELECT id FROM biz_fs3_cluster WHERE k8s_cluster_id=$1", k8sID)
		item["fs3_cluster_id"] = intOf(linked["id"])
		item["has_fs3"] = linked != nil // 已纳管默认认为有 3FS；未纳管需单独探测
		out = append(out, item)
	}
	return map[string]any{"list": out, "total": pageRes.Total, "page": pageRes.PageV, "size": pageRes.Size}, nil
}

// Detect3FS 探测指定 K8s 集群是否已安装 3FS，返回关键组件与安装状态。
func Detect3FS(k8sID int64, ns string) (map[string]any, error) {
	if ns == "" {
		ns = "3fs"
	}
	c, err := k8sConnector(k8sID)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	// 1. 命名空间是否存在
	nsOut, nsErr := c.run("", "get", "ns", ns, "-o", "jsonpath={.metadata.name}")
	hasNs := nsErr == nil && strings.TrimSpace(nsOut) == ns

	// 2. Helm release secret（release 名 3fs 的任意版本；Helm v3 secret 形如 sh.helm.release.v1.<release>.v<rev>）
	relOut, relErr := c.run("", "get", "secret", "-n", ns, "-l", "owner=helm", "-o", "jsonpath={.items[*].metadata.name}")
	hasRelease := relErr == nil && strings.Contains(strings.TrimSpace(relOut), "sh.helm.release.v1.3fs.")

	// 3. admin-cli Pod 是否存在且 Running
	adminPhase, adminErr := c.run("", "-n", ns, "get", "pod", "admin-cli-3fs", "-o", "jsonpath={.status.phase}")
	adminRunning := adminErr == nil && strings.TrimSpace(adminPhase) == "Running"

	// 4. mgmtd service 是否存在
	mgmtdSvc, mgmtdErr := c.run("", "-n", ns, "get", "svc", "mgmtd-3fs", "-o", "jsonpath={.metadata.name}")
	hasMgmtd := mgmtdErr == nil && strings.TrimSpace(mgmtdSvc) == "mgmtd-3fs"

	// 5. 工作负载统计
	podsOut, _ := c.run("", "-n", ns, "get", "pods", "-o", "json")
	var podList struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	running, total := 0, 0
	componentCounts := map[string]int{}
	_ = json.Unmarshal([]byte(podsOut), &podList)
	for _, p := range podList.Items {
		total++
		if p.Status.Phase == "Running" {
			running++
		}
		comp := p.Metadata.Labels["app.kubernetes.io/component"]
		if comp == "" {
			comp = "other"
		}
		componentCounts[comp]++
	}

	installed := hasNs && hasRelease && adminRunning && hasMgmtd
	mgmtdAddress := fmt.Sprintf("RDMA://mgmtd-3fs.%s.svc:8000", ns)

	message := "未检测到 3FS 安装"
	if installed {
		message = fmt.Sprintf("检测到 3FS 已安装（%d/%d pod Running）", running, total)
	} else if hasNs || hasRelease {
		message = "检测到 3FS 残留但未完全就绪，请检查命名空间/Helm release/admin-cli Pod"
	}

	return map[string]any{
		"k8s_cluster_id": k8sID,
		"namespace":      ns,
		"installed":      installed,
		"has_namespace":  hasNs,
		"has_release":    hasRelease,
		"admin_running":  adminRunning,
		"has_mgmtd":      hasMgmtd,
		"mgmtd_address":  mgmtdAddress,
		"pod_total":      total,
		"pod_running":    running,
		"components":     componentCounts,
		"message":        message,
	}, nil
}

// OnboardFromK8s 将已安装 3FS 的 K8s 集群纳管为 3FS 集群。
func OnboardFromK8s(k8sID int64, ns, adminPod, mgmtdAddress, operator string) (map[string]any, error) {
	if ns == "" {
		ns = "3fs"
	}
	if adminPod == "" {
		adminPod = "admin-cli-3fs"
	}
	detect, err := Detect3FS(k8sID, ns)
	if err != nil {
		return nil, err
	}
	if !boolOf(detect["installed"]) {
		return nil, stateErr("该 K8s 集群尚未安装 3FS，无法直接纳管；请先执行安装向导")
	}
	if mgmtdAddress == "" {
		mgmtdAddress = strOf(detect["mgmtd_address"])
	}

	k8sCluster, err := k8s.ClusterGet(k8sID)
	if err != nil {
		return nil, err
	}
	name := strOf(k8sCluster["name"])
	if name == "" {
		name = fmt.Sprintf("3fs-%d", k8sID)
	}
	name = name + "-3fs"

	linked, _ := store.One(nil, "SELECT id FROM biz_fs3_cluster WHERE k8s_cluster_id=$1", k8sID)
	var id int64
	if linked != nil {
		id = intOf(linked["id"])
		_, err = store.Exec(nil, `UPDATE biz_fs3_cluster SET
			name=$1, namespace=$2, admin_pod=$3, mgmtd_address=$4, k8s_context=$5,
			status='configured', updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS')
			WHERE id=$6`,
			name, ns, adminPod, mgmtdAddress, strOf(k8sCluster["context_name"]), id)
		if err != nil {
			return nil, err
		}
	} else {
		// 避免名称冲突
		for i := 0; ; i++ {
			candidate := name
			if i > 0 {
				candidate = fmt.Sprintf("%s-%d", name, i)
			}
			n, _ := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_cluster WHERE name=$1", candidate)
			if n == 0 {
				name = candidate
				break
			}
		}
		row, err := CreateCluster(map[string]any{
			"name":           name,
			"cluster_id":     "containerized",
			"k8s_context":    strOf(k8sCluster["context_name"]),
			"k8s_cluster_id": k8sID,
			"namespace":      ns,
			"admin_pod":      adminPod,
			"mgmtd_address":  mgmtdAddress,
			"remark":         fmt.Sprintf("从 K8s 集群 %s 自动纳管", strOf(k8sCluster["name"])),
		}, operator)
		if err != nil {
			return nil, err
		}
		id = intOf(row["id"])
	}

	if _, err := SyncCluster(id); err != nil {
		return nil, err
	}
	row, err := GetCluster(id)
	if err != nil {
		return nil, err
	}
	return row, nil
}

// LinkK8sCluster 给已存在的 3FS 集群补充关联 K8s 集群（用于历史 ali3fs 纳管）。
func LinkK8sCluster(fs3ID, k8sID int64) (map[string]any, error) {
	if _, err := k8s.ClusterGet(k8sID); err != nil {
		return nil, err
	}
	cur, err := rawCluster(fs3ID)
	if err != nil {
		return nil, err
	}
	_, err = store.Exec(nil, `UPDATE biz_fs3_cluster SET k8s_cluster_id=$1,
		kubeconfig_path='', kubeconfig_encrypted='',
		updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS') WHERE id=$2`, k8sID, fs3ID)
	if err != nil {
		return nil, err
	}
	// 清理掉旧的 kubeconfig 后，优先使用 k8s 凭据做一次连通验证
	row, err := SyncCluster(fs3ID)
	if err != nil {
		// 回退原值，方便排查
		_, _ = store.Exec(nil, `UPDATE biz_fs3_cluster SET kubeconfig_path=$1, kubeconfig_encrypted=$2,
			updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS') WHERE id=$3`,
			strOf(cur["kubeconfig_path"]), strOf(cur["kubeconfig_encrypted"]), fs3ID)
		return nil, err
	}
	return row, nil
}
