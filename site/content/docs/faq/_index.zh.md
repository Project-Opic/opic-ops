---
title: FAQ
linkTitle: FAQ
weight: 9
description: >-
  常见问题与实战踩坑速查。
---

### 本地登录一直失败？

确认 `AUTH_MODE=local`、`ALLOW_LOCAL_LOGIN=true`，并使用默认 `admin/admin123`；若仍失败，检查验证码与登录限速。生产环境应走 OIDC。

### 迁移执行到一半失败怎么办？

先 `make migrate-status` 看版本；不要直接改 `goose_db_version`。修复失败迁移后重跑；生产回滚使用 `migrate-down` 并先备份。

### 为什么 K8s 接口不用 client-go？

为了支持多集群 kubeconfig、减小依赖并精确控制 REST/WS 行为。通用资源客户端 + 自研 RFC6455 客户端已覆盖资源浏览、YAML、日志与 Pod exec。

### Pod exec 为什么要直连 API Server？

不依赖节点 SSH 跳板，避免节点密码与网络暴露；通过 kubeconfig mTLS 与 `v4.channel.k8s.io` 协商 PTY，终端更稳定。

### 3FS 页面数据为什么不实时？

3FS 管理通过 `kubectl exec admin-cli-3fs -- admin_cli` 获取，结果写入 `biz_fs3_*` 快照；页面读取快照，按刷新/巡检任务更新。

### MCP 工具能执行写操作吗？

当前 20 个工具中 17 个只读、3 个动作；动作工具受权限码门禁与审计约束。写操作扩展会引入二次确认。

### 如何让某个用户的令牌立即失效？

递增该用户的 `sys_user.session_epoch`；所有已签发令牌立即失效，无需等待过期。

### 前端构建后接口 404？

检查 nginx 的 `/api` 反代与 Traefik 路由；本地开发确认 Vite proxy 指向 `localhost:9680`。
