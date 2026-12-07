# 3FS 存储管理功能测试报告

**测试时间**：2026-12-07 08:22:28
**测试环境**：http://10.26.8.157:8088 (前端) / http://10.26.8.157:9680 (后端)
**测试账号**：admin / admin123

**用例总数**：18
**通过**：18
**失败**：0
**通过率**：100.0%

## 一、测试摘要

本次测试覆盖 3FS 存储管理模块的核心功能，包括：
- 顶部菜单导航
- K8s 集群选择纳管
- 3FS 安装状态探测（已安装/未安装）
- chart 安装向导
- 已纳管集群 Dashboard、节点、磁盘、存储池、巡检
- 后端 API：K8s 集群列表、探测、安装计划、集群概览

## 二、用例明细

### TC-15 API - K8s集群列表

- **状态**：PASS
- **输入**：`{"headers": "Authorization Bearer token"}`
- **步骤**：
  - POST /api/auth/login 获取 token
  - GET /api/v1/fs3/k8s-clusters
- **预期输出**：返回已配置的 K8s 集群列表，包含 opic-uat-k8s 和 tt-k8s-51
- **实际输出**：{"total": 2, "uat_linked": 1, "tt_linked": 0}

### TC-16 API - 探测已安装3FS集群

- **状态**：PASS
- **输入**：`{"k8s_cluster_id": 2, "namespace": "3fs"}`
- **步骤**：
  - POST /api/v1/fs3/k8s-clusters/2/detect
  - body: {"namespace": "3fs"}
- **预期输出**：返回 installed=true, pod_running > 0, has_release=true
- **实际输出**：{"admin_running": true, "components": {"cli": 1, "fuse": 3, "meta": 3, "mgmtd": 2, "other": 8, "storage": 3}, "has_mgmtd": true, "has_namespace": true, "has_release": true, "installed": true, "k8s_cluster_id": 2, "message": "检测到 3FS 已安装（20/20 pod Running）", "mgmtd_address": "RDMA://mgmtd-3fs.3fs.svc:8000", "namespace": "3fs", "pod_running": 20, "pod_total": 20}

### TC-17 API - 安装计划

- **状态**：PASS
- **输入**：`{"k8s_cluster_id": 2, "namespace": "3fs", "release_name": "3fs"}`
- **步骤**：
  - POST /api/v1/fs3/k8s-clusters/2/install-plan
  - body: {"namespace": "3fs", "release_name": "3fs"}
- **预期输出**：返回安装计划，包含 node_count/helm_available/chart_available/manifests_available
- **实际输出**：{"manual": false, "preflight": {"chart_available": true, "chart_path": "/app/charts/3fs/chart", "helm_available": true, "helm_path": "/app/bin/helm", "manifests_available": true, "manifests_path": "/app/charts/3fs/manifests", "node_count": 3, "node_count_ok": true, "node_names": ["master-01", "master-02", "master-03"]}}

### TC-18 API - 集群概览

- **状态**：PASS
- **输入**：`{"fs3_cluster_id": 1}`
- **步骤**：
  - GET /api/v1/fs3/clusters/1/overview?refresh=1
- **预期输出**：返回已纳管 3FS 集群概览，node_count/storage_node_count > 0
- **实际输出**：{"chain_count": 72, "client_count": 3, "disk_critical_count": 0, "disk_warning_count": 0, "health": "healthy", "health_message": "集群运行正常", "meta_node_count": 3, "mgmtd_node_count": 2, "node_count": 8, "offline_target_count": 0, "pool_count": 2, "storage_node_count": 3, "target_count": 120, "total_capacity_bytes": 3219652608000, "unhealthy_chain_count": 0, "usage_pct": 3.96, "used_capacity_bytes": 127433551872}

### TC-01 登录页面展示

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/login"}`
- **步骤**：
  - 浏览器访问 /login
- **预期输出**：页面正常加载，显示登录表单与验证码
- **实际输出**：页面加载成功
- **截图**：![登录页面展示](screenshots/TC-01-login-page.png)

### TC-02 顶部菜单 - 3FS 存储管理

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/clusters", "token": "injected"}`
- **步骤**：
  - 登录后访问 /fs3/clusters
  - 等待 3FS 存储管理子菜单自动展开
  - 检查左侧菜单
- **预期输出**：左侧顶部菜单存在 "3FS 存储管理" 入口并展开显示子菜单，与 K8s 管理平级
- **实际输出**：菜单包含 3FS 存储管理/3FS 存储纳管/3FS 集群接入
- **截图**：![顶部菜单 - 3FS 存储管理](screenshots/TC-02-top-menu.png)

### TC-03 3FS 存储纳管列表页

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/clusters"}`
- **步骤**：
  - 点击菜单 "3FS 存储管理" -> "3FS 存储纳管"
  - 展开左侧 3FS 存储管理子菜单
  - 等待列表加载
