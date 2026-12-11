---
title: ADR-002：不引入 client-go，自研 REST/WS 终端
linkTitle: ADR-002
weight: 2
description: >-
  用通用资源客户端 + 最小 RFC6455 客户端访问 K8s。
---

- 状态：已接受（2026-12）
- 决策者：OPIC Platform
- 相关模块：K8s 域

## 上下文

K8s 管理需要支持多集群 kubeconfig、资源浏览、YAML、日志与 Pod exec。client-go 功能全，
但依赖重、版本与集群耦合，且默认 exec 需要 SPDY/第三方库；本项目只需要一个受控子集。

## 决策

- REST 使用通用资源客户端，基于 kubeconfig 的 mTLS；
- Pod exec 使用自研最小 RFC6455 客户端直连 `v4.channel.k8s.io`；
- 机器 SSH 使用 `x/crypto/ssh` PTY；
- 两条终端都做尺寸协商，前端统一 xterm.js；
- 大响应上限提升到 128 MiB。

## 后果

- ✅ 依赖小、行为可控，便于统一审计与权限。
- ✅ 不依赖节点 SSH 跳板，减少凭据暴露。
- ⚠ 需要自己维护协议细节与兼容性测试（已有语料回归）。
- ⚠ 新资源类型需要扩展通用客户端映射。

## 被否决的备选

| 方案 | 否决理由 |
|---|---|
| client-go + SPDY | 依赖重、版本耦合；多集群管理复杂 |
| kubectl 子进程 | 权限与输出不可控，审计困难 |
| 节点 SSH 跳板 | 凭据扩散、网络暴露、终端体验差 |
