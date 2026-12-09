# 3FS 存储全生命周期 · 测试案例与测试报告（2026-12-09）

**测试环境**：http://10.26.8.157:9680（后端）/ ALI3FS 集群（10.26.8.159/160/161 masters，158/157 workers）
**测试对象**：3FS 存储全生命周期能力（节点扩容 / 磁盘与 target / 存储池登记与销毁 / chain table 清理）
**关联代码**：`internal/service/fs3/`（lifecycle.go / client.go / disk.go）、`internal/service/k8s/deployment.go`
**测试资产**：
- 单元测试：`opic-ops/internal/service/fs3/lifecycle_test.go`（`go test -count=1 ./internal/service/fs3/` ✅）、`opic-ops/internal/service/k8s/deployment_test.go`（✅）
- API 回归：`opic-ops/tests/e2e/fs3_lifecycle_test.py`（本目录结果）
- 全链路演练：2026-12-09 16:47/19:40/20:20/21:10 四轮（详见第四节）

---

## 一、单元测试（Go）

| 用例 | 验证点 | 结果 |
|---|---|---|
| TestRequireNumericID | 数字 ID 校验（拒绝空/负数/注入字符） | ✅ |
| TestMkfsCommand | 文件系统格式化命令拼装 | ✅ |
| TestExpandDropChainTableCommand | `{chain_table_id}` `{version}` `{pool_name}` 占位符替换 | ✅ |
| TestDropChainTableExecutor | 执行器选择：未配置 Pod→admin_cli；配置→pod:<name> | ✅ 本次新增 |
| TestShellSafeTokenPattern | pod/sh 模式下池名白名单（拒绝 `;` `$()` 反引号 空格等） | ✅ 本次新增 |
| TestTargetIDEncoding | 标准 target ID 公式 `((prefix*1e6+nodeId)*1000+(diskIndex+1))*100+(targetIndex+1)` | ✅ |
| k8s/deployment_test.go | ezctl add-node 命令生成（`k8s_nodename=` host var 形态） | ✅ |

## 二、API 回归用例（fs3_lifecycle_test.py，12 例）

| 用例 | 名称 | 结果 |
|---|---|---|
| TC-L01 | 集群概览健康（health=healthy，target≥168） | ✅ |
| TC-L02 | 节点快照（STORAGE 节点 ≥4，含 158 扩容的 10003） | ✅ |
| TC-L03 | 目标状态（168 全部 SERVING，无 OFFLINE） | ✅ |
| TC-L04 | 链式表无演练残留（仅表 1/表 3） | ✅ |
| TC-L05 | 157 扩容任务台账（`aw-6-157manual09dec` succeeded） | ✅ |
| TC-L06 | 存储池元数据对账（2 池，replica_count=3 与实际一致） | ✅ |
| TC-L07 | 负向：共享 chain table 销毁拒绝（stage-pool 销毁→“仍被另外 1 个存储池引用”） | ✅ |
| TC-L08a | 演练前置：创建一次性 chain table（**环境阻塞**，见第五节） | ⚠️ |
| TC-L08b | 演练前置：登记 drill 池 | ✅ |
| TC-L08 | 负向：错误确认名销毁拒绝 | ✅ |
| TC-L09 | 销毁全链路（executor=pod:*，输出 DROP_CHAIN_TABLE_OK） | ✅ |
| TC-L10 | FDB key 清除校验（**环境阻塞**标记 SKIP） | ⚠️ |

最近一轮运行：`total=12 pass=10 fail=1 skip=1`（TC-L08a 因环境 FDB 抖动未能在 180s 内等到稳定窗口；TC-L09 在“database is unavailable”抖动下依靠重试仍完成提交）。

**12-09 晚间复跑（环境事故持续期间）**：`total=12 pass=9 fail=3`——TC-L01~L07 只读/负向用例全部通过；TC-L08a/09/10 被持续中的 FDB crashloop 阻塞（TC-L09 在后端 120s 超时+重试下仍 `timed out`）。演练残留已手工清理（`drill-pool-l97` 已删除，仅剩 2 个真实池）。

## 三、全链路演练实录（2026-12-09 16:47，环境稳定窗口）

**场景**：存储池登记 → 二次确认拒绝 → 销毁（chain table 清理 + 元数据删除）→ 三层验证。

