> 📚 **完整工程文档 / Documentation**: <https://project-opic.github.io/opic-ops/>  
> 文档驱动开发（SDD）：开工先读 [`AGENTS.md`](AGENTS.md)，需求与设计见 [`docs/specs/`](docs/specs/)。

# opic-techbase

> English: [README.md](README.md)

[![License](https://img.shields.io/badge/License-MulanPSL--2.0-2E7D32)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](go.mod)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white)](frontend/package.json)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16%2B-4169E1?logo=postgresql&logoColor=white)](migrations)
[![MCP](https://img.shields.io/badge/MCP-Streamable%20HTTP-6E56CF)](docs/MCP-GUIDE.md)

[文档](#文档) | [架构](#架构) | [使用](#使用) | [部署](#部署) | [API 参考](docs/API-REFERENCE.md) | [MCP](docs/MCP-GUIDE.md) | [路线图](#路线图) | [许可证](#许可证)

**opic-techbase 是 OPIC 开放智能算力平台的技术底座**：一个 Go + React 的单仓应用，提供系统管理、日志审计、运维监控、智能客服、AI 与智能体、Temporal 流程编排，以及 K8s 运维与机器管理八大能力，并通过 MCP Server 把这些能力以「工具」形式开放给 AI Agent 调用。

平台侧关注的是「一个组织如何把内部系统管起来」：账号与权限、租户与配额、操作留痕、运行可观测、流程可编排。opic-techbase 把这些横向能力做成可复用的底座，业务域只需接入自己的表与页面，不必重复实现鉴权、审计、审批与监控。

K8s 域对齐 `k8smanager` 参照站，覆盖部署基线、集群档案、机器台账、资源浏览、治理审计、Helm 与部署任务；前端以 17 个独立叶子页接入用户工作台，Pod 与机器终端均为 xterm.js 真终端。

本仓库包含后端服务（Gin）、管理控制台与用户工作台前端（React + Ant Design）、MCP 服务端、K8s HTTP/WebSocket 接口、数据库迁移、本体模型（YAML）、部署编排、语料回归与开发文档。

## 文档

| 文档 | 内容 |
|---|---|
| [新人培训入门](docs/ONBOARDING.md) | 背景 / 架构 / 环境 / 首次启动 / 开发流程 |
| [API 参考](docs/API-REFERENCE.md) | 204 个业务端点 + 5 个健康检查端点，含鉴权级别与权限码 |
| [MCP 使用指南](docs/MCP-GUIDE.md) | MCP 接入、20 个工具清单、客户端配置、安全约定 |
| [MCP 接入评估](docs/MCP-EVALUATION.md) | 方案选型、工具集设计、风险与分期 |
| [编译与部署](docs/DEPLOYMENT.md) | 构建、生产部署、迁移回滚、fork 清单 |
| [运维手册](docs/OPERATIONS.md) | 健康检查 / 监控告警 / 日志 / 备份 / 凭据 / 故障速查 / DNS 劫持排障 |
| [控制台补全记录](docs/CONSOLE-COMPLETION.md) | 对齐 gopherforge 的模块补全范围与验证方式 |
| [K8s 功能对齐台账](porting/04-k8s-parity.md) | 与 k8smanager 参照站逐项对齐的差异、决策与端到端验证（P01–P13、真终端、上箭头历史） |
| [K8s/机器表 DDL](porting/k8s-machine-schema-ddl.sql) | 现网 `otechbase` schema 下 18 张 `biz_k8s_*` 表的完整导出 |
| [上游 PR 与 Fork 追补](docs/PR-AND-SYNC-GUIDE.md) | 如何向上游提 PR、Fork 如何追补增量 |
| [FAQ](docs/FAQ.md) | 实战踩坑速查（SSO / SQL / 部署 / 前端 / AI） |

## 架构

opic-techbase 由三个运行单元组成，共享同一套 `internal/service` 业务层：

- **`techbase`** —— 后端主服务。Gin 提供 `/api` REST 接口与 `/health`、`/metrics` 探针；启动时自动执行 goose 迁移与种子数据；内置 Temporal worker（承载流程解释器与 SLA 看护工作流）与监控采样调度器。
- **`frontend`** —— nginx 托管的 React SPA，含管理控制台与用户工作台两套界面。
- **`mcpserver`** —— 独立的 MCP 服务端，以 Streamable HTTP 暴露工具，直接调用 `internal/service`，不经过 HTTP 层。

请求链路：

- 浏览器 → Traefik（`techbase.<domain>`）→ `/api`、`/health`、`/metrics` 转发到 `techbase`，其余路径到 `frontend`。
- 浏览器（用户工作台 K8s/机器页）→ `/api/v1` → `internal/api/k8s` → `internal/service/k8s`；Pod exec 与 SSH 登录在 WebSocket 升级后直接桥接 PTY 字节流。
- AI Agent → `POST /mcp`（Bearer JWT）→ `mcpserver` → `internal/service` → PostgreSQL / Temporal / NATS。

数据面依赖：PostgreSQL 16（本地 compose）/ 18.6（生产 Pigsty），业务库 67 张表 / 18 个 goose 迁移，其中 18 张 `biz_k8s_*` 表服务 K8s 与机器管理；Redis（令牌吊销黑名单，可选）、NATS JetStream（领域事件）、Temporal（流程运行时）。

K8s 域不引入 `client-go`：REST 通过 kubeconfig 的 mTLS 与通用资源客户端访问 API Server；Pod exec 用自研最小 RFC6455 客户端直连 `v4.channel.k8s.io`（不经过节点 SSH 跳板），机器 SSH 走 `x/crypto/ssh` 的 PTY。两条终端链路都支持尺寸协商，浏览器侧统一由 xterm.js 渲染。

所有业务接口使用统一的 `{"returnInfo":{"returnCode","errorMsg"},"data":...}` 信封，成功码 `SUC0000`；鉴权为 JWT Bearer + RBAC 权限码，`sys_user.session_epoch` 变更可让某用户全部令牌立即失效。K8s 写接口统一要求 `system:k8s:manage` 并挂操作审计。

### 核心能力

| 能力 | 说明 |
|---|---|
| **管理控制台** | 仪表盘、系统管理、消息中心、日志审计、运维监控、智能客服、AI 与智能体七大模块，共 204 个业务 REST 端点 |
| **K8s 集群与资源** | 集群档案 / 凭据 / 健康检测、9 类资源浏览与动作、YAML / 详情 / 日志；kubeconfig 直连，大响应上限提升到 128 MiB |
| **部署基线** | Kubernetes ↔ kubeasz ↔ 操作系统版本映射、24 个操作系统、兼容矩阵与部署向导选项，支持新增 / 编辑 / 删除闭环 |
| **机器管理** | 机器台账、SSH 探测、Fernet 托管密码、主机水位缓存、分配 / 回收与 SSH 真终端 |
| **K8s 治理与编排** | 大盘与统计快照、命名空间授权、操作 / Secret 审计、Helm 操作、部署任务状态机（dry-run / start / cancel / retry）与批量删除 |
| **交互终端** | xterm.js + fit addon：二进制帧透传 ANSI 与中文、双向 resize、无本地回显；Pod 优先 `bash -i`，上箭头可召回历史命令 |
| **流程编排** | Temporal 驱动的 DSL 设计器（START / STEP / TIMER / CONDITION / HUMAN / END），支持发布、试运行、运行台账与人工审批 Signal |
| **组织与租户** | 用户 / 角色 / 权限 / 资源树（菜单）、部门 / 岗位、租户与租户套餐；租户有效用户上限取 `min(租户上限, 套餐上限)` |
| **日志与审计** | 操作 / 登录 / 审计日志与在线用户；登录日志记录 IP、地域、UA，并提供省市落点地图与地域分布 |
| **运维监控** | 服务器 / 数据库 / Redis 指标、实时看板、定时任务、告警规则与事件、链路追踪 |
| **智能客服** | 坐席工作台、埋码站点、技能组、工单、低分会话、敏感词、待补充知识与客服统计 |
| **AI 与智能体** | 知识库检索、智能体定义与运行、用量报表（按模型 / 场景 / 用户）、配额管理、多供应商模型账号 |
| **MCP Server** | 20 个面向任务的工具（17 个只读 + 3 个动作），带权限码门禁与 `MCP:` 前缀审计 |
| **可观测与运维** | `/health` 四探针、Prometheus 文本指标、优雅退出、请求体上限、登录限速退避 |

## 与其他工具的关系

opic-techbase 是**业务底座**，不替代数据库、身份提供方、工作流引擎或网关，而是在它们之上提供管理与治理能力。

| 层次 | 相关工具 | 关系 |
|---|---|---|
| 工程模式与视觉体系 | [gopherforge](https://github.com/SuperiorChuo/gopherforge)（MIT） | 作为技术选型与工程布局的基准，控制台玻璃主题移植自其前端并保留来源注释；本项目在其模式上扩展业务模块 |
| K8s 管理参照实现 | [`liuhaixiao837-collab/k8smanager`](https://github.com/liuhaixiao837-collab/k8smanager)（Django / Vue） | 菜单、字段、按钮与弹窗交互的对齐来源；本仓以 Go / React 独立重写并逐页比对，终端从日志框升级为 xterm.js，Pod exec 改为 kubeconfig 直连 |
| 身份与认证 | ZITADEL、Casdoor | 作为 OIDC 身份提供方接入，平台侧负责角色映射、自动 provisioning 与会话签发；`AUTH_MODE=local` 保留本地回退 |
| 流程运行时 | Temporal | 流程解释器、人工任务等待与 SLA 定时器由 Temporal 承载；早期自研审批流引擎（V1）保留运行兼容，不再挂菜单 |
| 事件总线 | NATS JetStream | 流程事件（`instance.started` / `task.completed` / `sla.exceeded`）旁路发布，失败不阻塞主流程 |
| 数据与缓存 | PostgreSQL（Pigsty 供给）、Redis | PG 承载业务数据与迁移；Redis 仅用于令牌吊销，未启用时静默降级 |
| 入口与分发 | Traefik、Harbor | Traefik 负责子域路由与 TLS；Harbor 存放后端与前端镜像 |
| 通用 BPM 平台 | Camunda、Flowable 等 | 本项目不是通用 BPM。流程是 Temporal 解释器驱动的轻量 DSL，面向审批与编排场景，不提供 BPMN 全语义 |

如果你需要一个能同时管理账号权限、租户配额、审计留痕、运行监控，并且能把能力开放给 Agent 的内部平台底座，那是本项目覆盖的范围；如果只需要单个业务系统的 CRUD，直接写业务服务更轻。

## 仓库结构

| 组件 | 路径 | 说明 |
|---|---|---|
| **后端服务** | [`cmd/techbase/`](cmd/techbase) | 组合根：配置 → 日志 → Redis → PostgreSQL（goose）→ 种子 → Gin → Temporal worker → 优雅退出 |
| **MCP 服务端** | [`cmd/mcpserver/`](cmd/mcpserver)、[`internal/mcpserver/`](internal/mcpserver) | 独立进程，Streamable HTTP；认证、权限门禁、工具实现 |
| **HTTP 层** | [`internal/api/`](internal/api) | `routes.go` 路由表、`common` 响应助手、`auth` / `business` / `flow` / `system` / `adminconsole` 控制器 |
| **K8s HTTP/WS 层** | [`internal/api/k8s/`](internal/api/k8s) | 69 条 REST + 2 条 WebSocket（Pod exec、机器 SSH）；`WSQueryToken` 支持浏览器 WS，写接口统一权限码与操作审计 |
| **业务层** | [`internal/service/`](internal/service) | 认证、RBAC、租户、流程、工作台、客户、监控、客服、AI、审计；REST 与 MCP 共用 |
| **K8s 服务层** | [`internal/service/k8s/`](internal/service/k8s) | kubeconfig 解密 / mTLS、通用资源客户端、最小 RFC6455 exec 客户端、`x/crypto/ssh` PTY、61 条语料编译 harness |
| **K8s 前端** | [`frontend/src/pages/k8s/`](frontend/src/pages/k8s)、[`frontend/src/components/k8s/`](frontend/src/components/k8s) | 17 个 K8s 叶子页 + 机器列表；操作菜单 / 详情 / 日志 / Helm 弹窗，xterm 共享 hook |
| **移植与回归** | [`porting/`](porting)、[`var/e2e/k8s-corpus/`](var/e2e/k8s-corpus) | 与参照站差异台账、61 条语料与 hash 同口径验收、现网 DDL 导出 |
| **工作流** | [`pkg/temporalflow/`](pkg/temporalflow) | DSL 解析、解释执行、Temporal 驱动、人工任务 Signal |
| **共享库** | [`pkg/`](pkg) | 错误码、日志、Redis、令牌、指标、健康检查、优雅退出、事件总线、工作流封装 |
| **数据库迁移** | [`migrations/`](migrations) | goose 序号迁移，18 个文件 / 67 张表（含 18 张 `biz_k8s_*`），启动自动 Up |
| **本体模型** | [`models/`](models) | 七模型 YAML（M1/M2/M5/M6/MU），供本体注册表与种子流程使用 |
| **前端** | [`frontend/`](frontend) | React 19 + Ant Design 6 + Redux Toolkit + React Router 7 + Vite；`@xyflow/react` 流程设计器 |
| **部署编排** | [`docker-compose.yml`](docker-compose.yml)、[`docker-compose.infra.yml`](docker-compose.infra.yml)、[`Dockerfile`](Dockerfile) | 应用栈（后端 / 前端 / MCP）与数据栈（PG / Redis）分离 |
| **文档** | [`docs/`](docs) | 入门、部署、运维、API、MCP、FAQ |
| **脚本** | [`scripts/`](scripts) | 上游 PR 准备、Fork 追补同步 |

## 基础软件依赖

版本以 `go.mod`、`frontend/package.json` 与 Dockerfile 为准；基础设施版本为生产部署实际使用的版本。

### 运行时与基础设施

| 组件 | 版本 | 上游仓库 |
|---|---|---|
| Go | 1.27 | <https://github.com/golang/go> |
| PostgreSQL | 16（`postgres:16-alpine`，本地）/ 18.6（生产 Pigsty） | <https://github.com/postgres/postgres> |
| Redis | 8（`redis:8-alpine`） | <https://github.com/redis/redis> |
| NATS Server | 2.14.7 | <https://github.com/nats-io/nats-server> |
| Temporal | 1.29.0 | <https://github.com/temporalio/temporal> |
| Traefik | v3 | <https://github.com/traefik/traefik> |
| nginx | 1.27（`nginx:1.27-alpine`） | <https://github.com/nginx/nginx> |
| Node.js | 24（仅构建阶段） | <https://github.com/nodejs/node> |
| Alpine Linux | 3.20（运行时基础镜像） | <https://github.com/alpinelinux/docker-alpine> |
| ZITADEL（可选身份提供方） | v2.70.0 | <https://github.com/zitadel/zitadel> |

### 后端（Go 模块）

| 模块 | 版本 | 上游仓库 |
|---|---|---|
| `github.com/gin-gonic/gin` | v1.12.0 | <https://github.com/gin-gonic/gin> |
| `gorm.io/gorm` | v1.31.0 | <https://github.com/go-gorm/gorm> |
| `gorm.io/driver/postgres` | v1.6.0 | <https://github.com/go-gorm/postgres> |
| `github.com/pressly/goose/v3` | v3.27.3 | <https://github.com/pressly/goose> |
| `github.com/golang-jwt/jwt/v5` | v5.3.1 | <https://github.com/golang-jwt/jwt> |
| `github.com/redis/go-redis/v9` | v9.22.0 | <https://github.com/redis/go-redis> |
| `github.com/nats-io/nats.go` | v1.54.0 | <https://github.com/nats-io/nats.go> |
| `go.temporal.io/sdk` | v1.49.0 | <https://github.com/temporalio/sdk-go> |
| `github.com/modelcontextprotocol/go-sdk` | v1.7.0 | <https://github.com/modelcontextprotocol/go-sdk> |
| `go.uber.org/zap` | v1.28.0 | <https://github.com/uber-go/zap> |
| `gopkg.in/natefinch/lumberjack.v2` | v2.2.1 | <https://github.com/natefinch/lumberjack> |
| `golang.org/x/crypto` | v0.57.0 | <https://github.com/golang/crypto> |
| `gopkg.in/yaml.v3` | v3.0.1 | <https://github.com/go-yaml/yaml> |

### 前端（npm）

| 包 | 版本 | 上游仓库 |
|---|---|---|
| `react` / `react-dom` | 19 | <https://github.com/facebook/react> |
| `antd` | 6 | <https://github.com/ant-design/ant-design> |
| `@ant-design/icons` | 6 | <https://github.com/ant-design/ant-design-icons> |
| `@reduxjs/toolkit` | 2.5 | <https://github.com/reduxjs/redux-toolkit> |
| `react-redux` | 9.2 | <https://github.com/reduxjs/react-redux> |
| `react-router-dom` | 7.2 | <https://github.com/remix-run/react-router> |
| `axios` | 1.8 | <https://github.com/axios/axios> |
| `@xyflow/react` | 12.3 | <https://github.com/xyflow/xyflow> |
| `@xterm/xterm` | 6.0.0 | <https://github.com/xtermjs/xterm.js> |
| `@xterm/addon-fit` | 0.11.0 | <https://github.com/xtermjs/xterm.js> |
| `dayjs` | 1.11 | <https://github.com/iamkun/dayjs> |
| `vite` | 8 | <https://github.com/vitejs/vite> |
| `typescript` | 5.8 | <https://github.com/microsoft/TypeScript> |
| `@vitejs/plugin-react` | 5 | <https://github.com/vitejs/vite-plugin-react> |

以上第三方组件均使用宽松许可证（MIT / Apache-2.0 / BSD / PostgreSQL），具体条款以上游仓库为准。

## 使用

### 本地开发环境

前置：Go 1.27+、Node 20+、一个 PostgreSQL 16+ 实例（Redis / NATS / Temporal 可选）。K8s 域还需在集群档案中托管 kubeconfig；机器 SSH 登录需在台账登记加密密码。

```bash
# 1) 建库并配置连接（可用 GO_TECHBASE_DSN 整串覆盖）
createdb go_techbase

# 2) 启动后端（自动 goose 迁移 + 种子，幂等）
make dev                 # → http://localhost:9680

# 3) 启动前端开发服务器（proxy → 9680）
make frontend-install && make dev-frontend   # → http://localhost:5173
```

默认账号（`AUTH_MODE=local`）：`admin/admin123`（超管）、`sales/123456`、`cmanager/123456`、`gm/123456`。

K8s 冒烟：进入用户工作台 → K8s 管理 → 集群，确认 kubeconfig 可用；在 Pod 页「进入容器」应直接进入 `bash -i` 交互终端，`echo`、上箭头历史、`stty size` 均正常；机器管理选择已托管密码的节点「SSH 登录」应进入登录 shell。语料回归见 `var/e2e/k8s-corpus/`，61 条应全部通过。

一键全栈（自带 PG + Redis）：

```bash
cp .env.example .env
make compose-up          # 数据栈 → 应用栈（网关 :8000，后端调试口 127.0.0.1:9680）
make compose-down
```

冒烟路径：`sales` 登录 → 建草稿 → 提交（启动审批流）→ `cmanager` 待办通过 → `gm` 待办通过 → 客户状态变为「已通过」，流程实例 `APPROVED`。

### 单独构建

```bash
make build                 # 后端二进制 → bin/techbase
make frontend-build        # 前端产物 → frontend/dist
go build -o bin/mcpserver ./cmd/mcpserver   # MCP 服务端

make test                  # 单元测试
make lint                  # go vet
make migrate-status        # 查看迁移状态
```

## 部署

生产部署通过 `make deploy-prod` 完成：rsync 源码到目标机 → 在目标机构建镜像（`--network host` 规避 DNS 脏条目）→ 复制 compose 与配置 → `docker compose up -d`。迁移在容器启动时自动执行。

```bash
make deploy-prod           # 构建 + 部署 + 拉起
make deploy-prod-down      # 停止应用栈
```

关键环境变量（完整清单见 [部署指南](docs/DEPLOYMENT.md)）：

| 变量 | 说明 |
|---|---|
| `JWT_SECRET` | HS256 会话密钥（必填） |
| `K8S_SECRET_KEY` | K8s kubeconfig 与机器 SSH 密码的 Fernet 加密密钥；缺失时回退 `JWT_SECRET` |
| `DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME/DB_SCHEMA` | PostgreSQL 连接，schema 按中心域码隔离（K8s 域为 `otechbase`） |
| `REDIS_ENABLED/REDIS_HOST/REDIS_PORT/REDIS_PASSWORD` | Redis（令牌吊销） |
| `WORKFLOW_DRIVER/WORKFLOW_ADDRESS/WORKFLOW_NAMESPACE` | Temporal 连接（默认 `temporal:7233` / `opic`） |
| `EVENTBUS_DRIVER/EVENTBUS_URL` | 事件总线（`inproc` 或 `nats`） |
| `AUTH_MODE` + `ZITADEL_*` / `CASDOOR_*` | 认证模式与身份提供方参数 |
| `MCP_PORT` | MCP 服务端口（默认 9681） |
| `BASE_DOMAIN` | 子域后缀，决定 Traefik 路由域名 |

### 分发渠道

镜像推送到内部 Harbor：后端 `192.168.3.200:18700/opic/techbase`，前端 `192.168.3.200:18700/opic/techbase-frontend`（`make harbor-push`）。MCP 服务端复用后端镜像，通过 `entrypoint: ["/app/mcpserver"]` 启动。

HA-INFRA 的 techbase / K8s 域使用私有仓库 `registry.opic-dev.ccoe.tech/opic/`：后端 `opic-k8smanager`、前端 `opic-k8smanager-frontend`，由 `make image-push` / `make frontend-image-push` 构建推送；`docker-compose.k8smanager.yml` 提供参照栈编排，Traefik file provider 负责子域路由。

## 贡献

提交前请确认：

1. `go build ./...`、`go vet ./...`、`cd frontend && npm run build` 全部通过；
2. 新增或修改接口时同步更新 `docs/API-REFERENCE.md`；
3. 涉及数据库变更时新增 goose 迁移文件（禁止 AutoMigrate），并保证 `Down` 可回滚；
4. 新增管理端写操作需挂 `OperationAudit`，新增 MCP 写工具需声明权限码并写 `MCP:` 审计。

分支与提交信息沿用 `feat|fix|docs|chore(scope): 说明` 格式。

提交贡献即表示同意以[木兰宽松许可证第 2 版](LICENSE)授权该贡献。

## 路线图

本仓库不维护长期功能路线图，计划与进展以下列方式公开：

- **已完成**（近期）：控制台六大模块补全、租户与套餐、登录地域分布地图、流程实例 / 任务管理切换 Temporal、工作台四接口切换 Temporal、MCP Server 落地；K8s / 机器管理 / 部署基线全量对齐参照站、Pod exec 改为 kubeconfig 直连、终端升级为 xterm.js 并修复上箭头历史。
- **待办**（已知缺口）：系统工具中的代码生成 / 文件管理 / OAuth2 应用 / Webhook 订阅；用户工作台「流程管理」菜单仍指向 V1 页面；MCP 写操作工具扩展与二次确认；对外发布场景的地图合规替换（当前为内部示意图）。
- **限制**：流程引擎的「退回指定节点」在 Temporal 解释器下不支持（仅 APPROVE / REJECT）；V1 引擎保留运行兼容但不再演进。

## 社区

- **问题与建议**：通过仓库 Issue 反馈，附复现步骤与环境信息（版本、迁移号、部署方式）。
- **内部沟通**：OPIC 平台团队；生产问题走运维值班渠道。

## 安全与支持

- **报告漏洞**：请勿公开提交 Issue，直接联系平台团队。安全基线包括登录双维限速、操作审计（含 IP / 地域 / UA）、数据库错误不回显、请求体上限 8MB（K8s 资源响应上限 128 MiB）、凭据 Fernet 加密、会话代际可强制失效。
- **支持范围**：当前主分支与生产部署版本；历史 fork 的追补方式见 [上游 PR 与 Fork 追补](docs/PR-AND-SYNC-GUIDE.md)。

## 许可证

Copyright © 2026 wjluo

本项目采用**木兰宽松许可证第 2 版（Mulan PSL v2）**，全文见 [`LICENSE`](LICENSE)，也可从 <http://license.coscl.org.cn/MulanPSL2> 获取。

在遵守许可证条款的前提下，你可以自由复制、使用、修改和分发本软件，包括商业使用；分发时需保留版权与许可声明。许可证第 3 条明确不授予商标许可，第 5 条按「现状」提供软件、不附带任何明示或默示担保。

### 第三方与移植代码

- **gopherforge**（MIT）：管理控制台视觉体系（玻璃主题、登录页、Dashboard 样式）移植自其前端，移植文件头部保留来源注释；其 MIT 许可声明继续适用于该部分代码。
- **k8smanager（功能参照）**：K8s 管理、机器管理与部署基线的菜单 / 字段 / 交互以 `liuhaixiao837-collab/k8smanager` 为对齐来源，逐页比对后由本仓独立用 Go / React 实现，未引入其 Django / Vue 源码。
- **地图数据**：`frontend/src/assets/china-provinces.json` 为 34 个省级行政区（含台湾省、香港特别行政区、澳门特别行政区）；`world-countries.json` 不含中国要素，中国版图统一由省级图层绘制。当前地图用于内部后台的来源示意，**不作为对外发布的正式地图**；对外场景需改用具备测绘资质的在线底图。
