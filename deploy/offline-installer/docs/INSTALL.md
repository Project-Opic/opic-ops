# 3FS 离线安装文档（INSTALL.md）

> 适用介质：`3fs-offline-installer`（ charts + 镜像包 + 脚本，全程无需外网）。
> 版本：与镜像 tag `oe-487d710` 对应。首次阅读建议按顺序执行 §1→§5。

## 1. 介质结构

```
3fs-offline-installer/
├── README.md                     # 总入口（速查命令）
├── bin/
│   ├── common.sh                 # 共享函数（日志/工具探测/SSH）
│   ├── preflight.sh              # 一键预检（§3）
│   ├── load-images.sh            # 镜像导入所有节点（可被 install.sh 调用）
│   └── install.sh                # 一键安装（§4）
├── conf/
│   └── install.conf.example      # 配置样例（复制为 install.conf 修改）
├── charts/3fs/
│   ├── chart/                    # 3FS Helm Chart（mgmtd/meta/storage/fuse/admin-cli/init-job/pdb）
│   └── manifests/                # local-path-provisioner / fdb-operator(CRD+部署) / loki / monitor
├── images/
│   ├── 3fs-images.tar            # 3FS 组件镜像（docker save 格式）
│   └── fdb-images.tar            # FDB + local-path-provisioner 镜像
└── docs/
    ├── INSTALL.md                # 本文档
    ├── OPERATIONS.md             # 运维文档
    └── FAQ.md                    # 常见问题
```

## 2. 环境要求

| 项目 | 要求 | 说明 |
|---|---|---|
| Kubernetes | ≥ 1.24，x86_64 | 已验证 v1.36（kubeasz 部署） |
| 节点数 | 生产 ≥ 3 | 单节点仅用于演示 |
| 数据盘 | 每存储节点 ≥ 1 块，挂载 `/mnt/data0`（可选 `/mnt/data1`） | xfs/ext4，写入 `/etc/fstab` |
| eRDMA | 每节点 erdma 设备 + RoCE v2 GID | 3FS 管理 RPC 强制 RDMA；详见 FAQ Q2 |
| 内核参数 | `fs.aio-max-nr ≥ 67108864` | `sysctl -w fs.aio-max-nr=67108864` 并持久化 |
| 内存 | 每节点 available ≥ 4Gi | FDB Pod limit 2Gi + 系统预留；不足会 OOM CrashLoop（FAQ Q8） |
| 工具 | kubectl（可访问集群）、helm（或介质 `bin/` 内置）、ssh 免密到各节点（可选） | |

## 3. 一键预检

```bash
cp conf/install.conf.example conf/install.conf   # 按环境修改
bin/preflight.sh conf/install.conf
```

预检覆盖：介质完整性 → 本机工具链 → 节点数/命名空间占用 → **逐节点**检查（数据盘挂载、eRDMA RoCE v2 GID、`fs.aio-max-nr`、`/dev/infiniband`、可用内存）→ 镜像包与节点镜像预置状态。

- 退出码 0 即通过（WARN 需人工确认）；FAIL 必须先修复。
- 无 SSH 免密时，节点级检查自动降级为「手工确认清单」输出。

## 4. 一键安装

```bash
bin/install.sh conf/install.conf
```

执行顺序（与平台 install-plan 一致）：

1. 预检（可 `--skip-preflight` 跳过，不建议）
2. `load-images.sh`：scp 镜像包到各节点并 `ctr -n k8s.io images import`（可 `--skip-images` 假定已预置）
3. `kubectl apply` local-path-provisioner → FDB CRD → FDB operator，等待 operator Ready
4. `helm install 3fs charts/3fs/chart -n 3fs --create-namespace -f <生成值>`（`--upgrade` 用于已存在 release）
5. 等待 admin-cli Ready → FDB 集群 available → 全部 3FS Pod Ready
6. 自动执行 `admin_cli list-nodes` 连通性验证，并提示平台纳管步骤

关键参数（`conf/install.conf`）：

| 参数 | 默认 | 说明 |
|---|---|---|
| `CLUSTER_ID` | `containerized` | 3FS 逻辑集群 ID |
| `STORAGE_NODES` / `DISKS_PER_NODE` | 3 / 2 | 决定 dataPlacement（target 自动规划） |
| `REPLICATION_FACTOR` | 2 | 存储副本数，必须 ≤ STORAGE_NODES |
| `IMAGE_3FS_PREFIX` / `IMAGE_TAG` | `registry.opic-dev.ccoe.vip:18700/opic` / `oe-487d710` | 与镜像 tar 内一致，无需可达 |

## 5. 安装后验证

```bash
kubectl -n 3fs get pods -o wide                 # mgmtd×2 / meta×3 / storage×N / fuse×N / admin-cli 全 Ready
kubectl -n 3fs get foundationdbcluster          # AVAILABLE=true，FULL REPLICATION=true
kubectl -n 3fs exec -i admin-cli-3fs -- sh -c \
  'printf "list-nodes\nlist-targets\n" | admin_cli --cfg=/etc/3fs/admin_cli.toml --config.cluster_id=containerized'
```

平台纳管（推荐）：UI → 3FS 存储管理 → 3FS 集群接入 → 对目标 K8s 集群「探测」→「进入集群/纳管」；
或 API `POST /api/v1/fs3/clusters`（namespace=3fs，admin_pod=admin-cli-3fs，cluster_id=containerized）。

## 6. 卸载

```bash
helm -n 3fs uninstall 3fs
kubectl delete namespace 3fs
kubectl delete -f charts/3fs/manifests/fdb-operator.yaml
kubectl delete -f charts/3fs/manifests/fdb-operator/apps.foundationdb.org_foundationdbclusters.yaml
kubectl delete namespace fdb
kubectl delete -f charts/3fs/manifests/local-path-provisioner.yaml   # 若不再需要
# 镜像可选清理：各节点 ctr -n k8s.io images rm <镜像>
```

> 卸载会删除全部 3FS 数据（含 FDB 元数据）。备份需求见 OPERATIONS.md §6。

## 7. 离线 registry 变体（可选）

介质采用「镜像直灌 containerd + IfNotPresent」方案，不依赖任何仓库。若客户规范要求走内部 registry：

1. 在 harbor 建项目（如 `opic`），`docker load -i images/3fs-images.tar` / `fdb-images.tar` 后逐镜像 retag+push；
2. 修改 `conf/install.conf` 的 `IMAGE_3FS_PREFIX`/`IMAGE_FDB_PREFIX` 指向内部仓库；
3. 各节点配置 registry 的 insecure/CA（containerd `certs.d` 或 harbor CA）。

FDB 镜像在介质中以 `easzlab.io.local:5000/foundationdb/*` 标签打包（与 chart `templates/fdb.yaml` 的 baseImage 前缀一致，`IfNotPresent` + 预置导入下无需解析该域名）；3FS 镜像前缀为 `registry.opic-dev.ccoe.vip:18700/opic`。若改用内部 registry，注意 FDB 三个镜像也必须保持 easzlab 前缀（或同步修改 chart）。
