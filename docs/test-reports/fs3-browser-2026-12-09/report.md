# 3FS 存储管理 · 全功能浏览器回归测试报告

**测试时间**：2026-12-09 22:51:58
**测试环境**：http://10.26.8.157:8088 (前端) / http://10.26.8.157:9680 (后端)
**测试方式**：Playwright 驱动 Chromium（headless_shell），逐步截图；API 用例请求/响应渲染为证据页截图
**用例总数**：26  **通过**：26  **失败**：0  **通过率**：100.0%

## 一、测试摘要

覆盖登录、菜单导航、集群接入（已安装/未安装探测、进入集群）、总览、节点、磁盘、存储池、巡检、K8s 部署台账，以及 13 个 API 用例（含 2 个无变更的销毁负向用例）。每个用例的每一步均留存截图（UI 步骤为真实页面，API 步骤为请求/响应证据页）。

## 二、用例明细

### TC-01 登录页面展示

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/login"}`
- **预期输出**：页面正常加载，显示登录表单、验证码图片与登录按钮
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开 /login，等待登录表单渲染  ![打开 /login，等待登录表单渲染](screenshots/TC-01/S01.png)

### TC-02 登录流程（验证码自动识别）

- **状态**：PASS
- **输入**：`{"username": "admin", "password": "admin123"}`
- **预期输出**：验证码自动识别并提交成功，进入用户工作台
- **实际输出**：token=eyJhbGciOiJIUzI1NiIsInR5...

**步骤明细**：

1. 登录页加载完成（验证码已渲染）（识别结果=V54M）  ![登录页加载完成（验证码已渲染）](screenshots/TC-02/S01.png)
2. 填写用户名/密码/验证码  ![填写用户名/密码/验证码](screenshots/TC-02/S02.png)
3. 点击登录并等待跳转（当前地址: http://10.26.8.157:8088/customer/apply）  ![点击登录并等待跳转](screenshots/TC-02/S03.png)

### TC-03 顶部菜单 - 3FS 存储管理

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：左侧菜单存在「3FS 存储管理」并展开显示：总览/集群接入/存储池/节点管理/磁盘管理/巡检中心
- **实际输出**：见各步骤截图

**步骤明细**：

1. 访问 /fs3/clusters（菜单初始状态）  ![访问 /fs3/clusters（菜单初始状态）](screenshots/TC-03/S01.png)
2. 展开 3FS 存储管理菜单后  ![展开 3FS 存储管理菜单后](screenshots/TC-03/S02.png)

### TC-04 3FS 存储纳管列表页

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/clusters"}`
- **预期输出**：列表包含 opic-uat-k8s（已纳管）与 tt-k8s-51（未探测）
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开集群接入列表并等待数据加载  ![打开集群接入列表并等待数据加载](screenshots/TC-04/S01.png)

### TC-05 已安装集群探测弹窗

- **状态**：PASS
- **输入**：`{"k8s_cluster": "opic-uat-k8s"}`
- **预期输出**：探测结果弹窗显示 3FS 已安装、pod 数量、release 信息
- **实际输出**：见各步骤截图

**步骤明细**：

1. 定位 opic-uat-k8s 行的「探测」按钮  ![定位 opic-uat-k8s 行的「探测」按钮](screenshots/TC-05/S01.png)
2. 点击 opic-uat-k8s 行「探测」按钮并等待结果  ![点击 opic-uat-k8s 行「探测」按钮并等待结果](screenshots/TC-05/S02.png)

### TC-06 进入已纳管集群

- **状态**：PASS
- **输入**：`{"k8s_cluster": "opic-uat-k8s"}`
- **预期输出**：跳转至 3FS 集群详情/Dashboard
- **实际输出**：见各步骤截图

**步骤明细**：

1. 定位 opic-uat-k8s 行的「进入集群」按钮  ![定位 opic-uat-k8s 行的「进入集群」按钮](screenshots/TC-06/S01.png)
2. 点击「进入集群」并等待跳转（当前地址: http://10.26.8.157:8088/fs3/dashboard?cluster=1）  ![点击「进入集群」并等待跳转](screenshots/TC-06/S02.png)

