# 3FS 存储全生命周期管理 · 交付评审与培训文档

> 版本：2026-12-09 ｜ 环境：ALI3FS（10.26.8.159/160/161 master，158/157 worker，Harbor/DRBD 复用 157/158）
> 读者：技术专家评审、新入职运维/开发工程师
> 配套：`docs/FS3-STORAGE.md`（运维手册）、`docs/test-reports/fs3-lifecycle-2026-12-09/report.md`（测试报告）

---

## 1. 背景与需求

### 1.1 业务背景

ALI3FS 是阿里云上的一套生产级 3FS（DeepSeek 开源存储）集群，承载推理 KVCache 等业务的存储底座：

- 3FS 组件以 K8s Pod 运行（namespace `3fs`）：mgmtd×2、meta×3、storage×4（168 个 target）、fuse×4、admin-cli×1；元数据存储在 FoundationDB（fdb-operator 管理）。
- 平台（OPIC 技术底座）需要把 3FS 的**节点、磁盘、存储池**纳入统一生命周期管理，而不是让运维直接敲 admin_cli。

### 1.2 需求范围（本次交付）

| # | 需求 | 验收标准 |
|---|---|---|
| R1 | K8s worker 扩容（平台发起） | 通过 kubeasz `ezctl add-node` 完整加入，节点 Ready，不破坏节点上已有业务（157/158 叠加 Harbor/DRBD/NFS/keepalived） |
| R2 | 3FS 节点注册/注销 | `register-node`/`unregister-node` 与 K8s 节点生命周期联动（加入 STORAGE 节点可跑通 target 创建） |
| R3 | 磁盘与 target 生命周期 | 格式化/挂载 → 自动补齐 chain table → `create-targets`；对**不在已有 chain 中**的新节点/新磁盘也必须可用 |
| R4 | 存储池登记/销毁 | 登记绑定 chain table；销毁需二次确认 + 审计，且**清理 chain table 本身**（上游 admin_cli 无删除命令，需环境专用方案） |
| R5 | 高危操作防护 | 二次确认、共享 chain table 引用检查、操作审计（`biz_fs3_operation_audit`） |
| R6 | 真实环境验证 | 全部用例在 ALI3FS 实测通过（非模拟） |

### 1.3 非功能约束

- 157/158 系统 hostname 必须保持 `ali157`/`ali158`（DRBD 资源按主机名定义，kubeasz `ENABLE_SETTING_HOSTNAME=false`）。
- 158/157 的 Docker（Harbor）不能被 kubeasz 的 containerd 安装接管。
- 158 的 DRBD `nvme2n1` 为 NFS 后端，严禁格式化；157 同理。
- 平台后端可灰度发布、可回滚（镜像 tag 管理）。

## 2. 总体方案

### 2.1 架构

```
浏览器 ──► /api/v1/fs3 ──► internal/api/fs3 (参数/权限/审计)
                              │
                              ▼
                    internal/service/fs3
                      ├─ 快照采集: kubectl exec admin-cli-3fs -- admin_cli list-* → biz_fs3_* 表
                      ├─ 生命周期: 拼接 admin_cli 子命令经 stdin 执行
                      ├─ 扩容任务: SSH 到 deployer 机执行 kubeasz ezctl/ansible-playbook
                      └─ 销毁清理: FS3_DROP_CHAIN_TABLE_CMD
                                   ├─ 默认: admin_cli stdin
                                   └─ 配置 FS3_DROP_CHAIN_TABLE_POD: 该 Pod 内 sh -c
                                      （ALI3FS: fdbcli clearrange 精确删 FDB key）
```

### 2.2 关键设计决策

