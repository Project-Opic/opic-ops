---
title: K8s 与 3FS 存储管理
linkTitle: K8s 与 3FS
weight: 8
description: K8s 资源浏览、真终端、机器管理，以及 3FS 集群/快照/池/磁盘运维。
---

## K8s 域

K8s 域对齐 `k8smanager` 参照实现，覆盖部署基线、集群档案、机器台账、资源浏览、
治理审计、Helm 与部署任务；前端以 17 个独立叶子页接入用户工作台。

### 资源与动作

- 9 类资源浏览与动作：工作负载、网络、存储、配置、RBAC 等；
- YAML 查看/编辑、详情、日志、删除、扩缩容；
- 大响应上限 128 MiB；kubeconfig 直连，不引入 client-go；
- 写接口要求 `system:k8s:manage` 并写操作审计。

### 终端链路

```text
浏览器 xterm.js ── WebSocket ── internal/api/k8s ── RFC6455 ── API Server
                                                     └─ v4.channel.k8s.io
```

- Pod exec 优先 `bash -i`，支持上箭头历史；
- 二进制帧透传 ANSI 与中文，双向 resize，无本地回显；
- 机器 SSH 使用 `x/crypto/ssh` PTY，与 Pod 终端共享前端 hook。

### 机器管理

机器台账、SSH 探测、Fernet 托管密码、主机水位缓存、分配/回收与 SSH 真终端。
资产占用冲突在绑定阶段拦截，避免一台机器被多个集群重复使用。

## 3FS 存储管理

3FS 页面经后端调用 `admin-cli-3fs` 的 `admin_cli`，把结果缓存到 `biz_fs3_*` 快照，
避免每次页面刷新都打存储集群。

### 能力

| 能力 | 说明 |
|---|---|
| 集群纳管 | 登记 3FS 集群、mgmtd/meta/storage 端点与凭据 |
| 快照 | 集群状态、容量、节点与磁盘视图；按巡检任务更新 |
| 池 | 存储池查看与维护动作 |
| 节点/磁盘 | 上线/下线、替换前的健康检查与影响评估 |
| 巡检 | 配置漂移、容量水位、副本与 target 健康 |

### 与 opic-3fs 的关系

- `opic-3fs` 提供源码基线、Helm chart 与运维脚本；
- `opic-3fs-operator` 提供 day-2 控制面（分批升级、节点替换、target 健康聚合）；
- 本仓提供统一的管理视图、权限与审计，不重复实现存储控制面。

### 排障入口

1. `kubectl -n 3fs get pods` 确认 mgmtd/meta/storage 与 admin-cli 状态；
2. 在 admin-cli Pod 内执行 `admin_cli` 子命令验证连通；
3. 检查 `biz_fs3_*` 快照更新时间与巡检任务日志；
4. 对照 [opic-3fs 运维文档](https://project-opic.github.io/opic-3fs/docs/operations/)。
