---
title: 参考手册
linkTitle: 参考手册
weight: 6
description: >-
  API、配置、命令与错误码速查。
---

## API 概览

所有业务接口使用统一信封：

```json
{"returnInfo": {"returnCode": "SUC0000", "errorMsg": ""}, "data": {}}
```

鉴权为 `Authorization: Bearer <JWT>` + RBAC 权限码；K8s 写接口要求 `system:k8s:manage`。

| 分组 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| 认证 | `/api/auth/*` | 公开/登录 | 登录、回调、刷新、登出 |
| 系统管理 | `/api/system/*` | JWT + 权限码 | 用户、角色、权限、菜单、部门、租户 |
| 日志审计 | `/api/audit/*` | JWT + 权限码 | 操作/登录/审计日志与在线用户 |
| 流程 | `/api/flow/*` | JWT + 权限码 | 定义、实例、任务、审批 Signal |
| 监控 | `/api/monitor/*` | JWT + 权限码 | 服务器/数据库/Redis 指标与告警 |
| K8s | `/api/v1/k8s/*` | JWT + RBAC | 集群、资源、YAML、日志、Helm、部署任务 |
| K8s 终端 | `/api/v1/k8s/ws/*` | WS + token | Pod exec、机器 SSH |
| 3FS | `/api/v1/fs3/*` | JWT + RBAC | 集群、快照、池、节点/磁盘、巡检 |
| MCP | `/mcp` | Bearer JWT | Streamable HTTP；20 个工具 |
| 健康 | `/health/live|ready|startup` | 公开 | 探针 |
| 指标 | `/metrics` | 内网 | Prometheus 文本 |

## 配置项

| 键 | 默认值 | 说明 |
|---|---|---|
| `SERVER_PORT` | `9680` | 后端监听端口 |
| `PG_HOST / PG_PORT` | `127.0.0.1 / 5433` | PostgreSQL |
| `DB_NAME / DB_SCHEMA` | `opicdb / otechbase` | 数据库与 schema |
| `AUTH_MODE` | `local` | local / oidc |
| `JWT_SECRET` | `（生成）` | JWT 签名密钥，必须覆盖默认值 |
| `JWT_EXPIRES_HOURS` | `12` | 令牌有效期 |
| `REDIS_ENABLED` | `false` | 令牌吊销黑名单开关 |
| `EVENTBUS_DRIVER` | `local` | local / nats |
| `WORKFLOW_DRIVER` | `local` | local / temporal |
| `METRICS_ENABLED` | `true` | Prometheus 指标 |
| `MAX_BODY_MB` | `8` | 请求体上限（K8s 资源响应 128 MiB） |

## 常用命令

| 命令 | 说明 |
|---|---|
| `make setup` | 下载依赖并复制 `.env` |
| `make dev` | 本地启动后端 |
| `make dev-frontend` | 本地启动前端 |
| `make build` | 编译后端 |
| `make test` | 单元测试 |
| `make lint` | go vet |
| `make migrate-up/status/down` | 迁移管理 |
| `make compose-up/down/logs` | 本地 compose |
| `make docker-build` | 构建后端镜像 |
| `make harbor-build/push` | Harbor 镜像 |

## 错误码

| 码 | 含义 | 处置 |
|---|---|---|
| `SUC0000` | 成功 | — |
| `SYS1009` | 规则违反（ErrRule） | 按 `errorMsg` 中文原因修正输入 |
| `SYS9103` | 权限拒绝 | 核对角色与权限码 |
| `HTTP 401` | 未认证/令牌失效 | 重新登录；检查 session_epoch |
| `HTTP 429` | 登录限速 | 退避后重试 |
| `HTTP 500` | 未预期错误 | 查看日志；接口不应回显数据库原始错误 |

## 目录结构

```text
cmd/techbase/       后端组合根
cmd/mcpserver/      MCP Server
internal/api/       HTTP 控制器与路由
internal/service/   业务层（REST/MCP 共用）
internal/service/k8s/  K8s 与终端
pkg/temporalflow/   流程 DSL 与 Temporal
migrations/         goose 迁移
models/             本体模型 YAML
frontend/           React 双界面
deploy/             部署编排
docs/               深度文档
site/               OINK 文档站
```
