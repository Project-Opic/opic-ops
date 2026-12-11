---
title: 架构
linkTitle: 架构
weight: 3
description: 三个运行单元、请求链路、数据面与代码结构。
---

## 三个运行单元

| 单元 | 职责 |
|---|---|
| `techbase` | Gin 后端：`/api` REST、`/health`、`/metrics`；启动执行 goose 迁移与幂等种子；内置 Temporal worker 与监控采样 |
| `frontend` | nginx 托管的 React SPA：管理控制台 + 用户工作台 |
| `mcpserver` | 独立 MCP Server，Streamable HTTP；直接调用 `internal/service`，不经过 HTTP 层 |

## 请求链路

```text
浏览器 ── Traefik(https) ──┬─ /api /health /metrics ── techbase (Gin :9680)
                           └─ 其余路径 ────────────── frontend (nginx)

AI Agent ── POST /mcp (Bearer JWT) ── mcpserver ── internal/service ── PG / Temporal / NATS

工作台 K8s 页 ── /api/v1 ── internal/api/k8s ── internal/service/k8s ── kubeconfig mTLS
                                                   ├─ 通用 REST 资源客户端
                                                   ├─ RFC6455 exec (v4.channel.k8s.io)
                                                   └─ x/crypto/ssh PTY

工作台 3FS 页 ── /api/v1/fs3 ── internal/api/fs3 ── internal/service/fs3
                                                   └─ kubectl exec admin-cli-3fs -- admin_cli
                                                      结果缓存到 biz_fs3_* 快照
```

## 数据面

- PostgreSQL 16（本地 compose）/ 18.6（生产 Pigsty）；schema `otechbase`。
- 20 个 goose 迁移；含 18 张 `biz_k8s_*` 与 11 张 `biz_fs3_*`（以迁移文件为准）。
- Redis：令牌吊销黑名单，可选；未启用时静默降级。
- NATS JetStream：领域事件；Temporal：流程运行时（可选依赖）。

## 代码结构

| 组件 | 路径 | 说明 |
|---|---|---|
| 后端入口 | `cmd/techbase/` | 配置 → 日志 → Redis → PG(goose) → 种子 → Gin → Temporal worker → 优雅退出 |
| MCP | `cmd/mcpserver/`、`internal/mcpserver/` | 独立进程；认证、权限门禁、工具实现 |
| HTTP 层 | `internal/api/` | `routes.go`、响应助手、auth/business/flow/system/adminconsole 控制器 |
| K8s HTTP/WS | `internal/api/k8s/` | 69 条 REST + 2 条 WebSocket（Pod exec、机器 SSH） |
| 业务层 | `internal/service/` | REST 与 MCP 共用的业务逻辑与事务边界 |
| K8s 服务 | `internal/service/k8s/` | kubeconfig 解密/mTLS、通用资源客户端、最小 RFC6455、SSH PTY |
| 流程 | `pkg/temporalflow/` | DSL 解析、解释执行、Temporal 驱动、人工任务 Signal |
| 前端 | `frontend/` | React 19 + Ant Design 6 + Redux Toolkit + React Router 7 + Vite |
| 迁移 | `migrations/` | goose 序号迁移，启动自动 Up |
| 本体模型 | `models/` | 七模型 YAML（M1/M2/M5/M6/MU） |

## 关键设计

- **统一信封**：`{"returnInfo":{"returnCode","errorMsg"},"data":...}`，成功码 `SUC0000`。
- **鉴权**：JWT Bearer + RBAC 权限码；`sys_user.session_epoch` 变更可让某用户全部令牌立即失效。
- **审计**：K8s 写接口要求 `system:k8s:manage` 并写操作审计；MCP 调用带 `MCP:` 前缀。
- **终端**：Pod exec 不经过节点 SSH 跳板，直接与 API Server 协商 `v4.channel.k8s.io`；
  机器 SSH 使用 `x/crypto/ssh` PTY；浏览器统一 xterm.js。
