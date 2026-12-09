# OPIC 技术底座 · 3FS 存储管理

> 对应菜单：工作台顶层 **3FS 存储管理**（与「K8s 管理」同级）。
> 代码入口：`internal/api/fs3/`、`internal/service/fs3/`、`frontend/src/pages/fs3/`、迁移 `migrations/000019_fs3.sql`。

## 1. 能力概览

| 页面 | 路由 | 说明 |
|---|---|---|
| 总览 | `/fs3/dashboard` | 节点 / 目标 / 链 / 客户端 / 容量水位、磁盘状态、链式表、最近巡检 |
| 集群接入 | `/fs3/clusters` | 3FS 集群档案的增删改查、连通性检测、实时同步 |
| 存储池 | `/fs3/pools` | 纳管存储池（绑定 3FS 链式表）、链式表只读快照 |
| 节点管理 | `/fs3/nodes` | MGMTD / META / STORAGE 节点快照、标签维护、注册 / 注销 |
| 磁盘管理 | `/fs3/disks` | 每节点磁盘容量与使用率、目标（target）维护抽屉 |
| 巡检中心 | `/fs3/inspections` | 一键全量巡检、评分、逐项明细与历史记录 |

## 2. 架构与数据流

3FS 数据面不在业务后端进程内，而是通过 Kubernetes API 在 `admin-cli` Pod 中执行 `admin_cli`：

```
浏览器 → /api/v1/fs3 → internal/api/fs3 → internal/service/fs3
                                             │
                                             ├─ kubectl --kubeconfig <path> -n 3fs \
                                             │    exec -i admin-cli-3fs -- \
                                             │    admin_cli --cfg=<config> --config.cluster_id=<id> <subcommand>
                                             │
                                             └─ 快照写入 biz_fs3_* 表（PostgreSQL）
```

- **读取接口**返回数据库快照，不直接压 3FS；`GET /overview?refresh=1` 或 `POST /sync` 才会触发实时采集。
- `admin-cli` 的采集项：`list-nodes`、`list-chains`、`list-chain-tables`、`list-targets`、`list-clients`、`get-config`，以及存储 Pod 内的 `df -B1 /mnt/data*`。
- 采集结果整体覆盖快照（节点 / 目标 / 链 / 链式表 / 磁盘），并追加一条指标记录与操作审计。
- 磁盘状态阈值：`<85%` healthy，`>=85%` warning，`>=95%` critical。

## 3. 纳管前置条件

生产 / UAT 环境由部署侧准备：

1. **kubectl**：镜像内置静态二进制，默认 `/app/bin/kubectl`；可用环境变量 `FS3_KUBECTL_PATH` 覆盖。
2. **kubeconfig**：只读挂载到 `/run/3fs/kubeconfig`，容器用户（uid 10001）需可读。`docker-compose.yml` 示例：

   ```yaml
   services:
     techbase:
       environment:
         FS3_KUBECTL_PATH: /app/bin/kubectl
       volumes:
         - ./kubeconfig-3fs:/run/3fs/kubeconfig:ro
   ```

3. **3FS 管理容器**：命名空间默认 `3fs`，Pod 默认 `admin-cli-3fs`，配置文件默认 `/etc/3fs/admin_cli.toml`，集群 ID 默认 `containerized`。均可在「集群接入 → 编辑」中修改。
4. **安装向导资源（charts/manifests）**：后端容器需能访问 `/app/charts/3fs`（chart + manifests）。镜像内不含该目录，须以只读卷挂载宿主机发布目录（`docker-compose.yml`）：

   ```yaml
       volumes:
         - /data/opic/techbase-release/charts:/app/charts:ro
   ```

   缺失时「安装计划」返回 `chart_available=false` / `manifests_available=false` 且 `manual=true`；把文件手工 `docker cp` 进容器是不可靠的（容器重建即丢失，2026-12-09 曾因此回退）。
5. **权限**：写入接口要求权限码 `system:fs3:manage`；管理员角色持有 `*` 通配权限。只读接口仅要求登录。

> kubeconfig 也可通过「纳管集群」表单上传，使用 K8s 域同一个 Fernet `SECRET_KEY` 加密后存入 `biz_fs3_cluster.kubeconfig_encrypted`；磁盘路径优先于密文。

## 4. 数据模型

迁移 `000019_fs3.sql` 新增 11 张 `biz_fs3_*` 表：

