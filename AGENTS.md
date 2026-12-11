# AGENTS.md — OPIC 技术底座 工作记忆索引（Agent 开工先读本文件）

> 本文件是工作记忆的**索引层**（第二层）。原始记录见 `docs/sessions/`（编年体，只增不改）。
> 维护规则见站点 [工作记忆规范](https://project-opic.github.io/opic-ops/contribute/session-log/)。

## 项目一句话

OPIC 技术底座（opic-techbase）是平台第一能力中心：Go + React 单仓，提供账号权限、审计、监控、流程编排、K8s/机器与 3FS 存储管理，并通过 MCP 把能力开放给 AI Agent。

## 必读顺序（新会话开工前）

1. 本文件（索引）
2. 相关 ADR：`site/content/design/adr-00*/`
3. 相关 SPEC/DESIGN：`docs/specs/`
4. 手册：`site/content/docs/`（架构、快速开始、部署、运维、参考）

## 当前状态（2026-12-11 更新）

- ✅ 文档站上线（OINK 主题，GitHub Pages）：https://project-opic.github.io/opic-ops/
- ✅ 浏览器回归 17/17 通过（含卡片点击与全站链接巡检）：`docs/test-reports/2026-12-11-site/report.md`
- ✅ SDD 流程生效：SPEC 模板、active 队列、Session Log、AGENTS.md 索引
- ✅ 204 个业务端点、20 个 MCP 工具、K8s 17 个叶子页与 3FS 存储管理可用

## 关键取舍速查

| 主题 | 结论 | 出处 |
|---|---|---|
| MCP 接入 | MCP Server 直接调用 `internal/service`，绕过 HTTP 层 | ADR-001 |
| K8s 客户端 | 不引入 client-go；通用 REST + 自研 RFC6455 PTY | ADR-002 |
| 接口契约 | 统一 JSON 信封 + JWT/RBAC + session_epoch | ADR-003 |

## 已否决方案（勿重复提议）

- 为 K8s 管理引入 client-go（依赖重、版本耦合、与多集群 kubeconfig 模型不匹配）
- MCP 通过 HTTP 回调自身 API（多一次序列化与鉴权，且工具面受 HTTP 契约限制）
- 让业务域各自实现鉴权/审计/审批（重复造轮子，审计口径分裂）
- 把 3FS 管理做成独立服务（复用 admin_cli 与统一权限/审计更简单）
- 在接口里回显数据库原始错误（泄露 schema 与 SQL）

## 下一步方向（按优先级）

1. 系统工具缺口：代码生成 / 文件管理 / OAuth2 应用 / Webhook 订阅
2. MCP 写操作工具扩展与二次确认
3. 3FS 快照与池化运维的更多自动化场景

## 会话索引

| 日期 | 主题 | 记录 |
|---|---|---|
| 2026-12-11 | 文档站上线 + SDD 流程建立 | `docs/sessions/2026-12-11-docs-bootstrap.md` |
| 2026-12-11 | 栏目卡片链接 404 排查与修复（OINK v1.7.0 尾斜杠根路径） | `docs/sessions/2026-12-11-card-links-fix.md` |
