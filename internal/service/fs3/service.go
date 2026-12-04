package fs3

import (
	"fmt"
	"strings"
	"time"

	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

// TestCluster 只做连通性检测（list-nodes）。
func TestCluster(id int64) (map[string]any, error) {
	cluster, err := rawCluster(id)
	if err != nil {
		return nil, err
	}
	c, err := newConnector(cluster)
	if err != nil {
		_, _ = store.Exec(nil, `UPDATE biz_fs3_cluster SET status='unavailable', last_test_status='failed',
			last_test_message=$1, last_tested_at=$2 WHERE id=$3`, truncate(err.Error(), 280), nowText(), id)
		return nil, err
	}
	defer c.Close()
	start := time.Now()
	out, err := c.admin("list-nodes")
	latency := time.Since(start).Milliseconds()
	if err != nil {
		_, _ = store.Exec(nil, `UPDATE biz_fs3_cluster SET status='unavailable', last_test_status='failed',
			last_test_message=$1, last_tested_at=$2 WHERE id=$3`, truncate(err.Error(), 280), nowText(), id)
		return nil, err
	}
	nodes := parseNodes(out)
	msg := fmt.Sprintf("连接正常，发现 %d 个节点，耗时 %dms", len(nodes), latency)
	_, _ = store.Exec(nil, `UPDATE biz_fs3_cluster SET status='available', last_test_status='success',
		last_test_message=$1, last_tested_at=$2 WHERE id=$3`, msg, nowText(), id)
	row, _ := GetCluster(id)
	return map[string]any{"cluster": row, "latency_ms": latency, "node_count": len(nodes), "message": msg}, nil
}

// Overview 集群总览（快照 + 实时聚合）。
func Overview(id int64, refresh bool) (map[string]any, error) {
	cluster, err := GetCluster(id)
	if err != nil {
		return nil, err
	}
	if refresh {
		if _, err := SyncCluster(id); err != nil {
			return nil, err
		}
		if cluster, err = GetCluster(id); err != nil {
			return nil, err
		}
	}
	nodes, _ := ListNodes(id)
	disks, _ := ListDisks(id)
	chains, _ := ListChains(id)
	tables, _ := ListChainTables(id)
	pools, _ := ListPools(id, 1, 200)
	metrics, _ := ListMetrics(id, 60)

	storageCount, metaCount, mgmtdCount := 0, 0, 0
	for _, n := range nodes {
		switch strOf(n["node_type"]) {
		case "STORAGE":
			storageCount++
		case "META":
			metaCount++
		case "MGMTD":
			mgmtdCount++
		}
	}
	offline, _ := store.Count(nil, `SELECT COUNT(*) FROM biz_fs3_target
		WHERE cluster_pk=$1 AND (public_state <> 'SERVING' OR local_state <> 'UPTODATE')`, id)
	unhealthy, _ := store.Count(nil, `SELECT COUNT(*) FROM biz_fs3_chain WHERE cluster_pk=$1 AND status <> 'SERVING'`, id)
	diskCritical, _ := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_disk WHERE cluster_pk=$1 AND status='critical'", id)
	diskWarning, _ := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_disk WHERE cluster_pk=$1 AND status='warning'", id)

	total := intOf(cluster["total_capacity_bytes"])
	used := intOf(cluster["used_capacity_bytes"])
	pct := 0.0
	if total > 0 {
		pct = float64(used) * 100 / float64(total)
	}
	health := "healthy"
	message := "集群运行正常"
	if strOf(cluster["status"]) != "available" {
		health = "unknown"
		message = "尚未完成状态同步"
	}
	if offline > 0 || unhealthy > 0 || diskCritical > 0 {
		health = "danger"
		message = fmt.Sprintf("存在 %d 个离线目标、%d 条异常链、%d 块高危磁盘", offline, unhealthy, diskCritical)
	} else if diskWarning > 0 {
		health = "warning"
		message = fmt.Sprintf("%d 块磁盘使用率超过 85%%", diskWarning)
	}

	summary := map[string]any{
		"node_count":            intOf(cluster["node_count"]),
		"storage_node_count":    int64(storageCount),
		"meta_node_count":       int64(metaCount),
		"mgmtd_node_count":      int64(mgmtdCount),
		"target_count":          intOf(cluster["target_count"]),
		"chain_count":           intOf(cluster["chain_count"]),
		"client_count":          intOf(cluster["client_count"]),
		"pool_count":            intOf(pools["total"]),
		"total_capacity_bytes":  total,
		"used_capacity_bytes":   used,
		"usage_pct":             round2(pct),
		"offline_target_count":  offline,
		"unhealthy_chain_count": unhealthy,
		"disk_warning_count":    diskWarning,
		"disk_critical_count":   diskCritical,
		"health":                health,
		"health_message":        message,
	}
	inspections, _ := ListInspections(id, 1, 5, "")
	return map[string]any{
		"cluster":        cluster,
		"summary":        summary,
		"nodes":          nodes,
		"disks":          disks,
		"chains":         chains,
		"chain_tables":   tables,
		"pools":          pools["list"],
		"metrics":        metrics,
		"inspections":    inspections["list"],
		"last_synced_at": cluster["last_synced_at"],
	}, nil
}

func round2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}