| 表 | 用途 |
|---|---|
| `biz_fs3_cluster` | 集群档案、连接参数、最近检测 / 同步状态 |
| `biz_fs3_node` | 节点快照（类型、状态、心跳、标签、版本） |
| `biz_fs3_target` | 存储目标快照（所属链、角色、public/local 状态、磁盘） |
| `biz_fs3_chain` | 链快照（状态、引用数、目标顺序） |
| `biz_fs3_chain_table` | 链式表快照（版本、链数、副本数） |
| `biz_fs3_disk` | 磁盘容量、使用率、状态、目标计数 |
| `biz_fs3_pool` | 纳管存储池（绑定链式表 ID / 版本、副本数、chain_ids） |
| `biz_fs3_inspection` | 巡检批次（评分、通过/警告/失败统计、摘要） |
| `biz_fs3_inspection_item` | 巡检逐项结果 |
| `biz_fs3_metric` | 每次同步的指标时序 |
| `biz_fs3_operation_audit` | 3FS 维护操作审计 |

种子数据会幂等写入 `ali3fs` 集群档案（`kubeconfig_path=/run/3fs/kubeconfig`）与权限码 `system:fs3:manage`。

## 5. API

前缀 `/api/v1/fs3`，响应信封与其他业务接口一致。

### 5.1 只读

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/clusters` | 集群分页（`q` 模糊搜索） |
| GET | `/clusters/:id` | 集群详情 |
| GET | `/clusters/:id/overview` | 总览聚合；`refresh=1` 先同步 |
| GET | `/clusters/:id/nodes` | 节点快照 |
| GET | `/clusters/:id/disks` | 磁盘快照 |
| GET | `/clusters/:id/chains` | 链快照 |
| GET | `/clusters/:id/chain-tables` | 链式表快照 |
| GET | `/clusters/:id/targets` | 目标分页（`node_id`、`state=online\|offline`） |
| GET | `/clusters/:id/pools` | 纳管存储池分页 |
| GET | `/clusters/:id/metrics` | 最近指标 |
| GET | `/clusters/:id/audits` | 3FS 操作审计 |
| GET | `/clusters/:id/inspections` | 巡检历史分页（`status`） |
| GET | `/inspections/:id` | 巡检详情（含逐项 items） |

### 5.2 写入（`system:fs3:manage`）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/clusters` | 纳管集群 |
| PUT | `/clusters/:id` | 编辑集群（`kubeconfig` 留空表示不变） |
| DELETE | `/clusters/:id` | 删除集群及快照（级联） |
| POST | `/clusters/:id/test` | 连通性检测（`list-nodes`） |
| POST | `/clusters/:id/sync` | 全量同步并落快照 / 指标 |
| POST | `/clusters/:id/nodes/:nodeId/action` | 节点操作：`tags` / `register` / `unregister` |
| POST | `/clusters/:id/targets/:targetId/action` | 目标操作：`offline` / `remove` / `rebuild` / `create` |
| POST | `/clusters/:id/pools` | 新增存储池 |
| PUT | `/pools/:id` | 编辑存储池 |
| DELETE | `/pools/:id` | 删除存储池 |
| POST | `/clusters/:id/inspections` | 立即巡检（可传 `name`） |

## 6. 巡检规则

每次巡检先执行一次同步，再基于快照生成逐项结果：

| 类别 | 检查项 | 判定 |
|---|---|---|
| 连通性 | admin_cli 采集 | 同步失败为 `fail` |
| 元数据 | Mgmtd 主节点 | 无 `PRIMARY_MGMTD` 为 `fail` |
| 节点 | MGMTD / META / STORAGE 存在性 | 某类型数量为 0 为 `fail` |
| 节点心跳 | 各节点 `LastHeartbeatTime` | `>300s` fail，`>120s` warn（主 Mgmtd 无心跳口径） |
| 链状态 | 所有链 | 非 `SERVING` 计失败 |
| 目标状态 | 按（节点, 磁盘）聚合 | 存在非 `SERVING/UPTODATE` 目标为 `fail` |
| 磁盘容量 | 每块盘 | `>=95%` fail，`>=85%` warn |
| 客户端 | FUSE 客户端数 | 0 为 `warn` |
| 容量水位 | 集群整体 | `>=90%` fail，`>=80%` warn |

评分：`(pass*100 + warn*50) / total`，四舍五入。任一项失败整体 `fail`，否则有警告为 `warning`，全部通过为 `pass`。

> 3FS 心跳时间按 UTC 文本解析（`YYYY-MM-DD HH:MM:SS`），与页面展示时区一致。

## 7. 维护操作说明

