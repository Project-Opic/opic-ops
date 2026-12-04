// Package fs3 —— 3FS（ali3fs）存储纳管域。
//
// 数据面通过 kubeconfig 直连 3FS 所在 Kubernetes 集群，在 admin-cli Pod 内执行
// admin_cli 子命令采集/维护；快照落 biz_fs3_* 表，供监控、巡检与页面查询。
package fs3

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gitcode.com/opic-ontology/opic-techbase/internal/service/k8s"
	"gitcode.com/opic-ontology/opic-techbase/internal/store"
	"gitcode.com/opic-ontology/opic-techbase/pkg/errcode"
)

func nowText() string { return time.Now().UTC().Format("2006-01-02 15:04:05") }

func strOf(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []byte:
		return strings.TrimSpace(string(x))
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func intOf(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	case float32:
		return int64(x)
	case string:
		var n int64
		fmt.Sscan(strings.TrimSpace(x), &n)
		return n
	case []byte:
		var n int64
		fmt.Sscan(strings.TrimSpace(string(x)), &n)
		return n
	default:
		return 0
	}
}

func floatOf(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case string:
		var f float64
		fmt.Sscan(strings.TrimSpace(x), &f)
		return f
	case []byte:
		var f float64
		fmt.Sscan(strings.TrimSpace(string(x)), &f)
		return f
	default:
		return 0
	}
}

func boolOf(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case int:
		return x != 0
	case string:
		return x == "true" || x == "1" || x == "t"
	default:
		return false
	}
}

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func notFound(msg string) error { return errcode.Fail(errcode.ErrNotFound, "%s", msg) }
func paramErr(msg string) error { return errcode.Fail(errcode.ErrParam, "%s", msg) }
func stateErr(msg string) error { return errcode.Fail(errcode.ErrState, "%s", msg) }

// cipher 复用 K8s 域 Fernet 接缝；SECRET_KEY 未配置时返回 nil。
func cipher() *k8s.SecretCipher {
	c, err := k8s.CipherFromEnv()
	if err != nil {
		return nil
	}
	return c
}

const clusterColumns = `id, COALESCE(organization_id,0) AS organization_id, COALESCE(k8s_cluster_id,0) AS k8s_cluster_id,
 name, cluster_id, k8s_context,
 namespace, mgmtd_address, admin_pod, admin_config, kubeconfig_path, kubeconfig_encrypted,
 status, last_test_status, last_test_message, COALESCE(last_tested_at,'') AS last_tested_at,
 COALESCE(last_synced_at,'') AS last_synced_at, node_count, storage_node_count, target_count,
 chain_count, client_count, total_capacity_bytes, used_capacity_bytes, remark,
 COALESCE(created_at,'') AS created_at, COALESCE(updated_at,'') AS updated_at`

func scanCluster(m map[string]any) map[string]any {
	out := map[string]any{
		"id":                   intOf(m["id"]),
		"organization_id":      intOf(m["organization_id"]),
		"k8s_cluster_id":       intOf(m["k8s_cluster_id"]),
		"name":                 strOf(m["name"]),
		"cluster_id":           strOf(m["cluster_id"]),
		"k8s_context":          strOf(m["k8s_context"]),
		"namespace":            strOf(m["namespace"]),
		"mgmtd_address":        strOf(m["mgmtd_address"]),
		"admin_pod":            strOf(m["admin_pod"]),
		"admin_config":         strOf(m["admin_config"]),
		"kubeconfig_path":      strOf(m["kubeconfig_path"]),
		"has_kubeconfig":       strOf(m["kubeconfig_encrypted"]) != "",
		"status":               strOf(m["status"]),
		"last_test_status":     strOf(m["last_test_status"]),
		"last_test_message":    strOf(m["last_test_message"]),
		"last_tested_at":       strOf(m["last_tested_at"]),
		"last_synced_at":       strOf(m["last_synced_at"]),
		"node_count":           intOf(m["node_count"]),
		"storage_node_count":   intOf(m["storage_node_count"]),
		"target_count":         intOf(m["target_count"]),
		"chain_count":          intOf(m["chain_count"]),
		"client_count":         intOf(m["client_count"]),
		"total_capacity_bytes": intOf(m["total_capacity_bytes"]),
		"used_capacity_bytes":  intOf(m["used_capacity_bytes"]),
		"remark":               strOf(m["remark"]),
		"created_at":           strOf(m["created_at"]),
		"updated_at":           strOf(m["updated_at"]),
	}
	return out
}

// ListClusters 集群档案分页。
func ListClusters(page, size int, q string) (map[string]any, error) {
	where := " WHERE 1=1"
	args := []any{}
	if strings.TrimSpace(q) != "" {
		where += ` AND (name ILIKE $1 OR cluster_id ILIKE $1 OR k8s_context ILIKE $1 OR remark ILIKE $1)`
		args = append(args, "%"+strings.TrimSpace(q)+"%")
	}
	total, err := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_cluster"+where, args...)
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 10
	}
	args = append(args, size, (page-1)*size)
	rows, err := store.List(nil, "SELECT "+clusterColumns+" FROM biz_fs3_cluster"+where+
		fmt.Sprintf(" ORDER BY id LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, err
	}
	list := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		list = append(list, scanCluster(r))
	}
	return map[string]any{"list": list, "total": total, "page": page, "size": size}, nil
}