// ListNodes 节点快照。
func ListNodes(clusterID int64) ([]map[string]any, error) {
	rows, err := store.List(nil, `SELECT node_id,node_type,status,hostname,pid,tags,
		COALESCE(last_heartbeat,'') AS last_heartbeat,config_version,release_version,registered,
		COALESCE(updated_at,'') AS updated_at FROM biz_fs3_node
		WHERE cluster_pk=$1 ORDER BY CASE node_type WHEN 'MGMTD' THEN 0 WHEN 'META' THEN 1 ELSE 2 END, node_id`, clusterID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		r["registered"] = boolOf(r["registered"])
	}
	return rows, nil
}

// ListDisks 磁盘快照。
func ListDisks(clusterID int64) ([]map[string]any, error) {
	return store.List(nil, `SELECT node_id,disk_index,mount_path,device,filesystem,capacity_bytes,
		used_bytes,available_bytes,usage_pct,status,target_count,serving_count,
		COALESCE(updated_at,'') AS updated_at FROM biz_fs3_disk
		WHERE cluster_pk=$1 ORDER BY node_id,disk_index`, clusterID)
}

// ListChains 链快照。
func ListChains(clusterID int64) ([]map[string]any, error) {
	return store.List(nil, `SELECT chain_id,chain_version,status,referenced_by,preferred_order,targets,
		COALESCE(updated_at,'') AS updated_at FROM biz_fs3_chain
		WHERE cluster_pk=$1 ORDER BY chain_id`, clusterID)
}

// ListChainTables 链式表（存储池底表）快照。
func ListChainTables(clusterID int64) ([]map[string]any, error) {
	return store.List(nil, `SELECT chain_table_id,version,chain_count,replica_count,description,
		COALESCE(updated_at,'') AS updated_at FROM biz_fs3_chain_table
		WHERE cluster_pk=$1 ORDER BY chain_table_id, version DESC`, clusterID)
}

