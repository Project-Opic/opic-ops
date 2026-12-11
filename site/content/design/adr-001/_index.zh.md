---
title: ADR-001：MCP Server 直连 service 层
linkTitle: ADR-001
weight: 1
description: >-
  MCP 工具绕过 HTTP 层，直接调用 internal/service。
---

- 状态：已接受（2026-12）
- 决策者：OPIC Platform
- 相关模块：MCP / 接口层

## 上下文

需要把平台能力开放给 AI Agent。可选方案：MCP Server 通过 HTTP 调用自身 REST API，
或直接调用 `internal/service`。HTTP 方案会多一次序列化、鉴权与错误映射，且工具面受
REST 契约限制；MCP 需要的是面向任务的工具，而不是端点镜像。

## 决策

MCP Server 作为独立进程，直接调用 `internal/service`：

- 复用事务边界与业务校验；
- 工具入参/出参按 Agent 任务设计，不照搬 REST；
- 认证、权限门禁与审计在 MCP 层完成；
- 不经过 HTTP，减少一层故障面与延迟。

## 后果

- ✅ 工具面可以按任务组合多个服务调用。
- ✅ 与 REST 共享同一套业务规则，不会出现两套逻辑。
- ⚠ MCP 与后端需同版本部署，接口变更要同步。
- ⚠ 需要独立的认证与权限门禁实现。

## 被否决的备选

| 方案 | 否决理由 |
|---|---|
| MCP 调自身 REST | 多一次序列化与鉴权；工具受端点粒度限制 |
| 为 MCP 单独写一套 service | 重复业务逻辑，规则漂移 |
| 只暴露只读 SQL | 能力太窄，无法覆盖平台治理动作 |
