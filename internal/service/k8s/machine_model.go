// Package k8s —— 机器管理数据模型与持久化接缝（B 层 k8s_machine）。
// 参照：k8smanager@1b6a1d82 backend/k8s_machine/models.py:7-300
package k8s

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Machine 对齐上游 Machine：连接信息明文保存，SSH 密码只存密文（C001）。
type Machine struct {
	ID                int64
	OrganizationID    int64
	Name              string
	IPAddress         string
	SSHPort           int64
	SSHUser           string
	Roles             []string
	ClusterName       string
	Status            string
	LastTestMessage   string
	LastTestedAt      string
	Remark            string
	EncryptedPassword string
	PasswordRotatedAt string
	CreatedAt         string
	UpdatedAt         string
}

// MachineMetric 对齐上游 MachineMetric：一机一行的水位缓存。
// 三个使用率用 *float64：nil 表示「没采到」，与 0% 严格区分。
type MachineMetric struct {
	MachineID     int64
	Status        string
	Error         string
	Hostname      string
	CPUPercent    *float64
	MemoryPercent *float64
	DiskPercent   *float64
	SampledAt     string
}

// MachineQuery 是列表查询条件：q 走多字段 OR（含集群展示名的反查），status 精确过滤。
type MachineQuery struct {
	Page, Size int
	Q          string
	Status     string
	Role       string
}

// machineRoleCodes 是合法角色清单，顺序即界面展示顺序（对齐 Machine.ROLES）。
var machineRoleCodes = []string{"master", "node", "etcd", "loadbalancer", "deployer"}

var machineRoleLabels = map[string]string{
	"master": "master", "node": "node", "etcd": "etcd", "loadbalancer": "负载均衡", "deployer": "部署机",
}

var machineStatusLabels = map[string]string{
	"unknown": "未知", "available": "可用", "unavailable": "不可用", "disabled": "已禁用",
}

// normalizeMachineRoles 把外部输入归一化为合法、去重、按清单顺序排列的角色代码。
// 逐条对齐上游 normalize_machine_roles：非法值与重复值丢弃，空输入返回空列表。
func normalizeMachineRoles(values []string) []string {
	picked := make(map[string]bool, len(values))
	for _, v := range values {
		picked[strings.TrimSpace(v)] = true
	}
	out := make([]string, 0, len(machineRoleCodes))
	for _, code := range machineRoleCodes {
		if picked[code] {
			out = append(out, code)
		}
	}
	return out
}

// roleDisplay 拼出「master / etcd」形式的展示文本，未分配时返回「未分配」。
func roleDisplay(roles []string) string {
	codes := normalizeMachineRoles(roles)
	if len(codes) == 0 {
		return "未分配"
	}
	labels := make([]string, 0, len(codes))
	for _, code := range codes {
		if label, ok := machineRoleLabels[code]; ok {
			labels = append(labels, label)
		} else {
			labels = append(labels, code)
		}
	}
	return strings.Join(labels, " / ")
}

// machineStore 是持久化接缝；测试注入内存实现，生产走 PostgreSQL。
type machineStore interface {
	ListMachines(MachineQuery) ([]Machine, int64, error)
	GetMachine(id int64) (*Machine, error)
	GetMachineByIP(ip string, excludeID int64) (*Machine, error)
	InsertMachine(*Machine) error
	UpdateMachine(*Machine) error
	DeleteMachine(id int64) error
	UpdateMachineRoles(id int64, roles []string, clusterName string) error
	MarkMachineTest(id int64, status, message, testedAt string) error

	GetMetric(machineID int64) (*MachineMetric, error)
	UpsertMetric(*MachineMetric) error
	ListMetrics(machineIDs []int64) ([]MachineMetric, error)
}

var machineDB machineStore = pgMachineStore{}

// SetMachineStore 仅供测试注入。
func SetMachineStore(s machineStore) { machineDB = s }

type pgMachineStore struct{}

const machineColumns = `id, COALESCE(organization_id, 0) AS organization_id, name, ip_address, ssh_port, ssh_user,
 COALESCE(roles::text, '[]') AS roles, cluster_name, status, last_test_message, COALESCE(last_tested_at, '') AS last_tested_at,
 COALESCE(remark, '') AS remark, encrypted_password, COALESCE(password_rotated_at, '') AS password_rotated_at,
 COALESCE(created_at, '') AS created_at, COALESCE(updated_at, '') AS updated_at`

