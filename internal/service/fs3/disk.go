package fs3

import (
	"fmt"
	"strings"

	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

// CreateDisk inserts a disk metadata record into biz_fs3_disk.
// Phase 1: metadata-only. Phase 2 will optionally format/mount and create-targets.
func CreateDisk(clusterID int64, data map[string]any, operator string) (map[string]any, error) {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return nil, notFound("3FS 集群")
	}
	nodeID := strOf(data["node_id"])
	if nodeID == "" {
		return nil, paramErr("node_id 不能为空")
	}
	nodeExists, err := store.Count(nil, `SELECT COUNT(*) FROM biz_fs3_node WHERE cluster_pk=$1 AND node_id=$2`, clusterID, nodeID)
	if err != nil {
		return nil, err
	}
	if nodeExists == 0 {
		return nil, stateErr(fmt.Sprintf("节点 %s 不存在，请先创建节点元数据", nodeID))
	}
	diskIndex := intOf(data["disk_index"])
	if diskIndex < 0 {
		return nil, paramErr("disk_index 不能为负数")
	}

	exists, err := store.Count(nil,
		`SELECT COUNT(*) FROM biz_fs3_disk WHERE cluster_pk=$1 AND node_id=$2 AND disk_index=$3`,
		clusterID, nodeID, diskIndex)
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, stateErr(fmt.Sprintf("节点 %s 的 disk%d 已存在", nodeID, diskIndex))
	}

	mountPath := strOf(data["mount_path"])
	device := strOf(data["device"])
	filesystem := strOf(data["filesystem"])
	capacityBytes := int64(intOf(data["capacity_bytes"]))
	usedBytes := int64(intOf(data["used_bytes"]))
	availableBytes := int64(intOf(data["available_bytes"]))
	usagePct := floatOf(data["usage_pct"])
	status := strOf(data["status"])
	if status == "" {
		status = diskStatus(usagePct)
	}
	targetCount := intOf(data["target_count"])
	servingCount := intOf(data["serving_count"])
	now := nowText()

	_, err = store.Exec(nil,
		`INSERT INTO biz_fs3_disk (cluster_pk, node_id, disk_index, mount_path, device, filesystem,
		 capacity_bytes, used_bytes, available_bytes, usage_pct, status, target_count, serving_count, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		clusterID, nodeID, diskIndex, mountPath, device, filesystem,
		capacityBytes, usedBytes, availableBytes, usagePct, status, targetCount, servingCount, now)
	if err != nil {
		return nil, err
	}

	audit(clusterID, "disk:create", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "success", "创建磁盘元数据", operator)
	return fetchDisk(clusterID, nodeID, int(diskIndex))
}

// UpdateDisk updates editable metadata fields of a disk record.
func UpdateDisk(clusterID int64, nodeID string, diskIndex int, data map[string]any, operator string) (map[string]any, error) {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return nil, notFound("3FS 集群")
	}
	row, err := store.One(nil,
		`SELECT id FROM biz_fs3_disk WHERE cluster_pk=$1 AND node_id=$2 AND disk_index=$3`,
		clusterID, nodeID, diskIndex)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("磁盘")
	}

	sets := []string{}
	args := []any{}
	idx := 1
	appendSet := func(col string, val any) {
		sets = append(sets, fmt.Sprintf("%s=$%d", col, idx))
		args = append(args, val)
		idx++
	}

	if v, ok := data["mount_path"]; ok {
		appendSet("mount_path", strOf(v))
	}
	if v, ok := data["device"]; ok {
		appendSet("device", strOf(v))
	}
	if v, ok := data["filesystem"]; ok {
		appendSet("filesystem", strOf(v))
	}
	if v, ok := data["capacity_bytes"]; ok {
		appendSet("capacity_bytes", int64(intOf(v)))
	}
	if v, ok := data["used_bytes"]; ok {
		appendSet("used_bytes", int64(intOf(v)))
	}
	if v, ok := data["available_bytes"]; ok {
		appendSet("available_bytes", int64(intOf(v)))
	}
	if v, ok := data["usage_pct"]; ok {
		appendSet("usage_pct", floatOf(v))
	}
	if v, ok := data["status"]; ok {
		appendSet("status", strOf(v))
	}
	if v, ok := data["target_count"]; ok {
		appendSet("target_count", intOf(v))
	}
	if v, ok := data["serving_count"]; ok {
		appendSet("serving_count", intOf(v))
	}

	if len(sets) == 0 {
		return fetchDisk(clusterID, nodeID, diskIndex)
	}

	appendSet("updated_at", nowText())
	sql := fmt.Sprintf("UPDATE biz_fs3_disk SET %s WHERE cluster_pk=$%d AND node_id=$%d AND disk_index=$%d",
		strings.Join(sets, ", "), idx, idx+1, idx+2)
	args = append(args, clusterID, nodeID, diskIndex)

	_, err = store.Exec(nil, sql, args...)
	if err != nil {
		return nil, err
	}

	audit(clusterID, "disk:update", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "success", "更新磁盘元数据", operator)
	return fetchDisk(clusterID, nodeID, diskIndex)
}

// CreateTargetByDisk invokes admin_cli create-targets on the specified disk.
// New nodes/disks must first be added to the chain table via update-chain;
// create-targets only walks targets that already exist in routing info.
// This is a real lifecycle operation and is kept behind manual confirmation.
func CreateTargetByDisk(clusterID int64, nodeID string, diskIndex int, operator string) (map[string]any, error) {
	cluster, err := rawCluster(clusterID)
	if err != nil {
		return nil, err
	}
	c, err := newConnector(cluster)
	if err != nil {
		return nil, err
	}
	defer c.Close()

	slots, err := planDiskChainSlots(c, nodeID, int64(diskIndex))
	if err != nil {
		audit(clusterID, "target:create:plan", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	if len(slots) > 0 {
		if err := addDiskChainSlots(c, slots); err != nil {
			audit(clusterID, "target:create:update-chain", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "failed", truncate(err.Error(), 400), operator)
			return nil, err
		}
		audit(clusterID, "target:create:update-chain", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "success",
			fmt.Sprintf("已将 %d 个 target 加入 chain table", len(slots)), operator)
	}

	cmd := fmt.Sprintf("create-targets --node-id %s --disk-index %d --allow-existing-target", nodeID, diskIndex)
	out, err := c.admin(cmd)
	if err != nil {
		audit(clusterID, "target:create", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "failed", truncate(err.Error(), 400), operator)
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), "encounter error") {
			err := stateErr(strings.TrimSpace(line))
			audit(clusterID, "target:create", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "failed", truncate(line, 400), operator)
			return nil, err
		}
	}
	if !strings.Contains(out, "succeeded") {
		audit(clusterID, "target:create", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "failed", "create-targets 未创建任何目标", operator)
		return nil, stateErr("create-targets 未创建任何目标，请检查节点配置、路由信息与 chain table 是否包含该磁盘的 target")
	}
	audit(clusterID, "target:create", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "success", truncate(out, 400), operator)
	_, _ = SyncCluster(clusterID)
	return map[string]any{
		"node_id":       nodeID,
		"disk_index":    diskIndex,
		"action":        "create",
		"chain_updates": len(slots),
		"output":        truncate(out, 2000),
	}, nil
}

// DeleteDisk removes a disk metadata record.
// Phase 1: metadata-only. Phase 2 will remove targets and unmount first.
func DeleteDisk(clusterID int64, nodeID string, diskIndex int, operator string) error {
	if ok, err := hasCluster(clusterID); err != nil || !ok {
		return notFound("3FS 集群")
	}
	row, err := store.One(nil,
		`SELECT id FROM biz_fs3_disk WHERE cluster_pk=$1 AND node_id=$2 AND disk_index=$3`,
		clusterID, nodeID, diskIndex)
	if err != nil {
		return err
	}
	if row == nil {
		return notFound("磁盘")
	}

	// Safety: do not allow deleting a disk that still has targets in snapshot.
	cnt, err := store.Count(nil,
		`SELECT COUNT(*) FROM biz_fs3_target WHERE cluster_pk=$1 AND node_id=$2 AND disk_index=$3`,
		clusterID, nodeID, diskIndex)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return stateErr("该磁盘在快照中仍存在目标记录，请先移除目标或同步最新状态")
	}

	_, err = store.Exec(nil,
		`DELETE FROM biz_fs3_disk WHERE cluster_pk=$1 AND node_id=$2 AND disk_index=$3`,
		clusterID, nodeID, diskIndex)
	if err != nil {
		return err
	}

	audit(clusterID, "disk:delete", fmt.Sprintf("%s-disk%d", nodeID, diskIndex), "success", "删除磁盘元数据", operator)
	return nil
}

func fetchDisk(clusterID int64, nodeID string, diskIndex int) (map[string]any, error) {
	return store.One(nil,
		`SELECT node_id, disk_index, mount_path, device, filesystem,
		        capacity_bytes, used_bytes, available_bytes, usage_pct, status,
		        target_count, serving_count,
		        COALESCE(updated_at,'') AS updated_at
		 FROM biz_fs3_disk WHERE cluster_pk=$1 AND node_id=$2 AND disk_index=$3`,
		clusterID, nodeID, diskIndex)
}
