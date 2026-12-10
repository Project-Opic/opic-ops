#!/usr/bin/env bash
# build-media.sh — 3FS 离线安装介质制作脚本（在能访问镜像源的构建机上执行，如 157）
# 用法: build/build-media.sh [MEDIA_DIR]
# 产物: MEDIA_DIR/{bin,conf,charts,images,docs} + 3fs-offline-installer-<日期>.tar.gz
set -euo pipefail

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"   # 仓库内 deploy/offline-installer
MEDIA="${1:-/data/opic/3fs-offline-installer}"
TAG="oe-487d710"
HARBOR="registry.opic-dev.ccoe.vip:18700"               # 3FS 镜像源（Harbor；偶发 502 需重试）

echo "==> 准备目录 $MEDIA"
mkdir -p "$MEDIA"/{bin,conf,charts,images,docs}
cp -r "$SRC"/bin/* "$MEDIA/bin/"
cp -r "$SRC"/conf/* "$MEDIA/conf/"
cp -r "$SRC"/docs/* "$MEDIA/docs/"
cp "$SRC/README.md" "$MEDIA/README.md"
chmod +x "$MEDIA/bin/"*.sh

echo "==> 复制 charts"
rm -rf "$MEDIA/charts/3fs"
mkdir -p "$MEDIA/charts"
cp -r /data/opic/techbase-release/charts/3fs "$MEDIA/charts/3fs"

echo "==> 拉取 3FS 镜像（Harbor，失败自动重试 5 次）"
# 注意：registry.opic-dev.ccoe.vip 在内网 DNS 有多条 A 记录（157/158/159），
# Harbor 仅部署在 157 —— 必须先在构建机 /etc/hosts 固定，否则 token 请求被轮询到无 Harbor 节点超时。
grep -q "registry.opic-dev.ccoe.vip" /etc/hosts || echo "10.26.8.157 registry.opic-dev.ccoe.vip" >> /etc/hosts
pull_retry() { local i; for i in 1 2 3 4 5; do docker pull "$1" && return 0; echo "retry $i: $1"; sleep 5; done; return 1; }
for img in 3fs-mgmtd 3fs-meta 3fs-storage 3fs-fuse 3fs-admin-cli; do
  pull_retry "$HARBOR/opic/$img:$TAG"
done
pull_retry "$HARBOR/opic/3fs-exporter:v0.1.6"

echo "==> 拉取 FDB / local-path 镜像（docker hub）"
pull_retry foundationdb/foundationdb:7.1.61
pull_retry foundationdb/fdb-kubernetes-operator:v2.0.0
pull_retry foundationdb/foundationdb-kubernetes-sidecar:7.1.61-1
pull_retry rancher/local-path-provisioner:v0.0.28

echo "==> 按 chart 引用 retag（fdb.yaml 固定使用 easzlab.io.local:5000 前缀，离线导入必须与之一致）"
docker tag foundationdb/foundationdb:7.1.61 \
  easzlab.io.local:5000/foundationdb/foundationdb:7.1.61
docker tag foundationdb/foundationdb-kubernetes-sidecar:7.1.61-1 \
  easzlab.io.local:5000/foundationdb/foundationdb-kubernetes-sidecar:7.1.61-1
docker tag foundationdb/fdb-kubernetes-operator:v2.0.0 \
  easzlab.io.local:5000/foundationdb/fdb-kubernetes-operator:v2.0.0

echo "==> 打包镜像"
docker save -o "$MEDIA/images/3fs-images.tar" \
  "$HARBOR/opic/3fs-mgmtd:$TAG" "$HARBOR/opic/3fs-meta:$TAG" "$HARBOR/opic/3fs-storage:$TAG" \
  "$HARBOR/opic/3fs-fuse:$TAG" "$HARBOR/opic/3fs-admin-cli:$TAG" "$HARBOR/opic/3fs-exporter:v0.1.6"
docker save -o "$MEDIA/images/fdb-images.tar" \
  easzlab.io.local:5000/foundationdb/foundationdb:7.1.61 \
  easzlab.io.local:5000/foundationdb/foundationdb-kubernetes-sidecar:7.1.61-1 \
  easzlab.io.local:5000/foundationdb/fdb-kubernetes-operator:v2.0.0 \
  rancher/local-path-provisioner:v0.0.28

echo "==> 生成 tar 包"
TAR="/data/opic/3fs-offline-installer-$(date +%Y%m%d).tar.gz"
tar -czf "$TAR" -C "$(dirname "$MEDIA")" "$(basename "$MEDIA")"
echo "完成: $TAR ($(du -h "$TAR" | cut -f1))"
echo "校验清单:"
echo "  3fs-images: $(docker load -qi "$MEDIA/images/3fs-images.tar" >/dev/null 2>&1 && echo ok)"
echo "  fdb-images: $(docker load -qi "$MEDIA/images/fdb-images.tar" >/dev/null 2>&1 && echo ok)"