func scanMachine(m map[string]any) Machine {
	return Machine{
		ID:                intOf(m["id"]),
		OrganizationID:    intOf(m["organization_id"]),
		Name:              strOf(m["name"]),
		IPAddress:         strOf(m["ip_address"]),
		SSHPort:           intOf(m["ssh_port"]),
		SSHUser:           strOf(m["ssh_user"]),
		Roles:             decodeRoles(strOf(m["roles"])),
		ClusterName:       strOf(m["cluster_name"]),
		Status:            strOf(m["status"]),
		LastTestMessage:   strOf(m["last_test_message"]),
		LastTestedAt:      strOf(m["last_tested_at"]),
		Remark:            strOf(m["remark"]),
		EncryptedPassword: strOf(m["encrypted_password"]),
		PasswordRotatedAt: strOf(m["password_rotated_at"]),
		CreatedAt:         strOf(m["created_at"]),
		UpdatedAt:         strOf(m["updated_at"]),
	}
}

// decodeRoles 把 JSONB 文本解成角色切片，解不动时按空列表处理（不报错，与上游 JSONField 容错一致）。
func decodeRoles(text string) []string {
	if strings.TrimSpace(text) == "" {
		return []string{}
	}
	var raw []string
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return []string{}
	}
	return normalizeMachineRoles(raw)
}