- **节点标签**：`set-node-tags --node-id <id> replace <tags>`；提交空值会先读取现有标签再 `remove`。
- **节点注册 / 注销**：`register-node <id> <TYPE>` / `unregister-node <id> <TYPE>`，执行后自动同步。
- **目标下线**：`offline-target --node-id <node> --target-id <target>`（可加 `--force`）。
- **目标移除**：`remove-target --node-id <node> --target-id <target> --force`，不可撤销。
- **磁盘重建**：`create-targets --node-id <node> --disk-index <n> --allow-existing-target`；新建用不带 `--allow-existing-target` 的版本。
- **存储池**：当前设计为「登记已有链式表」，不通过 admin_cli 创建链式表（避免影响在线集群）；页面同时展示链式表只读快照，可直接「登记为存储池」。

### 7.1 全生命周期操作（高危，需二次确认）

| 操作 | 执行链路 | 二次确认 |
|---|---|---|
| 加入节点 | `register-node <id> <TYPE>`，可选创建 K8s `add_worker` 扩容任务 | 填写节点 ID |
| 销毁节点 | 驱逐该节点 target → `unregister-node` → 可选 `kubectl drain/delete node` | 再次输入节点 ID；MGMTD 节点禁止直接销毁 |
| 磁盘格式化 | storage Pod 内 `mkfs` + `mount` → 自动补齐 chain table（`update-chain --mode add`）→ `create-targets` | 再次输入设备路径；已挂载到目标路径时跳过 mkfs |
| 销毁存储池 | 按 `FS3_DROP_CHAIN_TABLE_CMD` 清理 chain table → 删除平台元数据 | 再次输入存储池名称；同 chain table 被其他池引用时拒绝 |

K8s 扩容任务复用已有集群的 kubeasz 工作区，在集群 master 上执行：

```bash
# 追加的节点名必须写成 k8s_nodename=<name> 形式的 Ansible host var；
# ezctl 会把第 4 个参数原样写入 inventory 的节点行。
./ezctl add-node <cluster> <node_ip> [k8s_nodename=<name>]
./ezctl add-master <cluster> <node_ip> [k8s_nodename=<name>]
```

- 任务类型 `add_worker` / `add_master` 由 `biz_k8s_deployment.task_type` 区分；`cluster_id` 指向目标 K8s 集群，任务自身的 `slug` 仅用于唯一性。
- 执行机优先选择集群中角色含 `deployer` 的机器（如 ALI3FS 中持有 kubeasz 的平台机），其次回退到 `master`；密码为空时会尝试默认私钥 `KUBEASZ_SSH_KEY_PATH`（默认 `/root/.ssh/id_rsa`）。
- `KUBEASZ_ROOT` 默认 `/opt/kubeasz`，ALI3FS 等环境中需配置为 `/etc/kubeasz`。
- 可用 `KUBEASZ_ADD_NODE_CMD` / `KUBEASZ_ADD_MASTER_CMD` 覆盖命令模板，占位符：`{root}` `{cluster}` `{ip}` `{node_name}` `{command}`。
- add-node/add-master 执行时间可能超过 10 分钟，代码已把超时放宽到 30 分钟。
- **ALI3FS 主机名约束**：158/157 同时是 DRBD `nfsdata` 的节点，DRBD 配置按 `on ali158` / `on ali157` 定义。kubeasz 的 `ENABLE_SETTING_HOSTNAME` 必须保持 `false`（`/etc/kubeasz/clusters/<cluster>/config.yml`），否则 add-node 会把主机名改成 `k8s-<ip>`，`drbdadm status nfsdata` 报 `'nfsdata' not defined in your config`，keepalived 进入 FAULT 并 stop NFS-Ganesha、卸载 `/srv/nfs/harbor`，Harbor registry 随即 502；同时 `mount` 会卡在不可达的 NFS fstab 项上，使 kubelet 的 `ExecStartPre=/bin/mount -o remount,rw /sys/fs/cgroup` 超时，表现为 `ezctl add-node` 在 kubelet 启动阶段失败。
- 若主机名已被改写：先 `hostnamectl set-hostname ali158`，确认 `drbdadm status nfsdata` 为 Primary，`mount /dev/drbd0 /srv/nfs/harbor`，再启动 `nfs-ganesha` 与 `keepalived`，最后重跑完整的 `ezctl add-node`。
- **157/158 叠加 Harbor/DRBD 时的 containerd 隔离（2026-12-09 157 扩容实测）**：kubeasz `containerd` 角色默认覆盖 `/etc/containerd/config.toml` 与 `containerd.service`，会接管 Docker 在用的 containerd（`/var/lib/containerd` + `/run/containerd`）。ezctl 不支持把额外参数传成 Ansible extra vars（第 4 个参数只会写进 inventory 节点行，被 config.yml 的 extra vars 覆盖）。保护 Docker 的做法是绕过 ezctl 直接跑 playbook 并追加隔离覆盖：
  ```bash
  cd /etc/kubeasz
  grep -q '^10.0.0.57' clusters/opic-uat-k8s/hosts || sed -i '/\[kube_node/a 10.0.0.57' clusters/opic-uat-k8s/hosts
  ansible-playbook -i clusters/opic-uat-k8s/hosts playbooks/22.addnode.yml \
    -e NODE_TO_ADD=10.0.0.57 -e @clusters/opic-uat-k8s/config.yml \
    -e CONTAINERD_ROOT_DIR=/var/lib/k8s-containerd \
    -e CONTAINERD_STATE_DIR=/run/k8s-containerd \
    -e CONTAINERD_CONFIG_DIR=/etc/k8s-containerd \
    -e CONTAINERD_SERVICE_NAME=containerd-k8s.service
  ```
  这样 kubelet/crictl 走 `/run/k8s-containerd/containerd.sock`，Docker 继续用原 containerd。镜像可提前用 `/etc/kubeasz/bin/containerd-bin/ctr --address /run/k8s-containerd/containerd.sock -n k8s.io images import` 预灌（pause/cilium/node-local-dns/fuse/promtail/node-exporter）。注意 inventory 节点行不要带 `CONTAINERD_*=` 内联变量（不生效且易误导）。
