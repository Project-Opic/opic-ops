---
title: 部署指南
linkTitle: 部署指南
weight: 4
description: >-
  构建、部署、迁移与回滚的完整路径。
---

## 构建矩阵

| 产物 | 命令 | 说明 |
|---|---|---|
| 后端二进制 | `make build` | 输出 `bin/techbase` |
| 前端产物 | `make frontend-build` | 输出 `frontend/dist` |
| 后端镜像 | `make docker-build` | 本地 Docker 构建 |
| 前端镜像 | `make frontend-image` | 如仓库提供该 target |
| Harbor 镜像 | `make harbor-build && make harbor-push` | 打 tag 并推送 |
| 生产部署 | `make deploy-prod` | 服务器侧构建 + compose 拉起 |

## 部署步骤

### 1. 生产部署（一条命令）

```bash
make deploy-prod
```

流程：rsync 源码到服务器 → 服务器侧 `docker build`（`--network host` 规避 DNS 脏条目）
→ 拷贝 compose/configs/CA → `compose up -d` → `curl -ks https://techbase.<domain>/health/live`。
### 2. 部署要点

- **必须在服务器侧构建**：本地 arm64 镜像无法在 amd64 主机运行。
- **迁移文件随包走**：`migrations/` 由 rsync 同步，goose 启动自动执行；漏传会卡版本。
- **凭据不进 git**：`.env`（JWT_SECRET 等）首启生成并 `chmod 600`。
- **滚动重建**：前后端镜像同时更新，无内省内库。
### 3. 运行形态

```text
compose 栈（opic-net）
  techbase       Gin :9680（DB 池 5~20，METRICS_ENABLED）
  frontend       nginx 静态 + /api 反代
  mcpserver      MCP Streamable HTTP（可选）
入口 Traefik      :443，techbase.<domain>
```
### 4. 迁移与回滚

```bash
make migrate-up        # 手动执行迁移
make migrate-status    # 查看版本
make migrate-down      # 回滚最近一笔（谨慎）
```

生产回滚优先回退镜像 tag，其次回滚迁移；迁移回滚前必须备份。

## 升级与回滚

- 应用回滚：恢复上一版镜像 tag，`docker compose up -d`。
- 迁移回滚：`make migrate-down` 只回退最近一笔；跨版本回滚需按迁移说明逐笔处理。
- 数据回滚：使用 Pigsty/pgBackRest 备份；恢复前停止写入面。
- 回滚后重跑 `/health/ready` 与核心页面冒烟。

## 注意事项

- 生产数据库由 Pigsty 供给，不在应用 compose 内；本地 compose 仅用于开发。
- HTTPS 证书与域名由 Traefik 统一管理；应用只暴露容器端口。
- 镜像 tag 不使用 `latest`；每次部署记录 commit 与 tag。
