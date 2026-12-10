# 3FS 离线安装 FAQ

> 案例均来自 ALI3FS 真实排障记录（2026-12）。按安装→运行阶段排序。

## Q1 安装时 `create-targets` 没有生成任何 target？
`create-targets` 只遍历 **routing info 中已存在** 的 target。新节点/新磁盘必须先 `update-chain --mode add <chainId> <targetId>` 把 target 加入 chain table，再执行 create-targets。平台「磁盘管理」已自动完成这一步（幂等）；手工操作时 target ID 用标准公式 `((prefix*1e6+nodeId)*1000+(diskIndex+1))*100+(targetIndex+1)`。

## Q2 Pod 启动失败：`IBManager can't find available device` / `query GID failed`？
容器内 eRDMA GID 查询失败（Pod IP 为 /32，无法判定 zone）。逐节点确认：
```bash
grep -r "RoCE v2" /sys/class/infiniband/*/ports/*/gid_attrs/types/   # 必须有输出
cat /sys/module/erdma/parameters/compat_mode                          # 应为 Y
```
没有 eRDMA 设备/GID 的节点**不能**运行 3FS 客户端/存储，请加 taint 隔离：`kubectl taint nodes <node> opic.local/role=infra:NoSchedule`。

## Q3 镜像 `ImagePullBackOff`？
离线方案要求镜像已 `ctr -n k8s.io images import` 到**每个**节点且 `imagePullPolicy: IfNotPresent`。核对：
```bash
# 节点上（注意镜像名与 chart 引用完全一致，FDB 为 easzlab.io.local:5000 前缀）
ctr --address /run/containerd/containerd.sock -n k8s.io images ls | grep -E "3fs|foundationdb"
# 或重新执行介质脚本
bin/load-images.sh conf/install.conf
```
注意 157 这类 Docker 与 K8s containerd 并存的节点：镜像必须导入 K8s 实例（/run/containerd），Docker 里的镜像无效。

## Q4 `ezctl add-node` 后 DRBD/Harbor 故障（`nfsdata not defined`、NFS 卡死）？
kubeasz 把主机名改成了 `k8s-<ip>`，DRBD 资源按 `on ali<NN>` 匹配失败。**预防**：`ENABLE_SETTING_HOSTNAME=false`。**恢复**：`hostnamectl set-hostname ali<NN>` → 确认 `drbdadm status nfsdata` → 挂载 → 起 nfs-ganesha/keepalived → 重跑 add-node。详见 FS3-STORAGE.md §7.1。

## Q5 kubeasz 装节点会不会弄坏 Docker/Harbor？
会（默认覆盖 `/etc/containerd` 与 `containerd.service`）。叠加 Harbor 的节点用隔离 containerd 跑 playbook：
```bash
ansible-playbook -i clusters/<c>/hosts playbooks/22.addnode.yml \
  -e NODE_TO_ADD=<ip> -e @clusters/<c>/config.yml \
  -e CONTAINERD_ROOT_DIR=/var/lib/k8s-containerd -e CONTAINERD_STATE_DIR=/run/k8s-containerd \
  -e CONTAINERD_CONFIG_DIR=/etc/k8s-containerd -e CONTAINERD_SERVICE_NAME=containerd-k8s.service
```
inventory 节点行不要写 `CONTAINERD_*=` 内联变量（ezctl 不会将其传给 Ansible）。

## Q6 mgmtd 切换后 standby 一直 `HEARTBEAT_FAILED`？
standby 缓存了旧主 Pod IP。再删除一次 standby 的 mgmtd Pod 使其重新发现即可：`kubectl -n 3fs delete pod mgmtd-3fs-<n>`。

## Q7 FDB key 与 chain table 是怎么存的？如何彻底删除？
mgmtd 将 chain table 存于 FoundationDB：key = `CHIT` + 小端 uint32(tableId) + 小端 uint32(version)。上游 admin_cli 无删除命令；销毁存储池时平台在 fdb Pod 内执行 `fdbcli "writemode on; clearrange CHIT+chr(id) CHIT+chr(id+1)"`（id 1–254 精确区间）。FDB 删除后 mgmtd 内存仍保留，需逐个重启 mgmtd Pod 彻底清理（`list-chain-tables` 复核）。

## Q8 FDB Pod 间歇/连续 OOMKilled，控制面时好时坏？
fdb/meta Pod limit 仅 2Gi，内存紧张时 cgroup OOM（exit 137）→ 协调器抖动 → mgmtd lease 切换 → `RoutingInfoNotReady`。处置：
1. 大内存负载（如 vLLM）迁出 master；2) fdb Pod limit 提至 4Gi（先确认节点余量）或给 fdbserver 设 `--memory`；3) meta Pod 内存增长单独排查；4) 恢复窗口内重试失败操作（平台销毁命令已带 120s 超时+重试）。

## Q9 Harbor 间歇 502 / `docker pull` 报 `Client.Timeout exceeded while awaiting headers`？
排查顺序：
1. **DNS 多 A 记录轮询**：`getent hosts registry.opic-dev.ccoe.vip` 若返回多个 IP 而 Harbor 只部署在其中一台（本环境 157/158/159 三条 A 记录指向同一 Harbor 域名），连接会 2/3 概率打到无 Harbor 的节点。在执行机 `/etc/hosts` 固定 `10.26.8.157 registry.opic-dev.ccoe.vip` 即可（2026-12-10 介质构建时实测根治）。
2. Harbor core 健康：`curl -sk https://<harbor>/api/v2.0/health`；core 日志报 `failed to connect to ... harbor_db` 说明 PG 连接抖动。
3. Harbor 自身依赖 Redis sentinel（157 master）+ NFS/DRBD，恢复顺序见 FS3-STORAGE.md §7.1。

## Q10 后端容器重建后安装向导提示「chart/manifests 不可用」？
`/app/charts/3fs` 不在镜像内，必须只读卷挂载（如 `/data/opic/techbase-release/charts:/app/charts:ro`）。**禁止**手工 `docker cp`（重建即丢失）。预检会检查介质完整性，部署侧参照 INSTALL.md §7。

## Q11 平台销毁存储池提示未配置 `FS3_DROP_CHAIN_TABLE_CMD`？
该环境变量与 `FS3_DROP_CHAIN_TABLE_POD` 需注入后端容器（compose `environment:`，注意 `$` 要写成 `$$` 防 compose 插值）。模板与原理见 FS3-STORAGE.md §7.1；未配置时平台会拒绝销毁（安全设计），仅可「删除」平台登记。

## Q12 浏览器自动化长会话随机卡死？
同一浏览器页面连续大量整页截图后渲染进程偶发失联。措施：每 ~7 个用例重建 Page；所有等待使用显式超时（平台回归脚本 `tests/e2e/fs3_full_browser_test.py` 已内置）。