- **157 特有坑**：系统 nginx 缺 stream 模块时 `kube-lb` 起不来（`unknown directive "stream"`），`dnf install -y nginx-mod-stream-1:1.24.0-3.0.1.2.al8.1`（与已装 nginx 同版本）；157 的 erdma 在容器内查询 GID 失败（`can't set zone by IP` / `query GID failed`），`fuse-3fs`/`storage-3fs` 无法在 157 运行，节点加 taint `opic.local/role=infra:NoSchedule` 防止 3FS 与业务负载调度上去；157 的 Redis 容器若缺失会导致 Harbor 502（`docker compose -f /opt/opic/ha-stack/redis/docker-compose.yml up -d` 恢复，158/159 为 replicaof 157）。
- 加入 STORAGE 节点后，目前需要手动扩容 `storage-3fs` StatefulSet 并在节点上准备好 `/mnt/data0`（以及 `/mnt/data1`）。注意 `create-targets` 只会遍历**已存在于 chain table/routing info** 的 target：新节点/新磁盘必须先 `update-chain --mode add <chainId> <targetId>` 把 target 加入对应 chain，再执行 `create-targets --node-id <id> --disk-index <n> --allow-existing-target`。平台已在「磁盘格式化 / 重建 target」中自动完成这一步：按 `((prefix*1e6+nodeId)*1000+(diskIndex+1))*100+(targetIndex+1)` 生成标准 target ID，跳过已含该节点副本的 chain，并从该磁盘已用序号之后继续分配；重复执行时已加入的 chain 会被幂等跳过。
- 上游 3FS admin_cli 没有原生的 chain table 删除命令。销毁已绑定 chain table 的存储池时，必须配置 `FS3_DROP_CHAIN_TABLE_CMD`（占位符：`{chain_table_id}` `{version}` `{pool_name}`）；未配置会拒绝销毁，此时只能使用「删除」接口移除平台登记。执行器有两种：
  - 默认：命令作为 admin_cli 子命令经 stdin 执行；
  - 配置 `FS3_DROP_CHAIN_TABLE_POD` 后：命令在该 Pod 内以 `sh -c` 执行（`{pool_name}` 额外要求严格白名单 `[A-Za-z0-9_.-]`，防止命令注入）。返回输出包含 `DROP_CHAIN_TABLE_FAILED` / `unsupported_id` / `encounter error` 时视为失败并回滚中止。