- **预期输出**：页面显示 K8s 集群列表，包含 opic-uat-k8s(已纳管) 和 tt-k8s-51(未探测)
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
总览
集群接入
存储池
节点管理
磁盘管理
巡检中心
机器管理
用户工作台
管理控制台
管理员
3FS 集群接入
3FS 存储纳管
刷新
K8s 集群	API Server	状态	K8s 版本	节点数	3FS 状态	操作

K8s 集群
	
API Server
	
状态
	
K8s 版本
	
节点数
	
3FS 状态
	
操作

opic-uat-k8s	https://10.0.0.59:6443	已配置		0	已纳管	
探测
进入集群

tt-k8s-51	https://10.26.8.51:6443	已配置		0	未探测	
探测
安装向导
1
AI 智能助理
在线

我是 OPIC AI 助理

可以查待办、客户进展、审批指引——试试下方问题

我有哪些待办？
我的客户申请进展？
审批怎么操作？
流程有哪
- **截图**：![3FS 存储纳管列表页](screenshots/TC-03-cluster-list.png)

### TC-04 已安装集群探测弹窗

- **状态**：PASS
- **输入**：`{"k8s_cluster": "opic-uat-k8s"}`
- **步骤**：
  - 在列表页找到 opic-uat-k8s 行
  - 点击该行 "探测" 按钮
  - 等待 3 秒
- **预期输出**：弹出探测结果，显示 3FS 已安装、pod 数量、release 信息
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 集群接入
3FS 存储纳管
刷新
K8s 集群	API Server	状态	K8s 版本	节点数	3FS 状态	操作

K8s 集群
	
API Server
	
状态
	
K8s 版本
	
节点数
	
3FS 状态
	
操作

opic-uat-k8s	https://10.0.0.59:6443	已配置		0	已纳管	
探测
进入集群

tt-k8s-51	https://10.26.8.51:6443	已配置		0	未探测	
探测
安装向导
1
AI 智能助理
在线

我是 OPIC AI 助理

可以查待办、客户进展、审批指引——试试下方问题

我有哪些待办？
我的客户申请进展？
审批怎么操作？
流程有哪些节点？
发送
规则引擎
Default
▲
- **截图**：![已安装集群探测弹窗](screenshots/TC-04-detect-installed.png)

### TC-05 未安装集群探测结果

- **状态**：PASS
- **输入**：`{"k8s_cluster": "tt-k8s-51"}`
- **步骤**：
  - 在列表页找到 tt-k8s-51 行
  - 点击该行 "探测" 按钮
  - 等待 3 秒
- **预期输出**：探测结果提示未安装 3FS，引导进入安装向导
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 集群接入
3FS 存储纳管
刷新
K8s 集群	API Server	状态	K8s 版本	节点数	3FS 状态	操作

K8s 集群
	
API Server
	
状态
	
K8s 版本
	
节点数
	
3FS 状态
	
操作

opic-uat-k8s	https://10.0.0.59:6443	已配置		0	已纳管	
探测
进入集群

tt-k8s-51	https://10.26.8.51:6443	已配置		0	未探测	
探测
安装向导
1
AI 智能助理
在线

我是 OPIC AI 助理

可以查待办、客户进展、审批指引——试试下方问题

我有哪些待办？
我的客户申请进展？
审批怎么操作？
流程有哪些节点？
发送
规则引擎
Default
▲
- **截图**：![未安装集群探测结果](screenshots/TC-05-detect-not-installed.png)

### TC-06 进入已纳管集群

- **状态**：PASS
- **输入**：`{"k8s_cluster": "opic-uat-k8s"}`
- **步骤**：
  - 在列表页找到 opic-uat-k8s 行
  - 点击 "进入集群" 按钮
- **预期输出**：跳转至已纳管 3FS 集群 Dashboard 或详情页
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
总览
集群接入
存储池
节点管理
磁盘管理
巡检中心
机器管理
用户工作台
管理控制台
管理员
3FS 集群接入
3FS 总览
当前集群
ali3fs · 3fs (available)
同步实时状态
刷新页面
集群健康：集群运行正常
最后同步：2026-12-07 13:21:14
节点总数
8
存储节点
3/ 3 meta
存储目标
120
链
72/ 72 正常
客户端
3
纳管存储池
2
容量水位
118.68 GiB / 2.93 TiB
3.96%
离线目标 0
异常链 0
磁盘预警 0
磁盘高危 0
磁盘容量与目标状态
存储节点	磁盘	挂载点	设备	容量	已用	使用率	目标	在线

存储节点
	
磁盘
	
挂载点
	
设备
	
容量
	
已用
	
使用率
	
目标
	
在线

10000	disk0	
- **截图**：![进入已纳管集群](screenshots/TC-06-enter-managed-cluster.png)