// ListTargets 目标（磁盘上的存储单元）分页。
func ListTargets(clusterID int64, page, size int, nodeID, state string) (map[string]any, error) {
	where := " WHERE cluster_pk=$1"
	args := []any{clusterID}
	if strings.TrimSpace(nodeID) != "" {
		args = append(args, strings.TrimSpace(nodeID))
		where += fmt.Sprintf(" AND node_id=$%d", len(args))
	}
	if strings.TrimSpace(state) == "offline" {
		where += " AND (public_state <> 'SERVING' OR local_state <> 'UPTODATE')"
	} else if strings.TrimSpace(state) == "online" {
		where += " AND public_state = 'SERVING' AND local_state = 'UPTODATE'"
	}
	total, err := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_target"+where, args...)
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 500 {
		size = 50
	}
	args = append(args, size, (page-1)*size)
	rows, err := store.List(nil, `SELECT target_id,chain_id,role,public_state,local_state,node_id,disk_index,
		used_size,COALESCE(updated_at,'') AS updated_at FROM biz_fs3_target`+where+
		fmt.Sprintf(" ORDER BY node_id,disk_index,target_id LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, err
	}
	return map[string]any{"list": rows, "total": total, "page": page, "size": size}, nil
}

// ---------- 存储池 ----------

func ListPools(clusterID int64, page, size int) (map[string]any, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 10
	}
	total, err := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_pool WHERE cluster_pk=$1", clusterID)
	if err != nil {
		return nil, err
	}
	rows, err := store.List(nil, `SELECT id,cluster_pk,name,chain_table_id,chain_table_version,replica_count,
		chain_count,chunk_size,stripe_size,chain_ids,status,description,
		COALESCE(created_at,'') AS created_at,COALESCE(updated_at,'') AS updated_at
		FROM biz_fs3_pool WHERE cluster_pk=$1 ORDER BY id DESC LIMIT $2 OFFSET $3`,
		clusterID, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	return map[string]any{"list": rows, "total": total, "page": page, "size": size}, nil
}

func CreatePool(clusterID int64, data map[string]any, _ string) (map[string]any, error) {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return nil, notFound("3FS 集群不存在")
	}
	name := strings.TrimSpace(strOf(data["name"]))
	if name == "" {
		return nil, paramErr("存储池名称不能为空")
	}
	chainTable := intOf(data["chain_table_id"])
	replicas := intOf(data["replica_count"])
	if replicas <= 0 {
		replicas = 1
	}
	chainIDs := strOf(data["chain_ids"])
	chains := strings.TrimSpace(chainIDs)
	chainCount := 0
	if chains != "" {
		chainCount = len(strings.Split(chains, ","))
	} else if chainTable > 0 {
		row, _ := store.One(nil, `SELECT COALESCE(MAX(chain_count),0) AS n FROM biz_fs3_chain_table
			WHERE cluster_pk=$1 AND chain_table_id=$2`, clusterID, chainTable)
		chainCount = int(intOf(row["n"]))
	}
	_, err := store.Exec(nil, `INSERT INTO biz_fs3_pool
		(organization_id,cluster_pk,name,chain_table_id,chain_table_version,replica_count,chain_count,
		 chunk_size,stripe_size,chain_ids,status,description)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		intOf(data["organization_id"]), clusterID, name, chainTable, intOf(data["chain_table_version"]),
		replicas, chainCount, strOf(data["chunk_size"]), strOf(data["stripe_size"]), chainIDs,
		orDefault(strOf(data["status"]), "active"), strOf(data["description"]))
	if err != nil {
		return nil, err
	}
	return fetchPool(clusterID, name)
}

func fetchPool(clusterID int64, name string) (map[string]any, error) {
	row, err := store.One(nil, `SELECT id,cluster_pk,name,chain_table_id,chain_table_version,replica_count,
		chain_count,chunk_size,stripe_size,chain_ids,status,description,
		COALESCE(created_at,'') AS created_at,COALESCE(updated_at,'') AS updated_at
		FROM biz_fs3_pool WHERE cluster_pk=$1 AND name=$2`, clusterID, name)
	if err != nil || row == nil {
		return nil, err
	}
	return row, nil
}

func UpdatePool(id int64, data map[string]any, _ string) (map[string]any, error) {
	cur, err := store.One(nil, "SELECT * FROM biz_fs3_pool WHERE id=$1", id)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, notFound("存储池不存在")
	}
	_, err = store.Exec(nil, `UPDATE biz_fs3_pool SET name=$1,chain_table_id=$2,chain_table_version=$3,
		replica_count=$4,chain_count=$5,chunk_size=$6,stripe_size=$7,chain_ids=$8,status=$9,description=$10,
		updated_at=to_char(now(),'YYYY-MM-DD HH24:MI:SS') WHERE id=$11`,
		orDefault(strOf(data["name"]), strOf(cur["name"])), intOrDefault(data["chain_table_id"], intOf(cur["chain_table_id"])),
		intOrDefault(data["chain_table_version"], intOf(cur["chain_table_version"])),
		intOrDefault(data["replica_count"], intOf(cur["replica_count"])),
		intOrDefault(data["chain_count"], intOf(cur["chain_count"])),
		orDefault(strOf(data["chunk_size"]), strOf(cur["chunk_size"])),
		orDefault(strOf(data["stripe_size"]), strOf(cur["stripe_size"])),
		orDefault(strOf(data["chain_ids"]), strOf(cur["chain_ids"])),
		orDefault(strOf(data["status"]), strOf(cur["status"])),
		orDefault(strOf(data["description"]), strOf(cur["description"])), id)
	if err != nil {
		return nil, err
	}
	return store.One(nil, "SELECT * FROM biz_fs3_pool WHERE id=$1", id)
}

func DeletePool(id int64) error {
	_, err := store.Exec(nil, "DELETE FROM biz_fs3_pool WHERE id=$1", id)
	return err
}

func intOrDefault(v any, def int64) int64 {
	if v == nil || strOf(v) == "" {
		return def
	}
	return intOf(v)
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// ---------- 指标与审计 ----------

func ListMetrics(clusterID int64, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 500 {
		limit = 60
	}
	return store.List(nil, `SELECT collected_at,node_count,storage_node_count,target_count,chain_count,
		client_count,total_capacity_bytes,used_capacity_bytes,offline_target_count,unhealthy_chain_count
		FROM biz_fs3_metric WHERE cluster_pk=$1 ORDER BY id DESC LIMIT $2`, clusterID, limit)
}

func ListAudit(clusterID int64, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	return store.List(nil, `SELECT action,target,status,message,operator,
		COALESCE(created_at,'') AS created_at FROM biz_fs3_operation_audit
		WHERE cluster_pk=$1 ORDER BY id DESC LIMIT $2`, clusterID, limit)
}

func audit(clusterID int64, action, target, status, message, operator string) {
	_, _ = store.Exec(nil, `INSERT INTO biz_fs3_operation_audit
		(cluster_pk,action,target,status,message,operator) VALUES ($1,$2,$3,$4,$5,$6)`,
		clusterID, action, target, status, message, operator)
}

// ---------- 节点 / 磁盘维护 ----------

// NodeAction 节点维护：更新标签、注册、注销。
func NodeAction(clusterPK int64, nodeID, action, payload, operator string) (map[string]any, error) {
	cluster, err := rawCluster(clusterPK)
	if err != nil {
		return nil, err
	}
	node, err := store.One(nil, `SELECT node_id,node_type,hostname,tags FROM biz_fs3_node
		WHERE cluster_pk=$1 AND node_id=$2`, clusterPK, nodeID)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, notFound("3FS 节点不存在")
	}
	nodeType := strOf(node["node_type"])
	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	var cmd []string
	switch action {
	case "tags":
		payload = strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(payload, "\r", " "), "\n", " ")), " ")
		payload = strings.ReplaceAll(payload, ",", " ")
		payload = strings.Join(strings.Fields(payload), " ")
		if len(payload) > 240 {
			payload = payload[:240]
		}
		if strings.TrimSpace(payload) == "" {
			existing := strings.Trim(strOf(node["tags"]), "[]")
			existing = strings.Join(strings.Fields(strings.ReplaceAll(existing, ",", " ")), " ")
			if strings.TrimSpace(existing) == "" {
				return map[string]any{"node_id": nodeID, "action": action, "output": "标签已为空"}, nil
			}
			cmd = []string{fmt.Sprintf("set-node-tags --node-id %s remove %s", nodeID, existing)}
		} else {
			cmd = []string{fmt.Sprintf("set-node-tags --node-id %s replace %s", nodeID, payload)}
		}
	case "unregister":
		cmd = []string{fmt.Sprintf("unregister-node %s %s", nodeID, nodeType)}
	case "register":
		cmd = []string{fmt.Sprintf("register-node %s %s", nodeID, nodeType)}
	default:
		return nil, paramErr("不支持的节点操作: " + action)
	}
	out, err := c.admin(cmd...)
	if err != nil {
		audit(clusterPK, "node:"+action, nodeID, "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), "encounter error") {
			err := stateErr(strings.TrimSpace(line))
			audit(clusterPK, "node:"+action, nodeID, "failed", truncate(line, 400), operator)
			return nil, err
		}
	}
	audit(clusterPK, "node:"+action, nodeID, "success", truncate(out, 400), operator)
	_, _ = SyncCluster(clusterPK)
	return map[string]any{"node_id": nodeID, "action": action, "output": truncate(out, 2000)}, nil
}

// TargetAction 目标维护：下线、移除、重建/新增（磁盘维护）。
func TargetAction(clusterPK int64, targetID, action, operator string, force bool) (map[string]any, error) {
	cluster, err := rawCluster(clusterPK)
	if err != nil {
		return nil, err
	}
	target, err := store.One(nil, `SELECT target_id,node_id,disk_index,public_state,local_state
		FROM biz_fs3_target WHERE cluster_pk=$1 AND target_id=$2`, clusterPK, targetID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, notFound("3FS 目标不存在")
	}
	nodeID := strOf(target["node_id"])
	diskIndex := intOf(target["disk_index"])
	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	var cmd string
	switch action {
	case "offline":
		cmd = fmt.Sprintf("offline-target --node-id %s --target-id %s", nodeID, targetID)
		if force {
			cmd += " --force"
		}
	case "remove":
		cmd = fmt.Sprintf("remove-target --node-id %s --target-id %s --force", nodeID, targetID)
	case "rebuild":
		cmd = fmt.Sprintf("create-targets --node-id %s --disk-index %d --allow-existing-target", nodeID, diskIndex)
	case "create":
		cmd = fmt.Sprintf("create-targets --node-id %s --disk-index %d", nodeID, diskIndex)
	default:
		return nil, paramErr("不支持的目标操作: " + action)
	}
	out, err := c.admin(cmd)
	if err != nil {
		audit(clusterPK, "target:"+action, targetID, "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), "encounter error") {
			err := stateErr(strings.TrimSpace(line))
			audit(clusterPK, "target:"+action, targetID, "failed", truncate(line, 400), operator)
			return nil, err
		}
	}
	audit(clusterPK, "target:"+action, targetID, "success", truncate(out, 400), operator)
	_, _ = SyncCluster(clusterPK)
	return map[string]any{"target_id": targetID, "action": action, "output": truncate(out, 2000)}, nil
}
