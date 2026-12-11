---
title: 快速开始
linkTitle: 快速开始
weight: 2
description: >-
  环境准备、本地启动、默认账号与最小验证。
---

## 前置条件

| 工具 / 资源 | 版本 | 用途 |
|---|---|---|
| Go | ≥ 1.27 | 后端（以 `go.mod` 为准） |
| Node.js | ≥ 20 | 前端 |
| Docker + Compose | 最近版 | 依赖栈与镜像构建 |
| PostgreSQL | 16+ | 本地数据面（或使用 compose） |
| psql | 16 | 数据库操作 |

## 首次启动

### 1. 克隆与安装依赖

```bash
git clone https://github.com/Project-Opic/opic-ops.git
cd opic-ops
go mod download
(cd frontend && npm install)
cp configs/config.yml configs/config.local.yml
```
### 2. 本地启动后端

```bash
make dev          # 或 go run ./cmd/techbase
```

默认监听 `:9680`；启动时自动执行 goose 迁移与种子数据。
### 3. 启动前端

```bash
cd frontend
npm run dev       # http://localhost:5173
```

Vite 已把 `/api` 代理到 `localhost:9680`。
### 4. 登录

默认本地账号：`admin / admin123`（带图形验证码）。

- 管理控制台：系统管理、角色权限、流程、模型、审计；
- 用户工作台：客户申请、K8s/机器页、3FS 存储页。

## 验证

- `curl -fsS http://localhost:9680/health/live # 存活`
- `curl -fsS http://localhost:9680/health/ready # 就绪（含依赖）`
- `curl -fsS http://localhost:9680/metrics | head # Prometheus 指标`
- `cd frontend && npm run build # 前端产物构建通过`

## 注意

- 生产环境不要使用默认 admin 口令；首次登录后立即改密。
- `AUTH_MODE=local` 仅用于本地/应急；生产接入 ZITADEL/Casdoor OIDC。
- 数据库连接、JWT_SECRET 等通过环境变量覆盖 YAML；环境变量优先。
