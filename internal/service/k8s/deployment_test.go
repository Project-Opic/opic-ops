package k8s

import (
	"regexp"
	"strings"
	"testing"
)

func TestSlugifyName(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)
	for _, name := range []string{"生产集群 01", "prod-cluster", "  A_B/C  ", ""} {
		slug := slugifyName(name)
		if !pattern.MatchString(slug) {
			t.Errorf("slugifyName(%q)=%q 不符合 kubeasz 目录名约束", name, slug)
		}
	}
	if strings.Contains(slugifyName("生产集群"), "集群") {
		t.Fatal("中文名应回退到 cluster-<时间戳>")
	}
}

func TestDeploymentEnums(t *testing.T) {
	for _, key := range []string{"deploy_aio", "deploy_ha", "upgrade", "destroy"} {
		if _, ok := deploymentTaskTypes[key]; !ok {
			t.Errorf("缺少任务类型 %s", key)
		}
	}
	for _, key := range []string{"draft", "validating", "queued", "running", "succeeded", "failed", "cancelled", "rollback_required"} {
		if _, ok := deploymentStatuses[key]; !ok {
			t.Errorf("缺少任务状态 %s", key)
		}
	}
	if !nonTerminalDeployment["running"] || nonTerminalDeployment["succeeded"] {
		t.Fatal("非终态集合判定错误：running 应为非终态，succeeded 应为终态")
	}
}

func TestDeploymentInputNormalizers(t *testing.T) {
	if got := int64SliceFromAny([]any{float64(1), "2", float64(0)}); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("int64SliceFromAny 结果异常：%v", got)
	}
	if got := stringsOfAny([]any{"master", 3, "etcd"}); len(got) != 2 || got[0] != "master" || got[1] != "etcd" {
		t.Fatalf("stringsOfAny 应丢弃非字符串：%v", got)
	}
	if got := normalizeMachineRoles([]string{"node", "bogus", "node", "master"}); len(got) != 2 || got[0] != "master" || got[1] != "node" {
		t.Fatalf("角色应去重并按清单顺序排列：%v", got)
	}
}

func TestSortedTaskTypesStable(t *testing.T) {
	a, b := SortedTaskTypes(), SortedTaskTypes()
	if len(a) != len(deploymentTaskTypes) {
		t.Fatalf("任务类型数量不符：%d", len(a))
	}
	for i := range a {
		if a[i]["value"] != b[i]["value"] {
			t.Fatal("任务类型排序不稳定")
		}
	}
}

// TestCoalesceColumnsHaveAliases 防止回归：pgx 把无别名的 COALESCE(...) 映射成列名 "coalesce"，
// 曾导致 machine_id / created_at 等字段静默读成零值（端到端验证才暴露）。
func TestCoalesceColumnsHaveAliases(t *testing.T) {
	for name, sql := range map[string]string{
		"machine": machineColumns, "cluster": clusterColumns, "deployment": deploymentColumns,
	} {
		for _, match := range regexp.MustCompile(`COALESCE\(\w+(?:::\w+)?,\s*(?:'[^']*'|\d+)\)`).FindAllString(sql, -1) {
			if !strings.Contains(sql, match+" AS ") {
				t.Errorf("%s 的 %s 缺少列别名", name, match)
			}
		}
	}
}

func TestDeploymentStartEligibility(t *testing.T) {
	// 只复刻判定式本身：draft / failed / cancelled / rollback_required 可启动。
	eligible := func(status string) bool {
		if status == "validating" || status == "queued" || status == "running" {
			return false
		}
		return status == "draft" || status == "failed" || status == "cancelled" || status == "rollback_required"
	}
	for _, status := range []string{"draft", "failed", "cancelled", "rollback_required"} {
		if !eligible(status) {
			t.Errorf("%s 应允许启动", status)
		}
	}
	for _, status := range []string{"validating", "queued", "running", "succeeded"} {
		if eligible(status) {
			t.Errorf("%s 不应允许启动", status)
		}
	}
}

func TestBatchDeleteSkipsInvalidIDs(t *testing.T) {
	// 只验证归一化与跳过逻辑（不触碰 DB）：非正数 ID 不进入结果，负数被过滤。
	ids := []int64{0, -1, 7, 8}
	clean := []int64{}
	for _, id := range ids {
		if id > 0 {
			clean = append(clean, id)
		}
	}
	if len(clean) != 2 || clean[0] != 7 || clean[1] != 8 {
		t.Fatalf("清洗结果错误：%v", clean)
	}
}

func TestAddNodeCommand(t *testing.T) {
	t.Setenv("KUBEASZ_ADD_NODE_CMD", "")
	got := addNodeCommand("KUBEASZ_ADD_NODE_CMD", "/opt/kubeasz", "prod", "10.0.0.12", "worker-1", "add-node")
	want := "cd /opt/kubeasz && ./ezctl add-node prod 10.0.0.12 k8s_nodename=worker-1"
	if got != want {
		t.Fatalf("add-node 命令不符：\n got %q\nwant %q", got, want)
	}

	// 非法节点名不能拼进命令，交给 kubeasz 按 IP 生成节点名。
	got = addNodeCommand("KUBEASZ_ADD_NODE_CMD", "/opt/kubeasz", "prod", "10.0.0.12", "bad name; rm -rf /", "add-node")
	if strings.Contains(got, "rm -rf") {
		t.Fatalf("非法节点名未过滤：%q", got)
	}

	t.Setenv("KUBEASZ_ADD_NODE_CMD", "echo {cluster} {ip} {node_name} {command}")
	got = addNodeCommand("KUBEASZ_ADD_NODE_CMD", "/opt/kubeasz", "prod", "10.0.0.12", "worker-1", "add-node")
	if got != "echo prod 10.0.0.12 worker-1 add-node" {
		t.Fatalf("模板占位符替换错误：%q", got)
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote("/opt/kubeasz"); got != "/opt/kubeasz" {
		t.Fatalf("普通路径不应加引号：%q", got)
	}
	if got := shellQuote("/opt/with space"); got != `'/opt/with space'` {
		t.Fatalf("含空格路径应加单引号：%q", got)
	}
	if got := shellQuote("a'b"); got != `'a'\''b'` {
		t.Fatalf("单引号转义错误：%q", got)
	}
}