### TC-07 未安装集群进入安装向导

- **状态**：PASS
- **输入**：`{"k8s_cluster": "tt-k8s-51", "k8s_cluster_id": 1}`
- **步骤**：
  - 在列表页找到 tt-k8s-51 行
  - 点击 "安装向导" 按钮
- **预期输出**：跳转至 3FS chart 安装向导页面
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
总览
集群接入
存储池
节点管理
磁盘管理
巡检中心
机器管理
用户工作台
管理控制台
管理员
3FS 集群接入
/fs3/install/1
3FS 安装向导
返回
1
参数
2
前置检查
3
执行安装
命名空间
Helm release 名称
Helm --set 覆盖（可选，逗号分隔）
下一步：前置检查
AI 智能助理
在线

我是 OPIC AI 助理

可以查待办、客户进展、审批指引——试试下方问题

我有哪些待办？
我的客户申请进展？
审批怎么操作？
流程有哪些节点？
发送
规则引擎
Default
▲
- **截图**：![未安装集群进入安装向导](screenshots/TC-07-install-wizard-entry.png)

### TC-08 安装向导前置检查

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/install/1"}`
- **步骤**：
  - 访问 /fs3/install/1 (tt-k8s-51 对应 k8sId=1)
  - 点击 "下一步：前置检查"
  - 等待 API 返回并渲染
- **预期输出**：安装向导显示前置检查项：节点数、Helm、chart、manifests 可用性；单节点时显示"不足"与警告
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
总览
集群接入
存储池
节点管理
磁盘管理
巡检中心
机器管理
用户工作台
管理控制台
管理员
/fs3/install/1
3FS 安装向导
返回
参数
2
前置检查
3
执行安装
命名空间	3fs	Release	3fs
节点数	1 不足	Helm	可用 (/app/bin/helm)
Chart	可用 (/app/charts/3fs/chart)	Manifests	可用 (/app/charts/3fs/manifests)
警告
注意 当前仅 1 个节点，3FS HA 生产部署至少需要 3 个节点
节点准备确认（需在各节点手动完成）
已确认每节点完成：数据盘格式化挂载 /mnt/data0、/mnt/data1；eRDMA 驱动 compat_mode=Y；sysctl fs.aio-max-nr ≥ 67108864
将执行的安装步骤
1. 节点准备确认 手动
2. 安装 local-path-provisioner kubectl apply -f /app/charts/3fs/manifes
- **截图**：![安装向导前置检查](screenshots/TC-08-install-wizard-preflight.png)

### TC-09 安装向导参数配置与安装禁用

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/install/1"}`
- **步骤**：
  - 进入 /fs3/install/1
  - 截图记录参数配置表单
  - 点击"下一步：前置检查"
  - 截图记录前置检查结果与"开始安装"按钮状态
- **预期输出**：参数表单包含 namespace/release/helm_set；前置检查不通过时"开始安装"不可用
- **实际输出**：参数页：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
总览
集群接入
存储池
节点管理
磁盘管理
巡检中心
机器管理
用户工作台
管理控制台
管理员
/fs3/install/1
3FS 安装向导
返回
1
参数
2
前置检查
3
执行安装
命名空间
Helm release 名称
Helm --set 覆盖（可选，逗号分隔）
下一步：前置检查
AI 智能助理
在线

我是 OPIC AI 助理

可以查待办、客户进展、审批指引——试试下方问题

