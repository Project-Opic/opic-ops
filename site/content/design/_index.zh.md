---
title: 设计
linkTitle: 设计
weight: 20
description: >-
  架构决策记录（ADR）：关键取舍、边界与被否决方案。
---

架构决策记录（Architecture Decision Record）记录"为什么这样做"，与代码同等重要。

{{< cards >}}
{{< card link="/design/adr-001/" title="ADR-001">}}MCP 工具绕过 HTTP 层，直接调用 internal/service。{{< /card >}}
{{< card link="/design/adr-002/" title="ADR-002">}}用通用资源客户端 + 最小 RFC6455 客户端访问 K8s。{{< /card >}}
{{< card link="/design/adr-003/" title="ADR-003">}}所有业务接口共用响应契约与会话失效机制。{{< /card >}}
{{< /cards >}}