| 决策 | 理由 |
|---|---|
| 平台不直接改 3FS 内部状态，一切经 admin_cli | 3FS 是外部系统，admin_cli 是唯一受支持管理面；快照+审计可追溯 |
| target/chain ID 用标准公式生成 | 与 `deploy/data_placement/src/setup/gen_chain_table.py` 保持一致：`((prefix*1e6+nodeId)*1000+(diskIndex+1))*100+(targetIndex+1)` |
| 磁盘创建先 `update-chain --mode add` 再 `create-targets --allow-existing-target` | `create-targets` 只遍历 routing info 中已存在的 target；平台自动补齐 chain 规划，重复执行幂等 |
| 销毁 chain table 走环境专用命令（pod 执行器） | 上游无删除 RPC；FDB key 编码 `CHIT`+LE32(id)+LE32(ver)，用 `clearrange [CHIT+chr(id), CHIT+chr(id+1))` 精确清除（argv 不能带 NUL，限 id 1–254） |
| mgmtd 内存与 FDB 分离 | mgmtd 从 FDB 加载 routing info；FDB 删 key 后需 bounce mgmtd Pod 彻底清理内存副本 |
| add-node 对 157/158 用隔离 containerd | kubeasz containerd 角色默认覆盖 Docker 在用的 `/etc/containerd` + `containerd.service` |

## 3. 开发内容

### 3.1 代码改动清单

| 文件 | 改动 |
|---|---|
| `internal/service/k8s/deployment.go` | `addNodeCommand`：节点名以 `k8s_nodename=<name>` host var 形式追加（ezctl 第 4 参数原样写入 inventory，裸名字会被 Ansible 当非法 host var）；支持 `KUBEASZ_ADD_NODE_CMD/_ADD_MASTER_CMD` 模板覆盖；执行机优先选 deployer 角色机器；超时放宽到 30 分钟 |
| `internal/service/fs3/lifecycle.go` | `AddDiskLifecycle`/`CreateTargetByDisk`：自动 chain 规划（update-chain + create-targets --allow-existing-target）；`DestroyPoolLifecycle`：二次确认 → 共享引用检查 → drop 命令（admin_cli 或 pod 执行器，含 `{pool_name}` 白名单防注入）→ 删元数据 → 同步；`dropChainTableExecutor`/`shellSafeTokenPattern` |
| `internal/service/fs3/client.go` | `execPodTimeout`：kubectl exec 补 `-i`；`runTimeout` 始终显式提供 stdin（空即 EOF），避免远端命令（fdbcli/sh）执行完阻塞在 stdin 导致 kubectl exec 挂起 |
| `internal/service/fs3/lifecycle.go`（加固） | drop 命令超时 60s→120s，失败重试一次（clearrange 幂等），应对 FDB 协调器瞬时抖动 |
| `migrations/000019_fs3.sql`（前置） | biz_fs3_* 快照/审计表，版本 20 |

### 3.2 测试代码

- 单元测试：`lifecycle_test.go`（target/chain ID 编码、drop 命令模板展开、执行器选择、shell 白名单）、`k8s/deployment_test.go`（add-node 命令）。
- API 回归：`tests/e2e/fs3_lifecycle_test.py`（12 用例，含 --drill 全链路演练、稳定窗口等待、前置清理）。

## 4. 部署过程

### 4.1 部署步骤（ALI3FS 实际执行）

```bash
# 1. 代码同步到部署机（157）
scp internal/service/fs3/{lifecycle,client}.go root@10.26.8.157:/data/opic/techbase-src/internal/service/fs3/

# 2. 构建（157 上 /usr/local/go/bin/go）
cd /data/opic/techbase-src && CGO_ENABLED=0 go build -o /tmp/ctx/techbase ./cmd/techbase

# 3. 镜像（分层叠加，保留回滚 tag）
docker tag opic/techbase:local opic/techbase:local-b4stdin
cat >/tmp/ctx/Dockerfile <<EOF
FROM opic/techbase:local-b4stdin
USER root
COPY techbase /app/techbase
RUN chmod 755 /app/techbase
USER app
EOF
docker build -t opic/techbase:local /tmp/ctx

# 4. 注入环境变量（/data/opic/techbase-app/docker-compose.yml，注意 $$ 转义）
#    FS3_DROP_CHAIN_TABLE_POD=fdb-meta-3fs-log-26749
#    FS3_DROP_CHAIN_TABLE_CMD='i={chain_table_id}; ... fdbcli --exec "writemode on; clearrange ..." && echo DROP_CHAIN_TABLE_OK || echo DROP_CHAIN_TABLE_FAILED'
#    （compose 会对 $ 做插值，命令里的 $i/$A/$B 必须写成 $$i/$$A/$$B）

# 5. 发布
cd /data/opic/techbase-app && docker compose up -d
curl -w "%{http_code}" http://10.26.8.157:9680/health/live   # 200
psql ... "select max(version_id) from otechbase.goose_db_version"  # 20
```

