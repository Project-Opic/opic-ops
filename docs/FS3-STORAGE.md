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
4. **权限**：写入接口要求权限码 `system:fs3:manage`；管理员角色持有 `*` 通配权限。只读接口仅要求登录。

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

所有维护操作写入 `biz_fs3_operation_audit`，并在成功路径触发一次全量同步。

## 8. 部署与验证

```bash
# 1) 迁移（启动时自动执行，确认版本为 19）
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
