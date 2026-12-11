---
title: 安全基线
linkTitle: 安全基线
weight: 7
description: >-
  认证、授权、审计、凭据与网络边界。
---

安全默认值优先：最小权限、凭据不入库、敏感操作可审计、失败默认拒绝。

## 身份认证

- 生产使用 ZITADEL（运维侧）与 Casdoor（租户侧）OIDC；`AUTH_MODE=local` 仅本地/应急。
- JWT Bearer；`sys_user.session_epoch` 变更可立即吊销某用户全部令牌。
- 登录双维限速与验证码；失败退避。

## 授权模型

- RBAC 权限码；菜单、按钮、接口共用同一套权限。
- K8s 写接口统一要求 `system:k8s:manage`；3FS 写操作同样走权限码。
- MCP 工具带权限门禁；动作类工具额外审计。

## 审计

- 操作、登录、审计三类日志；登录日志含 IP、地域、UA。
- MCP 调用以 `MCP:` 前缀记录；K8s 写操作记录资源与结果。
- 审计日志不可由业务页面删除。

## 凭据与加密

- 机器密码使用 Fernet 加密托管；解密只在服务层，接口不回显。
- kubeconfig 加密存储；使用时解密到内存。
- `.env` 与 JWT_SECRET 不入 git；生产由密钥管理系统注入。

## 输入与输出

- 请求体上限 8 MB；K8s 大响应上限 128 MiB。
- 数据库错误不回显；统一错误码与中文原因。
- SQL 工具仅允许 SELECT/WITH、白名单、强制 LIMIT、每次审计。

## 网络边界

- 仅 Traefik 暴露 443；应用与数据面在内网。
- WebSocket 终端经过鉴权与 token 校验，不能被普通反向代理绕过。
- Webhook/回调使用签名与重放保护。