### 4.2 回滚

- 镜像：`docker tag opic/techbase:local-b4stdin opic/techbase:local && docker compose up -d`（更早基线 `local-predeploy`）。
- 配置：`cp docker-compose.yml.bak-b4drop docker-compose.yml && docker compose up -d`。

## 5. 测试过程

完整用例与结果见 **docs/test-reports/fs3-lifecycle-2026-12-09/report.md**，要点：

- 单元测试 7 组全过；API 回归 12 例（稳定窗口内 11/12 通过 + 1 SKIP）。
- 全链路演练（16:47 稳定窗口）：chain table 99 创建 → 登记 → 错误确认名拒绝（审计）→ 销毁（fdbcli clearrange 提交，executor=pod:*）→ 平台元数据/FDB/mgmmtd 三层验证干净 → 168 target 无损。
- 环境抖动期（18:30 后 FDB OOM 顽疾加剧）：用例被间歇阻塞；本次已加超时重试与稳定窗口等待，恢复后重跑脚本即可。

浏览器全功能回归（26 用例，每步截图）见 **docs/test-reports/fs3-browser-2026-12-09/report.md**：
Playwright 驱动 Chromium（headless_shell）执行 13 个 UI 用例 + 13 个 API 用例（API 请求/响应渲染为证据页后截图），26/26 通过、33 步全部留存截图；运行入口 `tests/e2e/fs3_full_browser_test.py`。

## 6. 故障案例库（本次真实踩坑，培训重点）

| # | 现象 | 根因 | 处置 |
|---|---|---|---|
| 1 | `ezctl add-node` 后 `drbdadm status nfsdata` 报 not defined、Harbor 502 | kubeasz 把 hostname 改成 `k8s-<ip>`，DRBD 按 `on ali158` 匹配失败 | `ENABLE_SETTING_HOSTNAME=false`；已改名时先恢复 hostname 再重跑 |
| 2 | kubeasz containerd 角色后 Docker/Harbor 风险 | 角色覆盖 `/etc/containerd`+`containerd.service`，与 Docker 共用 `/var/lib/containerd` | 绕过 ezctl 直接 `ansible-playbook 22.addnode.yml` 并追加 `CONTAINERD_ROOT_DIR=/var/lib/k8s-containerd` 等 4 个隔离覆盖（详见 FS3-STORAGE.md 7.1） |
| 3 | `kube-lb` 反复失败 `unknown directive "stream"` | 157 系统 nginx 缺 stream 动态模块 | `dnf install -y nginx-mod-stream-1:1.24.0-3.0.1.2.al8.1`（与已装 nginx 同版本） |
| 4 | Harbor core/jobservice 反复重启 502 | 157 的 `redis-ali157/sentinel-ali157` 容器缺失，sentinel 仍指向 157 为 master | `docker compose up -d`（/opt/opic/ha-stack/redis）恢复；158/159 补 `replicaof 10.26.8.157 6379` |
| 5 | 157 上 `fuse-3fs` SIGABRT | erdma 在容器内 `query GID failed`（/32  Pod IP 无法判定 zone），IBManager 无可用设备 | 157 不具备跑 3FS RDMA 负载条件：加 taint `opic.local/role=infra:NoSchedule` |
| 6 | compose 里 `$i`/`$A` 变成空串 | Docker Compose 对 `environment:` 值做 `$` 插值 | 命令模板中所有字面 `$` 写成 `$$` |
| 7 | 平台 drop 命令 kubectl exec 挂起超时 | exec 不带 `-i` 且 stdin 继承不确定；远端 fdbcli/sh 等 stdin EOF 才退出 | `execPodTimeout` 补 `-i`；`runTimeout` 始终显式 stdin（空=EOF） |
| 8 | 销毁/校验间歇超时、`RoutingInfoNotReady` | master-02 fdb/meta Pod cgroup OOM（2Gi limit）→ 协调器抖动 → mgmtd lease 切换 | 后端重试+120s；环境侧建议升 limit/降载（测试报告第五节） |
| 9 | mgmtd bounce 后 standby `HEARTBEAT_FAILED` | standby 仍连旧主 Pod IP | 再删一次 standby Pod 即恢复（lease 重新发现） |
| 10 | 后端重建后安装向导「chart/manifests 不可用」 | `/app/charts/3fs` 是历史手工 `docker cp` 进容器的，重建即丢失 | compose 挂载 `/data/opic/techbase-release/charts:/app/charts:ro`（备份 `.bak-b4charts`）；容器内手工改动一律视为易失 |
| 11 | 长会话浏览器自动化随机卡死 | 同一 Page 连续十余个整页截图后渲染进程偶发失联 | 每 ~7 个用例重建 Page（`ctx.new_page()`）；脚本内所有等待用显式超时 |

