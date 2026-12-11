> 📚 **完整工程文档 / Documentation**: <https://project-opic.github.io/opic-ops/>  
> 文档驱动开发（SDD）：开工先读 [`AGENTS.md`](AGENTS.md)，需求与设计见 [`docs/specs/`](docs/specs/)。

# opic-techbase

> 简体中文: [README-zh.md](README-zh.md)

[![License](https://img.shields.io/badge/License-MulanPSL--2.0-2E7D32)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](go.mod)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white)](frontend/package.json)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16%2B-4169E1?logo=postgresql&logoColor=white)](migrations)
[![MCP](https://img.shields.io/badge/MCP-Streamable%20HTTP-6E56CF)](docs/MCP-GUIDE.md)

[Documentation](#documentation) | [Architecture](#architecture) | [Usage](#usage) | [Deployment](#deployment) | [API Reference](docs/API-REFERENCE.md) | [MCP](docs/MCP-GUIDE.md) | [Roadmap](#roadmap) | [License](#license)

**opic-techbase is the technical foundation for the OPIC open intelligent compute platform**: a single Go + React repository that delivers system administration, audit logging, operations monitoring, customer service, AI and agents, Temporal-based workflow orchestration, plus Kubernetes operations and machine management — and exposes all of it to AI agents as MCP tools.

The platform answers a recurring organizational question: how do you operate internal systems at scale? Accounts and permissions, tenants and quotas, tamper-evident audit trails, runtime observability, and composable workflows. opic-techbase packages these cross-cutting capabilities as a reusable foundation so that business domains can plug in their own tables and pages without re-implementing authentication, auditing, approvals, or monitoring.

The K8s domain aligns with the `k8smanager` reference implementation: deployment baselines, cluster profiles, machine inventory, resource browsing, governance and audit, Helm, and deployment jobs. It surfaces as 17 dedicated leaf pages in the user workspace, with Pod and machine terminals built on xterm.js.

This repository contains the backend service (Gin), the admin console and user-workspace frontend (React + Ant Design), the MCP server, K8s HTTP/WebSocket APIs, database migrations, ontology models (YAML), deployment manifests, corpus regression assets, and developer documentation.

## Documentation

| Document | Contents |
|---|---|
| [Onboarding](docs/ONBOARDING.md) | Background, architecture, environment, first run, development workflow |
| [API Reference](docs/API-REFERENCE.md) | 204 business endpoints plus 5 health endpoints, with auth level and permission codes |
| [MCP Guide](docs/MCP-GUIDE.md) | MCP setup, the 20-tool catalog, client configuration, security rules |
| [MCP Evaluation](docs/MCP-EVALUATION.md) | Design options, tool-set design, risks, phasing |
| [Build & Deployment](docs/DEPLOYMENT.md) | Build, production rollout, migration rollback, fork checklist |
| [Operations](docs/OPERATIONS.md) | Health checks, monitoring and alerting, logging, backup, credentials, troubleshooting, DNS hijack diagnosis |
| [Console Completion](docs/CONSOLE-COMPLETION.md) | Module coverage aligned with gopherforge, and how it was verified |
| [3FS Storage Management](docs/FS3-STORAGE.md) | 3FS cluster onboarding, snapshots, pools, node/disk maintenance, inspections, APIs and deployment prerequisites |
| [K8s Parity Ledger](porting/04-k8s-parity.md) | Item-by-item differences, decisions, and end-to-end checks against k8smanager (P01–P13, real terminals, shell history) |
| [K8s/Machine Table DDL](porting/k8s-machine-schema-ddl.sql) | Full export of the 18 `biz_k8s_*` tables in the live `otechbase` schema |
| [Upstream PR & Fork Sync](docs/PR-AND-SYNC-GUIDE.md) | How to open a PR upstream and how forks catch up |
| [FAQ](docs/FAQ.md) | Field notes on SSO, SQL, deployment, frontend, and AI |

## Architecture

opic-techbase runs as three units that share a single `internal/service` business layer:

- **`techbase`** — the primary backend. Gin serves the `/api` REST surface plus `/health` and `/metrics` probes. On startup it runs goose migrations and seeds idempotently, and it hosts the Temporal worker (flow interpreter and SLA guardian) along with the monitoring sampler.
- **`frontend`** — a React SPA served by nginx, covering both the admin console and the end-user workspace.
- **`mcpserver`** — a standalone MCP server that speaks Streamable HTTP and calls `internal/service` directly, bypassing the HTTP layer entirely.

Request paths:

- Browser → Traefik (`techbase.<domain>`) → `/api`, `/health`, `/metrics` to `techbase`; everything else to `frontend`.
- Browser (workspace K8s/machine pages) → `/api/v1` → `internal/api/k8s` → `internal/service/k8s`; Pod exec and SSH login bridge PTY byte streams after a WebSocket upgrade.
- Browser (workspace 3FS pages) → `/api/v1/fs3` → `internal/api/fs3` → `internal/service/fs3` → `kubectl exec admin-cli-3fs -- admin_cli`; results are cached in `biz_fs3_*` snapshots.
- AI agent → `POST /mcp` (Bearer JWT) → `mcpserver` → `internal/service` → PostgreSQL / Temporal / NATS.

Data plane: PostgreSQL 16 (local compose) / 18.6 (production Pigsty), 78 business tables across 19 goose migrations — 18 of them `biz_k8s_*` for K8s and machine management, 11 `biz_fs3_*` for 3FS storage management — plus Redis (optional token revocation blacklist), NATS JetStream (domain events), and Temporal (workflow runtime).

The K8s domain deliberately avoids `client-go`: REST calls go through a generic resource client over kubeconfig mTLS; Pod exec uses a minimal in-house RFC 6455 client against `v4.channel.k8s.io` (no SSH jump host), while machine SSH uses `x/crypto/ssh` PTYs. Both terminal paths negotiate size and render through xterm.js in the browser.

Every business response uses a uniform envelope — `{"returnInfo":{"returnCode","errorMsg"},"data":...}` with `SUC0000` on success. Authorization is JWT Bearer plus RBAC permission codes; bumping `sys_user.session_epoch` invalidates all tokens for a user immediately. K8s write endpoints additionally require `system:k8s:manage` and emit operation audit records.

### Core Capabilities

| Capability | What it does |
|---|---|
| **Admin console** | Seven modules — dashboard, system administration, message center, audit logs, operations monitoring, customer service, AI and agents — across 204 business REST endpoints |
| **K8s clusters and resources** | Cluster profiles, credentials, health checks, nine resource kinds with actions, YAML/details/logs; kubeconfig direct access with a 128 MiB response ceiling |
| **Deployment baselines** | Kubernetes ↔ kubeasz ↔ OS version mappings, 24 operating systems, compatibility matrix, deploy-wizard options, and a full create/edit/delete loop |
| **Machine management** | Machine inventory, SSH probes, Fernet-managed passwords, host-waterline cache, assignment/unassignment, and a real SSH terminal |
| **K8s governance and orchestration** | Dashboard and statistics snapshots, namespace authorization, operation/secret audits, Helm actions, deployment job state machine (dry-run / start / cancel / retry), batch delete |
| **3FS storage management** | Cluster onboarding via `admin_cli` in Kubernetes, node/target/chain/disk snapshots, pool registration on chain tables, health checks and scored inspections, audit trail |
| **Interactive terminals** | xterm.js + fit addon: binary frames preserve ANSI and non-UTF-8 bytes, bidirectional resize, no local echo; Pod starts `bash -i` so ArrowUp recalls history |
| **Workflow orchestration** | Temporal-backed DSL designer (START / STEP / TIMER / CONDITION / HUMAN / END) with publish, dry run, run ledger, and human-approval signals |
| **Organization and tenants** | Users, roles, permissions, and a menu resource tree; departments and positions; tenants and tenant packages, where the effective user limit is `min(tenant limit, package limit)` |
| **Logging and audit** | Operation, login, and audit logs plus online users; login records capture IP, region, and user agent, with a city-level map and region distribution |
| **Operations monitoring** | Server, database, and Redis metrics; live board; scheduled jobs; alert rules and events; distributed tracing |
| **Customer service** | Agent desk, embedded sites, skill groups, tickets, low-rated conversations, sensitive words, knowledge gaps, and statistics |
| **AI and agents** | Knowledge-base retrieval, agent definitions and runs, usage reporting by model/scene/user, quotas, and multi-provider model accounts |
| **MCP server** | 20 task-oriented tools (17 read-only, 3 actions) with permission gating and `MCP:`-prefixed audit records |
| **Observability and operations** | Four health probes, Prometheus text metrics, graceful shutdown, request body limits, and login rate limiting with backoff |

## How opic-techbase Relates to Other Tools

opic-techbase is a **business foundation**, not a replacement for a database, an identity provider, a workflow engine, or a gateway. It layers management and governance on top of them.

| Layer | Tools | Relationship |
|---|---|---|
| Engineering model and visual system | [gopherforge](https://github.com/SuperiorChuo/gopherforge) (MIT) | Serves as the baseline for technology choices and repository layout. The console's glass theme is ported from its frontend with source headers preserved; this project extends the model with business modules |
| K8s management reference | [`liuhaixiao837-collab/k8smanager`](https://github.com/liuhaixiao837-collab/k8smanager) (Django / Vue) | Source of truth for menus, fields, buttons, and dialogs. This repo re-implements it independently in Go / React, upgrades log-style terminals to xterm.js, and replaces the SSH jump host with direct kubeconfig exec |
| Identity and authentication | ZITADEL, Casdoor | Integrated as OIDC providers. The platform handles role mapping, auto-provisioning, and session issuance; `AUTH_MODE=local` keeps a local fallback |
| Workflow runtime | Temporal | The flow interpreter, human-task waits, and SLA timers run on Temporal. The earlier in-house approval engine (V1) is retained for runtime compatibility but is no longer surfaced in the menu |
| Event bus | NATS JetStream | Flow events (`instance.started`, `task.completed`, `sla.exceeded`) are published on a side channel; failures never block the main approval path |
| Data and cache | PostgreSQL (provisioned by Pigsty), Redis | PostgreSQL holds business data and migrations; Redis is used only for token revocation and degrades silently when disabled |
| Ingress and distribution | Traefik, Harbor | Traefik handles subdomain routing and TLS; Harbor stores backend and frontend images |
| General-purpose BPM | Camunda, Flowable, and similar | This is not a general BPM platform. Flows are a lightweight DSL driven by a Temporal interpreter, aimed at approval and orchestration — not full BPMN semantics |

If you need a foundation that manages accounts and permissions, tenant quotas, audit trails, and runtime monitoring while exposing its capabilities to agents, that is the scope this project covers. If you only need CRUD for a single business system, a focused service will be lighter.

## Repository Map

| Component | Path | Description |
|---|---|---|
| **Backend service** | [`cmd/techbase/`](cmd/techbase) | Composition root: config → logging → Redis → PostgreSQL (goose) → seeds → Gin → Temporal worker → graceful shutdown |
| **MCP server** | [`cmd/mcpserver/`](cmd/mcpserver), [`internal/mcpserver/`](internal/mcpserver) | Standalone process over Streamable HTTP: authentication, permission gating, tool implementations |
| **HTTP layer** | [`internal/api/`](internal/api) | `routes.go` route table, `common` response helpers, and the `auth` / `business` / `flow` / `system` / `adminconsole` controllers |
| **K8s HTTP/WS layer** | [`internal/api/k8s/`](internal/api/k8s) | 69 REST routes plus 2 WebSocket routes (Pod exec and machine SSH); `WSQueryToken` enables browser WS, write routes share permission gating and audit |
| **Business layer** | [`internal/service/`](internal/service) | Auth, RBAC, tenants, flows, workbench, customers, monitoring, customer service, AI, audit — shared by REST and MCP |
| **K8s service layer** | [`internal/service/k8s/`](internal/service/k8s) | kubeconfig decryption / mTLS, generic resource client, minimal RFC 6455 exec client, `x/crypto/ssh` PTY, 61-case corpus compiler |
| **K8s frontend** | [`frontend/src/pages/k8s/`](frontend/src/pages/k8s), [`frontend/src/components/k8s/`](frontend/src/components/k8s) | 17 K8s leaf pages plus machine list; action menus / detail / log / Helm dialogs, shared xterm hook |
| **Porting and regression** | [`porting/`](porting), [`var/e2e/k8s-corpus/`](var/e2e/k8s-corpus) | Parity ledger against the reference site, 61 corpus cases with unified hash rules, live DDL export |
| **Workflow** | [`pkg/temporalflow/`](pkg/temporalflow) | DSL parsing, interpretation, Temporal driver, human-task signals |
| **Shared libraries** | [`pkg/`](pkg) | Error codes, logging, Redis, tokens, metrics, health checks, graceful shutdown, event bus, workflow wrappers |
| **Migrations** | [`migrations/`](migrations) | Sequential goose migrations: 19 files, 78 tables (including 18 `biz_k8s_*` and 11 `biz_fs3_*`), applied automatically at startup |
| **Ontology models** | [`models/`](models) | Seven-model YAML (M1/M2/M5/M6/MU) consumed by the ontology registry and seed flows |
| **Frontend** | [`frontend/`](frontend) | React 19 + Ant Design 6 + Redux Toolkit + React Router 7 + Vite; `@xyflow/react` for the flow designer |
| **Deployment** | [`docker-compose.yml`](docker-compose.yml), [`docker-compose.infra.yml`](docker-compose.infra.yml), [`Dockerfile`](Dockerfile) | Separate application stack (backend / frontend / MCP) and data stack (PG / Redis) |
| **Documentation** | [`docs/`](docs) | Onboarding, deployment, operations, API, MCP, FAQ |
| **Scripts** | [`scripts/`](scripts) | Upstream PR preparation and fork sync |

## Base Software

Versions are pinned in `go.mod`, `frontend/package.json`, and the Dockerfiles. Infrastructure versions are those used by the production deployment.

### Runtime and infrastructure

| Component | Version | Upstream repository |
|---|---|---|
| Go | 1.27 | <https://github.com/golang/go> |
| PostgreSQL | 16 (`postgres:16-alpine`, local) / 18.6 (production Pigsty) | <https://github.com/postgres/postgres> |
| Redis | 8 (`redis:8-alpine`) | <https://github.com/redis/redis> |
| NATS Server | 2.14.7 | <https://github.com/nats-io/nats-server> |
| Temporal | 1.29.0 | <https://github.com/temporalio/temporal> |
| Traefik | v3 | <https://github.com/traefik/traefik> |
| nginx | 1.27 (`nginx:1.27-alpine`) | <https://github.com/nginx/nginx> |
| Node.js | 24 (build stage only) | <https://github.com/nodejs/node> |
| Alpine Linux | 3.20 (runtime base) | <https://github.com/alpinelinux/docker-alpine> |
| ZITADEL (optional IdP) | v2.70.0 | <https://github.com/zitadel/zitadel> |

### Backend (Go modules)

| Module | Version | Upstream repository |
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

### Frontend (npm)

| Package | Version | Upstream repository |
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

All third-party components above ship under permissive licenses (MIT / Apache-2.0 / BSD / PostgreSQL). Refer to each upstream repository for the exact terms.

## Usage

### Local Development Environment

Prerequisites: Go 1.27+, Node 20+, and a PostgreSQL 16+ instance (Redis, NATS, and Temporal are optional). The K8s domain additionally requires a kubeconfig stored in the cluster profile; machine SSH login requires an encrypted password in the machine inventory.

```bash
# 1) Create a database and configure the connection (or override the whole DSN via GO_TECHBASE_DSN)
createdb go_techbase

# 2) Start the backend (migrations and seeds run automatically, idempotently)
make dev                 # → http://localhost:9680

# 3) Start the frontend dev server (proxies to :9680)
make frontend-install && make dev-frontend   # → http://localhost:5173
```

Default accounts (`AUTH_MODE=local`): `admin/admin123` (super admin), `sales/123456`, `cmanager/123456`, `gm/123456`.

K8s smoke test: open the user workspace → K8s management → clusters and confirm kubeconfig is available; on the Pod page, "Enter container" should open an interactive `bash -i` terminal where `echo`, ArrowUp history, and `stty size` all work; on the machine page, "SSH login" to a node with a managed password should open a login shell. Corpus regression lives in `var/e2e/k8s-corpus/` — all 61 cases should pass.

Full stack with bundled PostgreSQL and Redis:

```bash
cp .env.example .env
make compose-up          # data stack, then app stack (gateway :8000, backend debug port 127.0.0.1:9680)
make compose-down
```

Smoke path: sign in as `sales` → create a draft → submit (starts the approval flow) → `cmanager` approves the todo → `gm` approves → the customer moves to "approved" and the flow instance ends as `APPROVED`.

### Building Individual Components

```bash
make build                 # backend binary → bin/techbase
make frontend-build        # frontend assets → frontend/dist
go build -o bin/mcpserver ./cmd/mcpserver   # MCP server

make test                  # unit tests
make lint                  # go vet
make migrate-status        # migration status
```

## Deployment

Production deployment runs through `make deploy-prod`: it rsyncs the source to the target host, builds the images there (`--network host` to sidestep a stale DNS entry), copies compose and config files, then runs `docker compose up -d`. Migrations execute automatically when the container starts.

```bash
make deploy-prod           # build, deploy, start
make deploy-prod-down      # stop the application stack
```

Key environment variables (see the [Deployment Guide](docs/DEPLOYMENT.md) for the full list):

| Variable | Description |
|---|---|
| `JWT_SECRET` | HS256 session secret (required) |
| `K8S_SECRET_KEY` | Fernet key for kubeconfig and machine SSH passwords; falls back to `JWT_SECRET` when unset |
| `DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME/DB_SCHEMA` | PostgreSQL connection; schema is isolated per center code (K8s domain uses `otechbase`) |
| `REDIS_ENABLED/REDIS_HOST/REDIS_PORT/REDIS_PASSWORD` | Redis (token revocation) |
| `WORKFLOW_DRIVER/WORKFLOW_ADDRESS/WORKFLOW_NAMESPACE` | Temporal connection (defaults `temporal:7233` / `opic`) |
| `EVENTBUS_DRIVER/EVENTBUS_URL` | Event bus (`inproc` or `nats`) |
| `AUTH_MODE` plus `ZITADEL_*` / `CASDOOR_*` | Auth mode and identity provider settings |
| `MCP_PORT` | MCP server port (default 9681) |
| `BASE_DOMAIN` | Subdomain suffix that determines the Traefik route |

### Distribution Channels

Images are pushed to the internal Harbor registry: backend `192.168.3.200:18700/opic/techbase`, frontend `192.168.3.200:18700/opic/techbase-frontend` (`make harbor-push`). The MCP server reuses the backend image and starts via `entrypoint: ["/app/mcpserver"]`.

For HA-INFRA techbase / K8s, images go to the private registry `registry.opic-dev.ccoe.tech/opic/`: backend `opic-k8smanager` and frontend `opic-k8smanager-frontend`, built and pushed with `make image-push` / `make frontend-image-push`. `docker-compose.k8smanager.yml` describes the reference stack, and a Traefik file provider handles subdomain routing.

## Contributing

Before opening a pull request, please confirm:

1. `go build ./...`, `go vet ./...`, and `cd frontend && npm run build` all pass.
2. Any added or changed endpoint is reflected in `docs/API-REFERENCE.md`.
3. Schema changes ship as a new goose migration (never `AutoMigrate`), with a working `Down`.
4. New admin write operations are wrapped in `OperationAudit`; new MCP write tools declare a permission code and emit `MCP:` audit records.

Branch names and commit messages follow `feat|fix|docs|chore(scope): summary`.

By submitting a contribution, you agree to license it under the [Mulan PSL v2](LICENSE).

## Roadmap

This repository does not maintain a long-range feature roadmap. Planned work and progress are tracked in the open:

- **Recently completed**: the six console modules, tenants and packages, the login geo-distribution map, moving flow instances and task management onto Temporal, moving the four workbench endpoints onto Temporal, and the MCP server; full parity of K8s / machine management / deployment baselines with the reference site, direct kubeconfig Pod exec, xterm.js terminals, and the ArrowUp history fix.
- **Known gaps**: code generation, file management, OAuth2 applications, and webhook subscriptions under system tools; the workbench "workflow" menu still links to V1 pages; additional MCP write tools with confirmation flows; a compliant map replacement for any externally published scenario (the current map is an internal illustration).
- **Limitations**: "return to a specific node" is not supported by the Temporal interpreter (only `APPROVE` / `REJECT`); the V1 engine remains for runtime compatibility but is no longer developed.

## Community

- **Issues and suggestions**: open a repository issue with reproduction steps and environment details (version, migration number, deployment mode).
- **Internal channels**: the OPIC platform team; production incidents go through the on-call channel.

## Security & Support

- **Reporting a vulnerability**: please do not open a public issue; contact the platform team directly. The security baseline includes dual-dimension login rate limiting, operation auditing (IP, region, user agent), non-disclosure of database errors, an 8 MB request body limit (128 MiB for K8s resource responses), Fernet-encrypted credentials, and session-epoch invalidation.
- **Support scope**: the current main branch and the deployed production version. For catching up older forks, see [Upstream PR & Fork Sync](docs/PR-AND-SYNC-GUIDE.md).

## License

Copyright © 2026 wjluo

This project is licensed under the **Mulan Permissive Software License, Version 2 (Mulan PSL v2)**. The full text is in [`LICENSE`](LICENSE) and is also available at <http://license.coscl.org.cn/MulanPSL2>.

Subject to the terms of the license, you may copy, use, modify, and distribute this software, including for commercial purposes; copyright and license notices must be retained when redistributing. Section 3 grants no trademark license, and Section 5 provides the software on an "AS IS" basis without warranties of any kind.

### Third-Party and Ported Code

- **gopherforge** (MIT): the admin console's visual system (glass theme, login page, dashboard styling) is ported from its frontend, with source headers preserved in the ported files. Its MIT notice continues to apply to that portion.
- **k8smanager (functional reference)**: K8s management, machine management, and deployment baselines were aligned menu-by-menu and field-by-field against `liuhaixiao837-collab/k8smanager`, then independently re-implemented in Go / React in this repository. No Django / Vue source from the reference was vendored.
- **Map data**: `frontend/src/assets/china-provinces.json` contains 34 provincial-level divisions (including Taiwan Province, Hong Kong SAR, and Macao SAR); `world-countries.json` excludes China features so that China's territory is drawn exclusively from the provincial layer. The map is an internal illustration of login origins, **not a formal map for external publication**; any public-facing use must switch to a licensed online basemap.
