# 3FS 运维文档（OPERATIONS.md）

> 面向已纳管 3FS 集群的日常运维。管理面首选平台 UI（3FS 存储管理），本文给出等价命令行操作。
> 平台侧详细手册见 `docs/FS3-STORAGE.md`；故障案例见 `docs/FAQ.md`。

## 1. 日常巡检

| 项 | 平台 | 命令行 |
|---|---|---|
| 集群健康总览 | 总览页 | `kubectl -n 3fs get pods` + admin_cli `list-nodes/list-targets` |
| 一键全量巡检 | 巡检中心 → 运行巡检 | `POST /api/v1/fs3/clusters/<id>/inspections` |
| FDB 状态 | —（平台快照间接） | `kubectl -n 3fs exec -i <fdb-pod> -- fdbcli --exec status` |
| 磁盘水位 | 磁盘管理 | 各存储 Pod 内 `df -h /mnt/data*` |

admin_cli 通用前缀：
```bash
AC="kubectl -n 3fs exec -i admin-cli-3fs -- admin_cli --cfg=/etc/3fs/admin_cli.toml --config.cluster_id=containerized"
echo "list-nodes" | $AC
```

## 2. 状态判读

- 节点状态：`PRIMARY_MGMTD`（主）、`HEARTBEAT_CONNECTED`（正常）、`HEARTBEAT_FAILED/CONNECTING`（切换中，持续 >5min 需介入）。
- target 状态：`SERVING + UPTODATE` 正常；`OFFLINE/STARTING` 持续异常参考 FAQ Q6。
- FDB：`Replication health - Healthy`、`Fault Tolerance ≥ 1`；`Could not communicate with a quorum` = 控制面故障（FAQ Q8）。

## 3. 扩缩容

- **加 K8s worker 节点**：平台「机器管理 → 加入集群」（kubeasz `ezctl add-node`）。注意：
  - `ENABLE_SETTING_HOSTNAME=false`（DRBD/NFS 节点严禁改主机名，FAQ Q4）；
  - 叠加 Harbor/Docker 的节点必须 containerd 隔离部署（FAQ Q5）；
  - erdma GID 查询不通过的节点不能跑 3FS 负载，加 taint `opic.local/role=infra:NoSchedule`（FAQ Q2）。
- **加 3FS 存储节点**：节点注册（平台/API `register-node`）→ 扩容 `storage-3fs` StatefulSet → 准备 `/mnt/data0[/1]` → 磁盘格式化创建 target（平台「磁盘管理」自动完成 `update-chain` + `create-targets`）。
- **加磁盘**：平台「磁盘管理 → 格式化并创建 target」，自动按标准公式 `((prefix*1e6+nodeId)*1000+(diskIndex+1))*100+(targetIndex+1)` 分配 target ID 并补齐 chain table（幂等）。

## 4. 存储池与 chain table

- 存储池 = 平台元数据绑定一张 chain table（平台不创建 chain table）。
- 创建 chain table（一次性，需谨慎）：`upload-chain-table <id> <csv> --desc <描述>`，CSV 单列 `ChainId`。
- **销毁存储池**（平台 UI/API，高危二次确认）：平台调用 `FS3_DROP_CHAIN_TABLE_CMD` 经 fdbcli `clearrange` 精确删除 FDB key（id 1–254），删平台元数据，随后 **逐个重启 mgmtd Pod** 使内存副本消失。全程 168 target 无感。
- 配置位置：后端容器环境变量 `FS3_DROP_CHAIN_TABLE_CMD` / `FS3_DROP_CHAIN_TABLE_POD`（compose 注入，模板见 FS3-STORAGE.md §7.1）。

## 5. 升级

1. 备份（§6）；2) 平台后端按 `local → local-b4<变更> → 新 local` 镜像 tag 灰度，保留回滚 tag；
3) `helm upgrade 3fs charts/3fs/chart -n 3fs -f <values>` 升级 3FS 组件（滚动重建，target 逐台迁移）；
4) 验证 `list-targets` 全 `SERVING/UPTODATE`。

## 6. 备份建议

- FDB 是 3FS 元数据的唯一持久层：`fdbbackup` 定期备份（FDB 7.1 支持），备份文件异地保存；
- 存储数据面（chunk）副本数 ≥2，磁盘级冗余依赖节点/盘冗余；关键业务建议应用层再备；
- 平台侧元数据（PostgreSQL `biz_fs3_*`、`biz_k8s_*`）纳入 PG 常规备份。

## 7. 监控告警（最小集）

| 告警 | 来源 | 阈值 |
|---|---|---|
| FDB Pod 重启计数 | K8s | 单 Pod 1h 内 >3（OOM CrashLoop 前兆，FAQ Q8） |
| 节点可用内存 | node_exporter | available < 2Gi 持续 10min |
| target 非 SERVING | 平台巡检/API | >0 持续 5min |
| mgmtd 无主 | admin_cli list-nodes | PRIMARY_MGMTD 缺失 >1min |
| Harbor/registry | — | Harbor 502 会阻塞镜像分发（FAQ Q9） |

## 8. 卸载与重建

见 INSTALL.md §6。重建前先 `helm -n 3fs uninstall` 并确认 PV/PVC 清理，避免旧数据干扰新集群 chain table 规划。
