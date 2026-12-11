---
title: 运维手册
linkTitle: 运维手册
weight: 5
description: >-
  健康检查、日常操作、备份与故障速查。
---

## 健康检查

| 检查 | 命令 / 端点 | 期望 |
|---|---|---|
| `存活` | `GET /health/live` | 进程可响应 |
| `就绪` | `GET /health/ready` | PG/Redis/NATS/Temporal 等依赖满足 |
| `启动` | `GET /health/startup` | 初始化完成 |
| `指标` | `GET /metrics` | Prometheus 文本格式 |

## 日常运维

### 日常巡检

1. `/health/ready` 与 `/metrics` 正常；
2. 登录日志、操作审计无异常峰值；
3. 定时任务与流程实例无长时间卡滞；
4. 数据库连接池、慢查询与磁盘水位；
5. K8s 集群健康检测与 3FS 巡检结果。
### 日志

- 应用日志：stdout 或 `.env` 指定目录，按大小轮转。
- 三类页面：操作日志、登录日志、审计日志；登录日志含 IP/地域/UA。
- 采集：Pigsty 栈统一采集；告警规则见 `docs/OPERATIONS.md`。
### 备份

- PostgreSQL：pgBackRest 全量 + 增量；每日校验。
- 配置与凭据：`.env`、`configs/` 加密备份。
- 附件/知识库：按对象存储或本地目录策略备份。
- 每季度做一次恢复演练，记录 RTO/RPO。
### 令牌失效

需要让某用户全部令牌立即失效时，递增 `sys_user.session_epoch`；无需等待 JWT 过期。

## 故障速查

| 现象 | 可能原因 | 处置 |
|---|---|---|
| 登录 401/403 | 令牌过期、session_epoch 变更或权限码缺失 | 重新登录；核对角色权限与 epoch |
| `/health/ready` 红 | PG/Redis/NATS/Temporal 依赖异常 | 看 readiness 明细，逐项排查依赖 |
| 页面 502 | 后端未起或 Traefik 路由错误 | 检查容器与 Traefik 配置 |
| K8s 资源 403 | kubeconfig 权限或 RBAC 权限码 | 核对 kubeconfig 与 `system:k8s:*` |
| 终端连不上 | WebSocket 被代理拦截或 kubeconfig 过期 | 检查 upgrade 头与证书 |
| 3FS 页面空 | admin_cli 不可达或快照未同步 | 检查 `admin-cli-3fs` Pod 与缓存任务 |
| DNS 劫持导致域名异常 | 内网 DNS 解析被改写 | 按 OPERATIONS 9.1~9.5 三步定位并恢复 |
| 数据库错误回显 | 不应发生；接口已脱敏 | 若出现，按安全事件处理并修复 |

## 备份与恢复

- 数据面：PostgreSQL（pgBackRest）、对象存储附件、3FS 快照。
- 配置面：`.env`、`configs/`、证书、Temporal 命名空间配置。
- 恢复顺序：PG → Redis/NATS/Temporal → 应用；与依赖顺序一致。
- 备份文件异地保存，定期校验可恢复性。