1. **前置**：`upload-chain-table 99`（复制表 3 的 24 条链，RF1，v1）→ `list-chain-tables` 出现 `99 1 24 1 drill-pool-destroy` ✅
2. **登记**：`POST /api/v1/fs3/clusters/1/pools` → `drill-pool-99`（id=3，table=99，v1）✅
3. **负向**：销毁确认名错误 → `SYS1001 请输入正确的存储池名称以确认销毁`，审计 #64 rejected ✅
4. **销毁**：`POST /api/v1/fs3/pools/3/destroy confirm_name=drill-pool-99` →
   ```json
   {"admin_cli_executed": true,
    "admin_cli_output": ">>> writemode on\n>>> clearrange CHITc CHITd\nCommitted (2017174593783)\nDROP_CHAIN_TABLE_OK\n",
    "executor": "pod:fdb-meta-3fs-log-26749",
    "pool_id": 3, "pool_name": "drill-pool-99"}
   ```
   审计 #65 success ✅
5. **元数据验证**：`biz_fs3_pool` 仅剩 stage-pool / sz-bl-kvcache-ha ✅
6. **FDB 验证**：`getrangekeys CHIT+0x63 .. CHIT+0x64` 区间为空（key = `CHIT`+LE32(id)+LE32(ver)）✅
7. **mgmtd 内存清理**：逐个删除 `mgmtd-3fs` Pod 从 FDB 重载（首次删除后 standby 短暂连旧主 IP，再删一次恢复 HEARTBEAT_CONNECTED）→ `list-chain-tables` 不再包含 99 ✅
8. **数据面无损**：全程 168 个 target `SERVING/UPTODATE`，4 存储节点 + 3 meta 心跳正常 ✅

## 四、节点扩容验收（worker-157，2026-12-09 15:03）

| 验收项 | 结果 |
|---|---|
| `ezctl add-node` 完整跑通（failed=0，日志 /tmp/addnode_157_fix.log） | ✅ |
| 节点 `k8s-10-0-0-57` Ready（v1.36.3，containerd 2.3.3 隔离实例） | ✅ |
| 系统 hostname 保持 `ali157`（DRBD/keepalived 依赖） | ✅ |
| kubelet/kube-proxy/kube-lb/containerd-k8s active | ✅ |
| Harbor=200、DRBD Secondary/UpToDate、keepalived active、Redis 主从+sentinel 正常 | ✅ |
| taint `opic.local/role=infra:NoSchedule`（fuse-3fs 因 erdma GID 无法在 157 运行） | ✅ |
| 平台台账 `aw-6-157manual09dec`（succeeded）+ 节点/事件/日志 | ✅ |

## 五、环境事故记录（2026-12-09 18:30 起，仍未恢复）

- **现象**：FDB 协调器间歇 unreachable → mgmtd lease 失效（mgmtd-3fs-1 重启 7 次）→ admin_cli `RoutingInfoNotReady`；meta-3fs-102 CrashLoopBackOff（156+ 次）；销毁/校验用例超时或 SKIP。**12-09 深夜恶化**：4 个 fdb Pod（controller-71687 / log-20767 / log-66567 / storage-83833）进入接近连续的 OOM CrashLoop（重启计数 183~196，周期约 3 分钟），FDB 长时间无 quorum，涉及实时 3FS 的用例全部无法执行。
- **根因**：master-02 上 fdb Pod（limit 2Gi）与 meta Pod **cgroup OOM**（exit 137）；主机内存 master-01 91% / master-03 86% / 158 81%；集群存在 `llm-d/vllm-backend`（5GB）等大内存负载。属**环境既有顽疾**（22 天前该批 fdb Pod 已有 65+ 重启计数），12-09 全天急剧恶化（单日 +120 次重启）。
- **本次加固**：后端 drop 命令超时 60s→120s + 失败重试一次（clearrange 幂等）；`execPodTimeout` 补 `-i` 与显式 stdin EOF；回归脚本增加稳定窗口等待（180s）与前置清理。
- **处置建议（需环境侧尽快介入，按优先级）**：
  1. 将 `llm-d/vllm-backend` 等大内存负载迁出 master / 降载，先给控制面腾出内存；
  2. 提升 fdb Pod 内存 limit（master-02 有富余可先到 4Gi；master-01/03 需先降载再提），或为 fdbserver 设置 `--memory` 上限参数；
  3. meta-3fs-102 单独排查其内存增长（156 次重启属慢性泄漏特征）；
  4. 恢复后重跑 `python3 fs3_lifecycle_test.py <api> <out> --drill` 补齐 TC-L08a/TC-L10。
- **对结论的影响**：功能正确性证据以 16:47 稳定窗口的完整演练为准（第三节）；读接口/负向用例在事故期间持续全部通过（多轮复跑验证）。