### TC-07 总览 Dashboard

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/dashboard"}`
- **预期输出**：展示节点/目标/链/容量水位/链式表/最近巡检等卡片，集群健康
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开总览页等待卡片渲染  ![打开总览页等待卡片渲染](screenshots/TC-07/S01.png)

### TC-08 节点管理页

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/nodes"}`
- **预期输出**：展示 MGMTD/META/STORAGE 节点快照（含 158 扩容的 storage-3fs-10003）
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开节点管理页等待列表渲染  ![打开节点管理页等待列表渲染](screenshots/TC-08/S01.png)

### TC-09 磁盘管理页

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/disks"}`
- **预期输出**：展示每节点磁盘容量/使用率与 target 维护入口
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开磁盘管理页等待渲染  ![打开磁盘管理页等待渲染](screenshots/TC-09/S01.png)

### TC-10 存储池页（含链式表快照）

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/pools"}`
- **预期输出**：展示 2 个存储池（stage-pool / sz-bl-kvcache-ha，replica=3）与链式表只读快照
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开存储池页等待渲染  ![打开存储池页等待渲染](screenshots/TC-10/S01.png)

### TC-11 巡检中心页

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/fs3/inspections"}`
- **预期输出**：展示巡检历史记录与评分
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开巡检中心等待渲染  ![打开巡检中心等待渲染](screenshots/TC-11/S01.png)

### TC-12 K8s 部署任务（157 扩容台账）

- **状态**：PASS
- **输入**：`{"url": "http://10.26.8.157:8088/k8s/deployments"}`
- **预期输出**：部署任务列表包含 aw-6-157manual09dec 且状态为「成功/succeeded」
- **实际输出**：见各步骤截图

**步骤明细**：

1. 打开 K8s 部署任务页等待渲染  ![打开 K8s 部署任务页等待渲染](screenshots/TC-12/S01.png)

### TC-13 未安装集群探测结果

- **状态**：PASS
- **输入**：`{"k8s_cluster": "tt-k8s-51"}`
- **预期输出**：探测结果提示未安装 3FS 并引导安装向导
- **实际输出**：见各步骤截图

**步骤明细**：

1. 定位 tt-k8s-51 行的「探测」按钮  ![定位 tt-k8s-51 行的「探测」按钮](screenshots/TC-13/S01.png)
2. 点击 tt-k8s-51 行「探测」并等待结果  ![点击 tt-k8s-51 行「探测」并等待结果](screenshots/TC-13/S02.png)

### TC-14 API - 登录态与用户信息

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：携带 cp_token 访问受保护接口成功
- **实际输出**：见各步骤截图

**步骤明细**：

1. GET /api/auth/info 校验登录态  ![GET /api/auth/info 校验登录态](screenshots/TC-14/S01.png)

### TC-15 API - K8s 集群列表

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：返回已配置集群（含 opic-uat-k8s）
- **实际输出**：见各步骤截图

**步骤明细**：

1. GET /api/v1/fs3/k8s-clusters  ![GET /api/v1/fs3/k8s-clusters](screenshots/TC-15/S01.png)

### TC-16 API - 探测已安装 3FS 集群

- **状态**：PASS
- **输入**：`{"k8s_cluster_id": 2, "namespace": "3fs"}`
- **预期输出**：installed=true，pod_running>0，has_release=true
- **实际输出**：见各步骤截图

**步骤明细**：

1. POST /api/v1/fs3/k8s-clusters/2/detect  ![POST /api/v1/fs3/k8s-clusters/2/detect](screenshots/TC-16/S01.png)

### TC-17 API - 安装计划

- **状态**：PASS
- **输入**：`{"k8s_cluster_id": 2, "release_name": "3fs"}`
- **预期输出**：返回 node_count/helm_available/chart_available/manifests_available
- **实际输出**：见各步骤截图

**步骤明细**：

1. POST /api/v1/fs3/k8s-clusters/2/install-plan  ![POST /api/v1/fs3/k8s-clusters/2/install-plan](screenshots/TC-17/S01.png)

### TC-18 API - 集群概览

- **状态**：PASS
- **输入**：`{"fs3_cluster_id": 1}`
- **预期输出**：summary.health=healthy，target_count≥168
- **实际输出**：见各步骤截图

**步骤明细**：