func encodeRoles(roles []string) string {
	if roles == nil {
		roles = []string{}
	}
	data, err := json.Marshal(roles)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func (pgMachineStore) ListMachines(q MachineQuery) ([]Machine, int64, error) {
	where := " WHERE 1=1"
	args := []any{}
	if q.Q != "" {
		// 上游 search_fields = name/ip_address/ssh_user/cluster_name/remark，另外把集群**展示名**
		// 反查成 slug 一并命中：用户照着屏幕上看到的名称搜，只匹配 slug 会一台都搜不出来。
		args = append(args, "%"+q.Q+"%")
		where += fmt.Sprintf(` AND (name ILIKE $1 OR ip_address ILIKE $1 OR ssh_user ILIKE $1
			OR cluster_name ILIKE $1 OR remark ILIKE $1
			OR cluster_name IN (SELECT slug FROM biz_k8s_cluster WHERE slug <> '' AND name ILIKE $1))`)
	}
	if q.Status != "" {
		args = append(args, q.Status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}
	if q.Role != "" {
		args = append(args, encodeRoles([]string{q.Role}))
		where += fmt.Sprintf(" AND roles @> $%d::jsonb", len(args))
	}
	total, err := ops.Count("SELECT COUNT(*) FROM biz_k8s_machine"+where, args...)
	if err != nil {
		return nil, 0, err
	}
	page, size := q.Page, q.Size
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 10
	}
	args = append(args, size, (page-1)*size)
	// 排序口径对齐上游 Case/When：可用 → 未知 → 不可用 → 已禁用，其余最后，再按名称。
	rows, err := ops.List(`SELECT `+machineColumns+` FROM biz_k8s_machine`+where+
		fmt.Sprintf(` ORDER BY CASE status WHEN 'available' THEN 0 WHEN 'unknown' THEN 1
			WHEN 'unavailable' THEN 2 WHEN 'disabled' THEN 3 ELSE 4 END, name, id
			LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Machine, 0, len(rows))
	for _, row := range rows {
		out = append(out, scanMachine(row))
	}
	return out, total, nil
}

func (pgMachineStore) GetMachine(id int64) (*Machine, error) {
	row, err := ops.One("SELECT "+machineColumns+" FROM biz_k8s_machine WHERE id = $1", id)
	if err != nil || row == nil {
		return nil, err
	}
	m := scanMachine(row)
	return &m, nil
}

// GetMachineByIP 用于唯一性预检：excludeID>0 时排除自身（更新场景）。
func (pgMachineStore) GetMachineByIP(ip string, excludeID int64) (*Machine, error) {
	row, err := ops.One("SELECT "+machineColumns+" FROM biz_k8s_machine WHERE ip_address = $1 AND id <> $2", ip, excludeID)
	if err != nil || row == nil {
		return nil, err
	}
	m := scanMachine(row)
	return &m, nil
}

func (pgMachineStore) InsertMachine(m *Machine) error {
	row, err := ops.One(`INSERT INTO biz_k8s_machine
		(organization_id, name, ip_address, ssh_port, ssh_user, roles, cluster_name, status,
		 remark, encrypted_password, password_rotated_at)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10,$11) RETURNING id`,
		m.OrganizationID, m.Name, m.IPAddress, m.SSHPort, m.SSHUser, encodeRoles(m.Roles),
		m.ClusterName, m.Status, m.Remark, m.EncryptedPassword, nullText(m.PasswordRotatedAt))
	if err != nil {
		return err
	}
	m.ID = intOf(row["id"])
	return nil
}

func (pgMachineStore) UpdateMachine(m *Machine) error {
	_, err := ops.Exec(`UPDATE biz_k8s_machine SET name=$1, ip_address=$2, ssh_port=$3, ssh_user=$4,
		status=$5, remark=$6, encrypted_password=$7, password_rotated_at=$8,
		updated_at=to_char(now(), 'YYYY-MM-DD HH24:MI:SS') WHERE id=$9`,
		m.Name, m.IPAddress, m.SSHPort, m.SSHUser, m.Status, m.Remark,
		m.EncryptedPassword, nullText(m.PasswordRotatedAt), m.ID)
	return err
}

func (pgMachineStore) DeleteMachine(id int64) error {
	_, err := ops.Exec("DELETE FROM biz_k8s_machine WHERE id = $1", id)
	return err
}

// UpdateMachineRoles 只改归属，不碰连接信息：assign/unassign 与集群删除解绑共用这一个写口。
func (pgMachineStore) UpdateMachineRoles(id int64, roles []string, clusterName string) error {
	_, err := ops.Exec(`UPDATE biz_k8s_machine SET roles=$1::jsonb, cluster_name=$2,
		updated_at=to_char(now(), 'YYYY-MM-DD HH24:MI:SS') WHERE id=$3`,
		encodeRoles(roles), clusterName, id)
	return err
}

// MarkMachineTest 记录检测结论；已禁用（disabled）的机器不因检测结果改状态（上游 mark_test_result 同口径）。
func (pgMachineStore) MarkMachineTest(id int64, status, message, testedAt string) error {
	_, err := ops.Exec(`UPDATE biz_k8s_machine SET status = CASE WHEN status = 'disabled' THEN status ELSE $1 END,
		last_test_message=$2, last_tested_at=$3,
		updated_at=to_char(now(), 'YYYY-MM-DD HH24:MI:SS') WHERE id=$4`, status, message, testedAt, id)
	return err
}

const metricColumns = `machine_id, status, error, hostname, cpu_percent, memory_percent,
 disk_percent, COALESCE(sampled_at, '') AS sampled_at`

func scanMetric(m map[string]any) MachineMetric {
	return MachineMetric{
		MachineID:     intOf(m["machine_id"]),
		Status:        strOf(m["status"]),
		Error:         strOf(m["error"]),
		Hostname:      strOf(m["hostname"]),
		CPUPercent:    floatPtr(m["cpu_percent"]),
		MemoryPercent: floatPtr(m["memory_percent"]),
		DiskPercent:   floatPtr(m["disk_percent"]),
		SampledAt:     strOf(m["sampled_at"]),
	}
}

// floatPtr 保留 NULL 语义：nil 说明这一项没采到，界面显示「—」。
func floatPtr(v any) *float64 {
	if v == nil {
		return nil
	}
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case float32:
		f = float64(x)
	case int64:
		f = float64(x)
	default:
		return nil
	}
	return &f
}

func (pgMachineStore) GetMetric(machineID int64) (*MachineMetric, error) {
	row, err := ops.One("SELECT "+metricColumns+" FROM biz_k8s_machine_metric WHERE machine_id = $1", machineID)
	if err != nil || row == nil {
		return nil, err
	}
	item := scanMetric(row)
	return &item, nil
}

func (pgMachineStore) ListMetrics(machineIDs []int64) ([]MachineMetric, error) {
	if len(machineIDs) == 0 {
		return []MachineMetric{}, nil
	}
	rows, err := ops.List("SELECT "+metricColumns+" FROM biz_k8s_machine_metric WHERE machine_id = ANY($1)", int64Slice(machineIDs))
	if err != nil {
		return nil, err
	}
	out := make([]MachineMetric, 0, len(rows))
	for _, row := range rows {
		out = append(out, scanMetric(row))
	}
	return out, nil
}

func (pgMachineStore) UpsertMetric(m *MachineMetric) error {
	_, err := ops.Exec(`INSERT INTO biz_k8s_machine_metric
		(machine_id, status, error, hostname, cpu_percent, memory_percent, disk_percent, sampled_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (machine_id) DO UPDATE SET status=EXCLUDED.status, error=EXCLUDED.error,
		 hostname=EXCLUDED.hostname, cpu_percent=EXCLUDED.cpu_percent,
		 memory_percent=EXCLUDED.memory_percent, disk_percent=EXCLUDED.disk_percent,
		 sampled_at=EXCLUDED.sampled_at, updated_at=to_char(now(), 'YYYY-MM-DD HH24:MI:SS')`,
		m.MachineID, m.Status, m.Error, m.Hostname, m.CPUPercent, m.MemoryPercent,
		m.DiskPercent, m.SampledAt)
	return err
}

// int64Slice 把切片转成 pgx 认的数组实参（pq.Array 未引入，用原生 ANY($1) + []int64 亦可，
// 但 pgx 对 []int64 的编码支持稳定，故直接用）。
func int64Slice(values []int64) any { return values }

// sortMachinesByName 供汇总与批量接口保持稳定输出顺序。
func sortMachinesByName(rows []Machine) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Name == rows[j].Name {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Name < rows[j].Name
	})
}
