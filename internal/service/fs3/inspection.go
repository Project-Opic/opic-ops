package fs3

import (
	"fmt"
	"strings"
	"time"

	"gitcode.com/opic-ontology/opic-techbase/internal/store"
)

type inspectItem struct {
	Category string `json:"category"`
	Target   string `json:"target"`
	Item     string `json:"item"`
	Status   string `json:"status"`
	Message  string `json:"message"`
	Detail   any    `json:"detail"`
}

func ListInspections(clusterPK int64, page, size int, status string) (map[string]any, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 10
	}
	where := " WHERE cluster_pk=$1"
	args := []any{clusterPK}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.TrimSpace(status))
		where += fmt.Sprintf(" AND status=$%d", len(args))
	}
	total, err := store.Count(nil, "SELECT COUNT(*) FROM biz_fs3_inspection"+where, args...)
	if err != nil {
		return nil, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := store.List(nil, `SELECT id,cluster_pk,name,status,score,total_items,passed_items,
		warning_items,failed_items,summary,COALESCE(started_at,'') AS started_at,
		COALESCE(finished_at,'') AS finished_at,created_by,COALESCE(created_at,'') AS created_at
		FROM biz_fs3_inspection`+where+
		fmt.Sprintf(" ORDER BY id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, err
	}
	return map[string]any{"list": rows, "total": total, "page": page, "size": size}, nil
}

func GetInspection(id int64) (map[string]any, error) {
	row, err := store.One(nil, `SELECT id,cluster_pk,name,status,score,total_items,passed_items,
		warning_items,failed_items,summary,COALESCE(started_at,'') AS started_at,
		COALESCE(finished_at,'') AS finished_at,created_by,COALESCE(created_at,'') AS created_at,
		detail FROM biz_fs3_inspection WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("巡检记录不存在")
	}
	items, err := store.List(nil, `SELECT id,category,target,item,status,message,detail
		FROM biz_fs3_inspection_item WHERE inspection_id=$1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	row["items"] = items
	return row, nil
}

// RunInspection 执行一次全量巡检并落库。
func RunInspection(clusterPK int64, name, operator string) (map[string]any, error) {
	cluster, err := GetCluster(clusterPK)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = "3FS 巡检 " + time.Now().Format("2006-01-02 15:04:05")
	}
	started := nowText()
	// 以最新同步结果作为巡检输入；同步失败时仍按已有快照出报告，但记录连通性失败。
	syncErr := error(nil)
	if _, err := SyncCluster(clusterPK); err != nil {
		syncErr = err
	}
	nodes, _ := ListNodes(clusterPK)
	disks, _ := ListDisks(clusterPK)
	chains, _ := ListChains(clusterPK)
	targets, _ := ListTargets(clusterPK, 1, 500, "", "")

	items := make([]inspectItem, 0, 64)
	add := func(category, target, item, status, message string, detail any) {
		items = append(items, inspectItem{Category: category, Target: target, Item: item, Status: status, Message: message, Detail: detail})
	}

	if syncErr != nil {
		add("连通性", strOf(cluster["name"]), "admin_cli 连接", "fail", truncate(syncErr.Error(), 300), nil)
	} else {
		add("连通性", strOf(cluster["name"]), "admin_cli 连接", "pass", "list-nodes/list-chains/list-targets 采集成功", nil)
	}

	primary := ""
	nodeTypes := map[string]int{}
	for _, n := range nodes {
		t := strOf(n["node_type"])
		nodeTypes[t]++
		if t == "MGMTD" && strings.Contains(strOf(n["status"]), "PRIMARY") {
			primary = strOf(n["hostname"])
		}
	}
	if primary != "" {
		add("元数据", primary, "Mgmtd 主节点", "pass", "存在 PRIMARY_MGMTD", nil)
	} else {
		add("元数据", "mgmtd", "Mgmtd 主节点", "fail", "未发现 PRIMARY_MGMTD", nil)
	}
	for _, typ := range []string{"MGMTD", "META", "STORAGE"} {
		if nodeTypes[typ] == 0 {
			add("节点", typ, "节点类型存在性", "fail", "该类型节点数量为 0", nil)
		}
	}

	now := time.Now().UTC()
	for _, n := range nodes {
		host := strOf(n["hostname"])
		hb := strOf(n["last_heartbeat"])
		status := strOf(n["status"])
		if strings.Contains(status, "PRIMARY") || hb == "" || hb == "N/A" {
			add("节点心跳", host, "心跳", "pass", "主 Mgmtd / 无心跳口径", nil)
			continue
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", hb, time.UTC)
		if err != nil {
			add("节点心跳", host, "心跳", "warn", "心跳时间无法解析: "+hb, nil)
			continue
		}
		age := now.Sub(t).Seconds()
		switch {
		case age > 300:
			add("节点心跳", host, "心跳", "fail", fmt.Sprintf("心跳已过期 %.0f 秒", age), nil)
		case age > 120:
			add("节点心跳", host, "心跳", "warn", fmt.Sprintf("心跳延迟 %.0f 秒", age), nil)
		default:
			add("节点心跳", host, "心跳", "pass", fmt.Sprintf("心跳正常（%.0f 秒前）", age), nil)
		}
	}

	unhealthyChains := 0
	for _, ch := range chains {
		if strOf(ch["status"]) != "SERVING" {
			unhealthyChains++
		}
	}
	if unhealthyChains == 0 {
		add("链状态", "all", "链服务状态", "pass", fmt.Sprintf("%d 条链全部 SERVING", len(chains)), nil)
	} else {
		add("链状态", "all", "链服务状态", "fail", fmt.Sprintf("%d/%d 条链非 SERVING", unhealthyChains, len(chains)), nil)
	}

	// 目标状态按（节点, 磁盘）聚合。
	type key struct {
		node string
		disk int64
	}
	agg := map[key]map[string]int{}
	targetList, _ := targets["list"].([]map[string]any)
	for _, t := range targetList {
		k := key{strOf(t["node_id"]), intOf(t["disk_index"])}
		if agg[k] == nil {
			agg[k] = map[string]int{"total": 0, "offline": 0}
		}
		agg[k]["total"]++
		if strOf(t["public_state"]) != "SERVING" || strOf(t["local_state"]) != "UPTODATE" {
			agg[k]["offline"]++
		}
	}
	for k, v := range agg {
		target := fmt.Sprintf("%s / disk%d", k.node, k.disk)
		if v["offline"] == 0 {
			add("目标状态", target, "目标副本", "pass", fmt.Sprintf("%d 个目标全部 SERVING/UPTODATE", v["total"]), nil)
		} else {
			add("目标状态", target, "目标副本", "fail", fmt.Sprintf("%d/%d 个目标离线", v["offline"], v["total"]), nil)
		}
	}

	for _, d := range disks {
		target := fmt.Sprintf("%s %s", strOf(d["node_id"]), strOf(d["mount_path"]))
		pct := floatOf(d["usage_pct"])
		switch strOf(d["status"]) {
		case "critical":
			add("磁盘容量", target, "使用率", "fail", fmt.Sprintf("使用率 %.2f%%（>=95%%）", pct), nil)
		case "warning":
			add("磁盘容量", target, "使用率", "warn", fmt.Sprintf("使用率 %.2f%%（>=85%%）", pct), nil)
		default:
			add("磁盘容量", target, "使用率", "pass", fmt.Sprintf("使用率 %.2f%%", pct), nil)
		}
	}

	clients := intOf(cluster["client_count"])
	if clients > 0 {
		add("客户端", "fuse", "客户端连接", "pass", fmt.Sprintf("%d 个客户端在线", clients), nil)
	} else {
		add("客户端", "fuse", "客户端连接", "warn", "当前无客户端连接", nil)
	}

	totalCap := intOf(cluster["total_capacity_bytes"])
	usedCap := intOf(cluster["used_capacity_bytes"])
	if totalCap > 0 {
		pct := float64(usedCap) * 100 / float64(totalCap)
		switch {
		case pct >= 90:
			add("容量水位", "cluster", "整体使用率", "fail", fmt.Sprintf("%.2f%%", pct), nil)
		case pct >= 80:
			add("容量水位", "cluster", "整体使用率", "warn", fmt.Sprintf("%.2f%%", pct), nil)
		default:
			add("容量水位", "cluster", "整体使用率", "pass", fmt.Sprintf("%.2f%%", pct), nil)
		}
	}

	pass, warn, fail := 0, 0, 0
	for _, it := range items {
		switch it.Status {
		case "pass":
			pass++
		case "warn":
			warn++
		default:
			fail++
		}
	}
	total := len(items)
	score := 100
	if total > 0 {
		score = int(float64(pass)*100/float64(total) + float64(warn)*50/float64(total) + 0.5)
	}
	overall := "pass"
	if fail > 0 {
		overall = "fail"
	} else if warn > 0 {
		overall = "warning"
	}
	summary := fmt.Sprintf("共 %d 项：通过 %d，警告 %d，失败 %d；健康评分 %d", total, pass, warn, fail, score)
	finished := nowText()
	detail := map[string]any{"pass": pass, "warn": warn, "fail": fail, "score": score, "bytes_total": totalCap, "bytes_used": usedCap}
	if syncErr != nil {
		detail["sync_error"] = syncErr.Error()
	}

	row, err := store.One(nil, `INSERT INTO biz_fs3_inspection
		(cluster_pk,name,status,score,total_items,passed_items,warning_items,failed_items,summary,detail,
		 started_at,finished_at,created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,CAST($10 AS jsonb),$11,$12,$13) RETURNING id`,
		clusterPK, name, overall, score, total, pass, warn, fail, summary, jsonText(detail), started, finished, operator)
	if err != nil {
		return nil, err
	}
	id := intOf(row["id"])
	for _, it := range items {
		if _, err := store.Exec(nil, `INSERT INTO biz_fs3_inspection_item
			(inspection_id,category,target,item,status,message,detail)
			VALUES ($1,$2,$3,$4,$5,$6,CAST($7 AS jsonb))`,
			id, it.Category, it.Target, it.Item, it.Status, it.Message, jsonText(it.Detail)); err != nil {
			return nil, err
		}
	}
	audit(clusterPK, "inspection:run", name, "success", summary, operator)
	return GetInspection(id)
}
