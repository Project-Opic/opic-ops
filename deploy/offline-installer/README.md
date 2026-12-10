# 3FS 离线安装器（3fs-offline-installer）

> 3FS（oe-487d710）全离线安装介质：charts + 镜像包 + 一键预检/安装脚本 + 文档。
> 无需外网、无需镜像仓库（镜像直灌各节点 containerd，`IfNotPresent` 拉取）。

## 快速开始（3 条命令）

```bash
cp conf/install.conf.example conf/install.conf   # 按需修改节点数/盘数/副本数等
bin/preflight.sh conf/install.conf               # ① 一键预检（介质/工具/节点/磁盘/eRDMA/内存）
bin/install.sh  conf/install.conf                # ② 一键安装（导镜像 → local-path/FDB operator → helm → 就绪等待 → 验证）
# ③ 平台纳管：UI → 3FS 存储管理 → 3FS 集群接入 → 探测/进入集群
```

## 文档

| 文档 | 内容 |
|---|---|
| [docs/INSTALL.md](docs/INSTALL.md) | 介质结构、环境要求、预检/安装/验证/卸载、离线 registry 变体 |
| [docs/OPERATIONS.md](docs/OPERATIONS.md) | 巡检、扩缩容、存储池与 chain table、升级、备份、监控告警 |
| [docs/FAQ.md](docs/FAQ.md) | 12 个真实案例 FAQ（target 创建、eRDMA、镜像、DRBD、containerd 隔离、FDB OOM、Harbor 等） |

## 环境要求速览

- K8s ≥ 1.24，生产 ≥ 3 节点；每存储节点数据盘挂 `/mnt/data0[/mnt/data1]`
- 每节点 eRDMA + RoCE v2 GID、`fs.aio-max-nr ≥ 67108864`、available 内存 ≥ 4Gi
- 执行机：kubectl 可用；ssh 免密到各节点（否则镜像导入与节点预检会输出手工指引）

## 介质制作

`build/build-media.sh` 记录了本介质的制作方式（镜像来源与打包命令），重建或升级镜像 tag 时参考执行。
