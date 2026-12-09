package fs3

import (
	"strings"
	"testing"
)

func TestRequireNumericID(t *testing.T) {
	for _, value := range []string{"10000", "0", "123456789"} {
		if err := requireNumericID("node_id", value); err != nil {
			t.Errorf("合法 node_id %q 不应报错：%v", value, err)
		}
	}
	for _, value := range []string{"", "12a", "1 2", "-1", "1;rm"} {
		if err := requireNumericID("node_id", value); err == nil {
			t.Errorf("非法 node_id %q 应报错", value)
		}
	}
}

func TestMkfsCommand(t *testing.T) {
	cases := map[string]string{
		"ext4":   "mkfs.ext4 -F /dev/sdb",
		"xfs":    "mkfs.xfs -f /dev/sdb",
		"btrfs":  "mkfs.btrfs -f /dev/sdb",
		"custom": "mkfs -t custom /dev/sdb",
	}
	for fsType, want := range cases {
		if got := mkfsCommand(fsType, "/dev/sdb"); got != want {
			t.Errorf("mkfsCommand(%q)=%q，期望 %q", fsType, got, want)
		}
	}
}

func TestExpandDropChainTableCommand(t *testing.T) {
	tpl := "drop --table {chain_table_id} --version {version} --name {pool_name}"
	got := expandDropChainTableCommand(tpl, 12, 3, "stage-pool")
	want := "drop --table 12 --version 3 --name stage-pool"
	if got != want {
		t.Fatalf("命令模板替换错误：\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "{") {
		t.Fatalf("仍有未替换的占位符：%q", got)
	}
}

func TestDropChainTableExecutor(t *testing.T) {
	if got := dropChainTableExecutor(""); got != "admin_cli" {
		t.Errorf("未配置 Pod 时应使用 admin_cli，得到 %q", got)
	}
	if got := dropChainTableExecutor("  "); got != "admin_cli" {
		t.Errorf("空白 Pod 应回退 admin_cli，得到 %q", got)
	}
	if got := dropChainTableExecutor("fdb-meta-3fs-log-26749"); got != "pod:fdb-meta-3fs-log-26749" {
		t.Errorf("配置 Pod 时应使用 pod 执行器，得到 %q", got)
	}
}

func TestShellSafeTokenPattern(t *testing.T) {
	for _, ok := range []string{"stage-pool", "drill_pool.1", "SZ-Bl-9"} {
		if !shellSafeTokenPattern.MatchString(ok) {
			t.Errorf("%q 应通过 shell 白名单校验", ok)
		}
	}
	for _, bad := range []string{"a;b", "a$(id)", "a b", "a`id`", "a|b", "a/b", "../x"} {
		if shellSafeTokenPattern.MatchString(bad) {
			t.Errorf("%q 不应通过 shell 白名单校验", bad)
		}
	}
}

func TestTargetIDEncoding(t *testing.T) {
	cases := []struct {
		prefix, nodeID, diskIndex, targetIndex int64
		want                                   string
	}{
		{1, 10003, 0, 0, "101000300101"},
		{1, 10003, 0, 23, "101000300124"},
		{1, 10003, 1, 0, "101000300201"},
		{1, 10000, 0, 0, "101000000101"},
	}
	for _, tc := range cases {
		got := formatTargetID(tc.prefix, tc.nodeID, tc.diskIndex, tc.targetIndex)
		if got != tc.want {
			t.Errorf("formatTargetID(%d,%d,%d,%d)=%q，期望 %q",
				tc.prefix, tc.nodeID, tc.diskIndex, tc.targetIndex, got, tc.want)
		}
		prefix, nodeID, diskIndex, targetIndex, ok := parseTargetID(got)
		if !ok || prefix != tc.prefix || nodeID != tc.nodeID || diskIndex != tc.diskIndex || targetIndex != tc.targetIndex {
			t.Errorf("parseTargetID(%q) 回环失败：%d %d %d %d ok=%v", got, prefix, nodeID, diskIndex, targetIndex, ok)
		}
	}

	// 历史手工 ID（以 00 结尾）不符合标准编码，应拒绝而不是误算磁盘/序号。
	if _, _, _, _, ok := parseTargetID("101000000300"); ok {
		t.Error("非标准 target id 不应解析成功")
	}
}

func TestChainDiskIndex(t *testing.T) {
	cases := map[string]int64{
		"900100001": 0,
		"900100024": 0,
		"900200001": 1,
		"900200024": 1,
		"900300001": 2,
	}
	for chainID, want := range cases {
		got, ok := chainDiskIndex(chainID)
		if !ok || got != want {
			t.Errorf("chainDiskIndex(%q)=%d ok=%v，期望 %d", chainID, got, ok, want)
		}
	}
	if _, ok := chainDiskIndex("not-a-chain"); ok {
		t.Error("非法 chain id 不应解析成功")
	}
}
