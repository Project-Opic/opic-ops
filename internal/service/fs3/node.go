package fs3

import (
	"fmt"
	"strings"

	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

// CreateNode inserts a node metadata record into biz_fs3_node.
// Phase 1: metadata-only. Phase 2 will optionally invoke admin_cli register-node.
func CreateNode(clusterID int64, data map[string]any, operator string) (map[string]any, error) {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return nil, notFound("3FS 集群")
	}
	nodeID := strOf(data["node_id"])
	if nodeID == "" {
		return nil, paramErr("node_id 不能为空")
	}
	nodeType := strOf(data["node_type"])
	if nodeType == "" {
		nodeType = "STORAGE"
	}
	allowed := map[string]bool{"MGMTD": true, "META": true, "STORAGE": true, "CLIENT": true}
	if !allowed[nodeType] {
		return nil, paramErr("node_type 必须是 MGMTD/META/STORAGE/CLIENT 之一")
	}

	exists, err := store.Count(nil, `SELECT COUNT(*) FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, stateErr(fmt.Sprintf("节点 %s 已存在", nodeID))
	}

	now := nowText()
	status := strOf(data["status"])
	if status == "" {
		status = "REGISTERED"
	}
	hostname := strOf(data["hostname"])
	pid := strOf(data["pid"])
	tags := strOf(data["tags"])
	configVersion := strOf(data["config_version"])
	releaseVersion := strOf(data["release_version"])
	registered := true
	if v, ok := data["registered"]; ok {
		registered = boolOf(v)
	}

	_, err = store.Exec(nil,
		`INSERT INTO biz_fs3_node (cluster_pk, node_id, node_type, status, hostname, pid, tags, last_heartbeat, config_version, release_version, registered, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		clusterID, nodeID, nodeType, status, hostname, pid, tags, now, configVersion, releaseVersion, registered, now)
	if err != nil {
		return nil, err
	}

	audit(clusterID, "node:create", nodeID, "success", "创建节点元数据", operator)
	return fetchNode(clusterID, nodeID)
}

// UpdateNode updates editable metadata fields of a node record.
func UpdateNode(clusterID int64, nodeID string, data map[string]any, operator string) (map[string]any, error) {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return nil, notFound("3FS 集群")
	}
	row, err := store.One(nil,
		`SELECT id FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("节点")
	}

	sets := []string{}
	args := []any{}
	idx := 1
	appendSet := func(col string, val any) {
		sets = append(sets, fmt.Sprintf("%s=$%d", col, idx))
		args = append(args, val)
		idx++
	}

	if v, ok := data["node_type"]; ok {
		nt := strOf(v)
		allowed := map[string]bool{"MGMTD": true, "META": true, "STORAGE": true, "CLIENT": true}
		if nt != "" && !allowed[nt] {
			return nil, paramErr("node_type 必须是 MGMTD/META/STORAGE/CLIENT 之一")
		}
		if nt != "" {
			appendSet("node_type", nt)
		}
	}
	if v, ok := data["status"]; ok {
		appendSet("status", strOf(v))
	}
	if v, ok := data["hostname"]; ok {
		appendSet("hostname", strOf(v))
	}
	if v, ok := data["pid"]; ok {
		appendSet("pid", strOf(v))
	}
	if v, ok := data["tags"]; ok {
		appendSet("tags", strOf(v))
	}
	if v, ok := data["config_version"]; ok {
		appendSet("config_version", strOf(v))
	}
	if v, ok := data["release_version"]; ok {
		appendSet("release_version", strOf(v))
	}
	if v, ok := data["registered"]; ok {
		appendSet("registered", boolOf(v))
	}

	if len(sets) == 0 {
		return fetchNode(clusterID, nodeID)
	}

	appendSet("updated_at", nowText())
	sql := fmt.Sprintf("UPDATE biz_fs3_node SET %s WHERE cluster_pk=$%d AND node_id=$%d",
		strings.Join(sets, ", "), idx, idx+1)
	args = append(args, clusterID, nodeID)

	_, err = store.Exec(nil, sql, args...)
	if err != nil {
		return nil, err
	}

	audit(clusterID, "node:update", nodeID, "success", "更新节点元数据", operator)
	return fetchNode(clusterID, nodeID)
}

// DeleteNode removes a node metadata record.
// Phase 1: metadata-only. Phase 2 will invoke unregister-node and target eviction first.
func DeleteNode(clusterID int64, nodeID string, operator string) error {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return notFound("3FS 集群")
	}
	row, err := store.One(nil,
		`SELECT id FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return err
	}
	if row == nil {
		return notFound("节点")
	}

	// Safety: do not allow deleting a node that still has disks/targets in snapshot.
	cnt, err := store.Count(nil,
		`SELECT COUNT(*) FROM biz_fs3_disk WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return stateErr("该节点在快照中仍存在磁盘记录，请先移除磁盘或同步最新状态")
	}

	_, err = store.Exec(nil,
		`DELETE FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return err
	}

	audit(clusterID, "node:delete", nodeID, "success", "删除节点元数据", operator)
	return nil
}

func fetchNode(clusterID int64, nodeID string) (map[string]any, error) {
	row, err := store.One(nil,
		`SELECT node_id, node_type, status, hostname, pid, tags,
		        COALESCE(last_heartbeat,'') AS last_heartbeat,
		        config_version, release_version, registered,
		        COALESCE(updated_at,'') AS updated_at
		 FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil || row == nil {
		return row, err
	}
	row["registered"] = boolOf(row["registered"])
	return row, nil
}