// GetCluster 读取集群档案（不含密文）。
func GetCluster(id int64) (map[string]any, error) {
	row, err := store.One(nil, "SELECT "+clusterColumns+" FROM biz_fs3_cluster WHERE id = $1", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("3FS 集群不存在")
	}
	return scanCluster(row), nil
}

// rawCluster 读取含密文的集群行，仅供服务层内部使用。
func rawCluster(id int64) (map[string]any, error) {
	row, err := store.One(nil, "SELECT "+clusterColumns+" FROM biz_fs3_cluster WHERE id = $1", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("3FS 集群不存在")
	}
	return row, nil
}

// CreateCluster 接入一个 3FS 集群。
func CreateCluster(data map[string]any, _ string) (map[string]any, error) {
	name := strings.TrimSpace(strOf(data["name"]))
	if name == "" {
		return nil, paramErr("集群名称不能为空")
	}
	clusterID := strings.TrimSpace(strOf(data["cluster_id"]))
	if clusterID == "" {
		clusterID = "containerized"
	}
	namespace := strings.TrimSpace(strOf(data["namespace"]))
	if namespace == "" {
		namespace = "3fs"
	}
	adminPod := strings.TrimSpace(strOf(data["admin_pod"]))
	if adminPod == "" {
		adminPod = "admin-cli-3fs"
	}
	adminConfig := strings.TrimSpace(strOf(data["admin_config"]))
	if adminConfig == "" {
		adminConfig = "/etc/3fs/admin_cli.toml"
	}
	kubeconfig := strOf(data["kubeconfig"])
	encrypted := ""
	if kubeconfig != "" {
		c := cipher()
		if c == nil {
			return nil, stateErr("未配置 SECRET_KEY，无法加密 kubeconfig")
		}
		v, err := c.Encrypt(kubeconfig)
		if err != nil {
			return nil, err
		}
		encrypted = v
	}
	kubeconfigPath := strings.TrimSpace(strOf(data["kubeconfig_path"]))
	if kubeconfigPath == "" && encrypted == "" {
		kubeconfigPath = "/run/3fs/kubeconfig"
	}
	k8sClusterID := intOf(data["k8s_cluster_id"])
	id, err := store.Exec(nil, `INSERT INTO biz_fs3_cluster
		(organization_id, k8s_cluster_id, name, cluster_id, k8s_context, namespace, mgmtd_address, admin_pod, admin_config,
		 kubeconfig_path, kubeconfig_encrypted, status, remark)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'configured',$12)`,
		intOf(data["organization_id"]), k8sClusterID, name, clusterID, strOf(data["k8s_context"]), namespace,
		strOf(data["mgmtd_address"]), adminPod, adminConfig, kubeconfigPath, encrypted, strOf(data["remark"]))
	if err != nil {
		return nil, err
	}
	_ = id
	row, err := store.One(nil, "SELECT "+clusterColumns+" FROM biz_fs3_cluster WHERE name = $1", name)
	if err != nil || row == nil {
		return nil, err
	}
	return scanCluster(row), nil
}

// UpdateCluster 编辑集群档案；kubeconfig 为空表示不变。
func UpdateCluster(id int64, data map[string]any, _ string) (map[string]any, error) {
	cur, err := rawCluster(id)
	if err != nil {
		return nil, err
	}
	name := strOf(data["name"])
	if name == "" {
		name = strOf(cur["name"])
	}
	encrypted := strOf(cur["kubeconfig_encrypted"])
	if kubeconfig := strOf(data["kubeconfig"]); kubeconfig != "" {
		c := cipher()
		if c == nil {
			return nil, stateErr("未配置 SECRET_KEY，无法加密 kubeconfig")
		}
		v, err := c.Encrypt(kubeconfig)
		if err != nil {
			return nil, err
		}
		encrypted = v
	}
	set := func(key, fallback string) string {
		if v := strOf(data[key]); v != "" {
			return v
		}
		return fallback
	}
	k8sClusterID := intOrDefault(data["k8s_cluster_id"], intOf(cur["k8s_cluster_id"]))
	_, err = store.Exec(nil, `UPDATE biz_fs3_cluster SET
		name=$1, cluster_id=$2, k8s_context=$3, namespace=$4, mgmtd_address=$5, admin_pod=$6,
		admin_config=$7, kubeconfig_path=$8, kubeconfig_encrypted=$9, remark=$10, k8s_cluster_id=$11,
		updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS')
		WHERE id=$12`,
		name, set("cluster_id", strOf(cur["cluster_id"])), set("k8s_context", strOf(cur["k8s_context"])),
		set("namespace", strOf(cur["namespace"])), set("mgmtd_address", strOf(cur["mgmtd_address"])),
		set("admin_pod", strOf(cur["admin_pod"])), set("admin_config", strOf(cur["admin_config"])),
		set("kubeconfig_path", strOf(cur["kubeconfig_path"])), encrypted, set("remark", strOf(cur["remark"])),
		k8sClusterID, id)
	if err != nil {
		return nil, err
	}
	return GetCluster(id)
}

// DeleteCluster 删除集群档案及其快照。
func DeleteCluster(id int64) error {
	if _, err := store.Exec(nil, "DELETE FROM biz_fs3_cluster WHERE id=$1", id); err != nil {
		return err
	}
	return nil
}

func hasCluster(id int64) (bool, error) {
	n, err := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_cluster WHERE id=$1", id)
	return n > 0, err
}