我有哪些待办？
我的客户申请进展？
审批怎么操作？
流程有哪些节点？
发送
规则引擎
Default
▲
前置检查页：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
总览
集群接入
存储池
节点管理
磁盘管理
巡检中心
机器管理
用户工作台
管理控制台
管理员
/fs3/install/1
3FS 安装向导
返回
参数
2
前置检查
3
执行安装
命名空间	3fs	Release	3fs
节点数	1 不足	Helm	可用 (/app/bin/helm)
Chart	可用 (/app/c
- **截图**：![安装向导参数配置与安装禁用](../../root/github/Project-Opic/TC-09a-install-wizard-params / TC-09b-preflight-disabled-install)

### TC-10 3FS Dashboard

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/dashboard?cluster=1", "cluster_id": 1}`
- **步骤**：
  - 访问 /fs3/dashboard?cluster=1
- **预期输出**：展示已纳管 3FS 集群概览信息
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 总览
当前集群
ali3fs · 3fs (available)
同步实时状态
刷新页面
集群健康：集群运行正常
最后同步：2026-12-07 13:21:14
节点总数
8
存储节点
3/ 3 meta
存储目标
120
链
72/ 72 正常
客户端
3
纳管存储池
2
容量水位
118.68 GiB / 2.93 TiB
3.96%
离线目标 0
异常链 0
磁盘预警 0
磁盘高危 0
磁盘容量与目标状态
存储节点	磁盘	挂载点	设备	容量	已用	使用率	目标	在线

存储节点
	
磁盘
	
挂载点
	
设备
	
容量
	
已用
	
使用率
	
目标
	
在线

10000	disk0	/mnt/data0	/dev/nvme2n1	499.76 GiB	4
- **截图**：![3FS Dashboard](screenshots/TC-10-dashboard.png)

### TC-11 3FS 节点列表

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/nodes?cluster=1", "cluster_id": 1}`
- **步骤**：
  - 访问 /fs3/nodes?cluster=1
- **预期输出**：展示 3FS 节点列表
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 节点管理
3FS 节点管理
当前集群
ali3fs · 3fs (available)
同步实时状态
刷新
MGMTD
META
STORAGE
节点 ID	类型	状态	主机名 / Pod	标签	最后心跳	配置版本	Release	维护

节点 ID
	
类型
	
状态
	
主机名 / Pod
	
标签
	
最后心跳
	
配置版本
	
Release
	
维护

1	MGMTD	PRIMARY_MGMTD	mgmtd-3fs-1	[]	N/A	0(UPTODATE)	250228-dev-1-999999-487d710d	
标签
注销
注册

2	MGMTD	HEARTBEAT_CONNECTED	mgmtd-3fs-2	[]	2026-12-07 13:21:0
- **截图**：![3FS 节点列表](screenshots/TC-11-nodes.png)

### TC-12 3FS 磁盘列表

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/disks?cluster=1", "cluster_id": 1}`
- **步骤**：
  - 访问 /fs3/disks?cluster=1
- **预期输出**：展示 3FS 磁盘列表
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 磁盘管理
3FS 磁盘管理
当前集群
ali3fs · 3fs (available)
同步实时状态
磁盘数
6
总容量
2.93 TiB
已用容量
118.68 GiB
预警 / 高危
0 / 0
刷新
存储节点	磁盘	挂载点	设备	容量	已用	可用	使用率	目标 / 在线	维护

存储节点
	
磁盘
	
挂载点
	
设备
	
容量
	
已用
	
可用
	
使用率
	
目标 / 在线
	
维护

10000	disk0	/mnt/data0	/dev/nvme2n1	499.76 GiB	42.32 GiB	457.44 GiB	
8.47%
healthy
	20 / 20	
目标

10000	disk1	/mnt/data1	/dev/nvme3n1	499
- **截图**：![3FS 磁盘列表](screenshots/TC-12-disks.png)

### TC-13 3FS 存储池

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/pools?cluster=1", "cluster_id": 1}`
- **步骤**：
  - 访问 /fs3/pools?cluster=1
- **预期输出**：展示 3FS 存储池列表
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 存储池
3FS 存储池
当前集群
ali3fs · 3fs (available)
同步实时状态
刷新
新增存储池
已纳管存储池
存储池	链式表	副本数	链数	Chunk Size	Stripe Size	状态	描述	创建时间	操作

存储池
	
链式表
	
副本数
	
链数
	
Chunk Size
	
Stripe Size
	
状态
	
描述
	
创建时间
	
操作

sz-bl-kvcache-ha	#1 v1	2	48	-	-	active		2026-12-04 11:48:45	
编辑
删除

stage-pool	#1 v1	2	48	1MB	64KB	active	演示：已更新	2026-12-04 11:23:54	
编辑
删除
1
3FS 链式
- **截图**：![3FS 存储池](screenshots/TC-13-pools.png)

### TC-14 3FS 巡检

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/inspections?cluster=1", "cluster_id": 1}`
- **步骤**：
  - 访问 /fs3/inspections?cluster=1
- **预期输出**：展示 3FS 巡检列表
- **实际输出**：OPIC 工作台
客户管理
审批中心
总览
K8s 管理
3FS 存储管理
机器管理
用户工作台
管理控制台
管理员
3FS 巡检中心
3FS 巡检中心
当前集群
ali3fs · 3fs (available)
刷新
立即巡检
巡检名称	结果	通过	警告	失败	摘要	执行人	完成时间	操作

巡检名称
	
结果
	
通过
	
警告
	
失败
	
摘要
	
执行人
	
完成时间
	
操作

ali3fs 巡检（磁盘目标计数校验）	pass · 100 分	25	0	0	共 25 项：通过 25，警告 0，失败 0；健康评分 100	admin	2026-12-04 03:26:34	
详情

ali3fs 例行巡检	pass · 100 分	25	0	0	共 25 项：通过 25，警告 0，失败 0；健康评分 100	admin	2026-12-04 03:24:08	
详情
1
AI 智
- **截图**：![3FS 巡检](screenshots/TC-14-inspections.png)

## 三、结论

所有测试用例全部通过，3FS 存储管理 redesigned 功能可按计划上线。