1. GET /api/v1/fs3/clusters/1/overview  ![GET /api/v1/fs3/clusters/1/overview](screenshots/TC-18/S01.png)

### TC-19 API - 节点快照

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：MGMTD/META/STORAGE 节点齐全（≥8）
- **实际输出**：见各步骤截图

**步骤明细**：

1. GET /api/v1/fs3/clusters/1/nodes  ![GET /api/v1/fs3/clusters/1/nodes](screenshots/TC-19/S01.png)

### TC-20 API - 目标状态（168 SERVING）

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：SERVING≥168 且无 OFFLINE
- **实际输出**：{"SERVING": 168}

**步骤明细**：

1. GET /api/v1/fs3/clusters/1/targets?page=1&size=200  ![GET /api/v1/fs3/clusters/1/targets?page=1&size=200](screenshots/TC-20/S01.png)

### TC-21 API - 链式表快照（无演练残留）

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：仅表 1 与表 3，不含 drill 表 97/99
- **实际输出**：tables=[1, 3]

**步骤明细**：

1. GET /api/v1/fs3/clusters/1/chain-tables  ![GET /api/v1/fs3/clusters/1/chain-tables](screenshots/TC-21/S01.png)

### TC-22 API - 存储池元数据对账

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：total=2 且全部 replica_count=3
- **实际输出**：{"sz-bl-kvcache-ha": 3, "stage-pool": 3}

**步骤明细**：

1. GET /api/v1/fs3/clusters/1/pools?page=1&size=50  ![GET /api/v1/fs3/clusters/1/pools?page=1&size=50](screenshots/TC-22/S01.png)

### TC-23 API - 池销毁负向（错误确认名）

- **状态**：PASS
- **输入**：`{"pool": "stage-pool"}`
- **预期输出**：拒绝：确认名不匹配；池数据无变更
- **实际输出**：见各步骤截图

**步骤明细**：

1. POST /pools/1/destroy（错误确认名）（预期被拒绝）  ![POST /pools/1/destroy（错误确认名）](screenshots/TC-23/S01.png)
2. 复查询池列表确认无变更  ![复查询池列表确认无变更](screenshots/TC-23/S02.png)

### TC-24 API - 池销毁负向（共享 chain table）

- **状态**：PASS
- **输入**：`{"pool": "stage-pool"}`
- **预期输出**：拒绝：chain table #1 仍被另外 1 个存储池引用；无变更
- **实际输出**：见各步骤截图

**步骤明细**：

1. POST /pools/1/destroy（正确确认名）（预期被拒绝）  ![POST /pools/1/destroy（正确确认名）](screenshots/TC-24/S01.png)

### TC-25 API - 157 扩容任务台账

- **状态**：PASS
- **输入**：`{"slug": "aw-6-157manual09dec"}`
- **预期输出**：部署任务存在且 status=succeeded
- **实际输出**：{"cluster_id": 2, "created_at": "2026-12-09 14:56:00", "execution_mode": "native", "finished_at": "2026-12-09 15:12:00", "id": 3, "message": "节点已通过 ezctl add-node 完整加入（failed=0）；containerd 使用隔离实例 containerd-k8s，Docker/Harbor/DRBD/keepalived 未受影响；节点已加 taint opic.local/role=infra:NoSchedule", "name": "扩容节点 worker-157", "operator": "admin", "request_snapshot": "{\"name\": \"扩容节点 worker-157\", \"slug\": \"aw-6-157manual09dec\", \"roles_6\": [\"node\"], \"task_type\": \"add_worker\", \"cluster_id\": 2, \"machine_ids\": [6], \"cluster_slug\": \"opic-uat-k8s\", \"execution_mode\": \"native\"}", "slug

**步骤明细**：

1. GET /api/v1/k8s/deployments?page=1&size=50  ![GET /api/v1/k8s/deployments?page=1&size=50](screenshots/TC-25/S01.png)

### TC-26 API - 操作审计记录

- **状态**：PASS
- **输入**：`{}`
- **预期输出**：审计列表存在且包含池销毁记录
- **实际输出**：见各步骤截图

**步骤明细**：

1. GET /api/v1/fs3/clusters/1/audits?page=1&size=10  ![GET /api/v1/fs3/clusters/1/audits?page=1&size=10](screenshots/TC-26/S01.png)