- ALI3FS 环境的实际配置（docker-compose 注入到后端容器）：
  - `FS3_DROP_CHAIN_TABLE_POD=fdb-meta-3fs-log-26749`（fdbcli 所在 Pod；Pod 重建后名字变化需同步更新）。
  - `FS3_DROP_CHAIN_TABLE_CMD`：用 `clearrange` 精确清除 FDB key。key 编码为 `CHIT` + 小端 uint32(tableId) + 小端 uint32(version)；由于 argv 无法携带 NUL 字节，命令按 tableId 的单字节前缀构造区间 `[CHIT+chr(id), CHIT+chr(id+1))`，仅支持 id 1–254（超出直接失败）。模板：`i={chain_table_id}; if [ "$i" -lt 1 ] || [ "$i" -gt 254 ]; then echo DROP_CHAIN_TABLE_FAILED_UNSUPPORTED_ID; exit 1; fi; A="CHIT$(printf "\x$(printf %02x "$i")")"; B="CHIT$(printf "\x$(printf %02x $((i+1)))")"; fdbcli --exec "writemode on; clearrange \"$A\" \"$B\"" && echo DROP_CHAIN_TABLE_OK || echo DROP_CHAIN_TABLE_FAILED`。
  - mgmtd 内存中仍保留该 chain table（FDB 已删，后台任务不会全量回写），需逐个删除 `mgmtd-3fs` Pod 使其从 FDB 重载后彻底消失；首次删除后 standby 可能短暂连旧主 IP 心跳失败，再删一次即可恢复。验证：`list-chain-tables` 不再列出该表。
  - 执行细节：pod 执行器走 `kubectl exec -i` 且显式关闭 stdin（EOF）；命令超时 120s，失败自动重试一次（clearrange 幂等）。FDB 协调器瞬时不可达（如 master-02 fdb Pod OOM 抖动期间）会自动度过。
- 磁盘格式化使用 `FS3_STORAGE_POD_LABEL`（默认 `app.kubernetes.io/component=storage`）定位 storage Pod，标签不匹配时会退回按 Pod 名称匹配。

以上环境变量通过服务端进程环境（Docker Compose / systemd）配置，修改后需重启服务。

所有维护操作写入 `biz_fs3_operation_audit`，并在成功路径触发一次全量同步。

### 7.2 演练记录（2026-12-09，ALI3FS）

1. **存储池销毁演练**：`upload-chain-table 99`（复制表 3 的 24 条链，RF1）→ API 登记 `drill-pool-99`（id=3）→ 错误确认名被拒（审计 64）→ 正确确认名销毁成功（审计 65，executor=`pod:fdb-meta-3fs-log-26749`，FDB `clearrange CHITc CHITd` 提交）→ 平台元数据删除、FDB key 清除 → 逐个删除 `mgmtd-3fs` Pod 重载后 `list-chain-tables` 不再包含 99。验证期间 168 个 target 全程 `SERVING/UPTODATE`。
2. **元数据对账**：`stage-pool` / `sz-bl-kvcache-ha` 登记的 `replica_count=2` 与实际链副本数不符，已按 chain table 1 实际值修正为 3。
3. **节点扩容**：worker-157 经隔离 containerd 方案完整加入（部署记录 `aw-6-157manual09dec`），详见上文 157/158 专项说明。
4. **环境事故（进行中）**：18:30 起 master-02 上 fdb/meta Pod cgroup OOM（2Gi limit）导致 FDB 协调器与 mgmtd lease 间歇抖动（`RoutingInfoNotReady`、销毁命令超时）；后端已加 120s 超时+重试与稳定窗口等待（回归脚本 `--drill` 自动等待 180s 稳定窗口）。根治需环境侧提升 fdb/meta Pod 内存 limit 并将 vLLM 类大内存负载与控制面隔离。

## 8. 部署与验证

```bash
# 1) 迁移（启动时自动执行，确认版本为 20）
psql -h <db> -U postgres -d opic -c \
  "select version_id from otechbase.goose_db_version order by version_id desc limit 1;"

# 2) 构建后端（静态二进制，供 alpine 镜像使用）
CGO_ENABLED=0 GOOS=linux go build -trimpath -o techbase ./cmd/techbase

# 3) 构建镜像并启动
docker build --pull=false -t opic/techbase:local .
docker compose up -d --force-recreate

# 4) 连通性 / 同步
curl -sk -H "Authorization: Bearer $TOKEN" -X POST \
  https://<host>/api/v1/fs3/clusters/1/test
curl -sk -H "Authorization: Bearer $TOKEN" -X POST \
  https://<host>/api/v1/fs3/clusters/1/sync
```

期望结果：`ali3fs` 集群 `status=available`，节点 8 个（2 MGMTD / 3 META / 3 STORAGE）、目标 120、链 72、客户端 3；磁盘 6 块，每块约 500 GiB。

## 9. 权限与审计

- 写接口统一挂载 `RequirePermission("system:fs3:manage")` 与 `OperationAudit()`。
- 只读接口挂载 `LoginRequired()`，普通业务用户可查看总览与快照。
- 3FS 域内部审计表 `biz_fs3_operation_audit` 记录节点 / 目标 / 巡检操作；平台级操作日志仍由 `OperationAudit` 中间件落库。