## 7. 运维速查

```bash
# 池销毁（平台 API）
POST /api/v1/fs3/pools/<id>/destroy  {"confirm_name":"<池名>"}   # 需 system:fs3:manage 权限

# chain table 手工核查
kubectl -n 3fs exec -i admin-cli-3fs -- sh -c 'printf "list-chain-tables\n" | admin_cli --cfg=/etc/3fs/admin_cli.toml --config.cluster_id=containerized'
# FDB key 核查（fdb Pod 内；key=CHIT+LE32(id)+LE32(ver)）
fdbcli --exec "getrangekeys \"CHITc\" \"CHITd\" 5"     # 例：id=99('c')..100('d')

# 157/158 加节点（叠加 Harbor 的机器必须按 FS3-STORAGE.md §7.1 隔离 containerd 跑 playbook）

# 回归测试
python3 tests/e2e/fs3_lifecycle_test.py http://10.26.8.157:9680 /tmp/report --drill
```

**验收清单**：节点 Ready 且 hostname 未变 → Docker/Harbor/DRBD/keepalived 健康 → taint 已加 → 平台台账 succeeded → 池元数据/FDB/mgmtd 三层一致 → 审计记录完整 → target 全 SERVING。

## 8. 风险与遗留事项

1. `FS3_DROP_CHAIN_TABLE_POD` 硬编码 fdb Pod 名，Pod 重建后需更新（后续可改为按 label 解析）。
2. drop 命令当前支持 chain table id 1–254（单字节前缀精确区间）；更大 id 需扩展为四字节前缀方案。
3. 平台 `add_worker` 任务仍走裸 `ezctl`；对叠加 Docker 的节点需手工 playbook 流程（已在文档固化，后续可产品化为按机器标签自动附加隔离参数）。
4. FDB/meta Pod OOM 为环境顽疾，建议：提高 limit、大内存负载（vLLM 等）与控制面节点隔离、监控 coordinator 健康。
5. mgmtd Pod 目前可调度到 worker（158）；如需固定，给 `mgmtd-3fs` StatefulSet 加 nodeAffinity。
6. 本地工作区非 git 仓库，代码与 157 `/data/opic/techbase-src` 保持一致；建议尽快纳入版本管理。

## 9. 附录

- 关键配置：`/data/opic/techbase-app/docker-compose.yml`（含 drop 命令模板，备份 `.bak-b4drop`）
- 关键日志：`/tmp/addnode_157_fix.log`（157 扩容）、`/tmp/ezctl_add_157.log`（首次尝试）、审计表 `otechbase.biz_fs3_operation_audit`（#64/#65 等）
- 台账：`biz_k8s_deployment` id=3（aw-6-157manual09dec，succeeded）、`biz_fs3_pool`（2 池，replica_count=3）
- 回滚tag：`opic/techbase:local-b4stdin`（当前）、`local-b4drop`、`local-predeploy`
