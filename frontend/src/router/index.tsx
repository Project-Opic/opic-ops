import { useEffect, useState, type ReactNode } from 'react'
import { Navigate, Route, Routes, useParams } from 'react-router-dom'
import { Spin } from 'antd'
import { useDispatch, useSelector } from 'react-redux'
import { authApi } from '../api/auth'
import { getToken, clearToken } from '../api/request'
import { setAuth, clearAuth } from '../store/slices/authSlice'
import type { AppDispatch, RootState } from '../store'
import UserLayout from '../layouts/UserLayout'
import AdminLayout from '../admin/layout/AdminLayout'
import Login from '../pages/login'
import GlassForbidden from '../admin/pages/Forbidden'
import AdminDashboard from '../admin/pages/Dashboard'
import OperationLogs from '../admin/pages/logs/OperationLogs'
import LoginLogs from '../admin/pages/logs/LoginLogs'
import AuditLogs from '../admin/pages/logs/AuditLogs'
import OnlineUsers from '../admin/pages/OnlineUsers'
import NoticeManage from '../admin/pages/NoticeManage'
import ErrCodes from '../admin/pages/ErrCodes'
import { isAdminPermissions } from '../admin/access'
import CustomerApply from '../pages/customer/CustomerApply'
import CustomerQuery from '../pages/customer/CustomerQuery'
import Todo from '../pages/workbench/Todo'
import Done from '../pages/workbench/Done'
import Requested from '../pages/workbench/Requested'
import FlowDefinitions from '../pages/flow/FlowDefinitions'
import FlowDesigner from '../pages/flow/FlowDesigner'
import TemporalFlowDesignerPage, { TemporalFlowListPage } from '../pages/flow/TemporalFlowDesigner'
import TemporalRuns from '../pages/flow/TemporalRuns'
import TemporalTasks from '../pages/flow/TemporalTasks'
import AIModelConfigPage from '../admin/ai/AIModelConfig'
import IsolationPage from '../admin/ai/IsolationInfo'
import UserManage from '../pages/system/UserManage'
import RoleManage from '../pages/system/RoleManage'
import PermissionManage from '../pages/system/PermissionManage'
import ResourceManage from '../pages/system/ResourceManage'
// 系统管理补全
import DeptManage from '../admin/pages/system/DeptManage'
import PostManage from '../admin/pages/system/PostManage'
import DictManage from '../admin/pages/system/DictManage'
import SettingManage from '../admin/pages/system/SettingManage'
import TenantManage from '../admin/pages/system/TenantManage'
import BaselineList from '../pages/k8s/BaselineList'
import ClusterList from '../pages/k8s/ClusterList'
import MachineList from '../pages/k8s/MachineList'
import ResourceList from '../pages/k8s/ResourceList'
import Governance from '../pages/k8s/Governance'
import DeploymentList from '../pages/k8s/DeploymentList'
import Dashboard from '../pages/k8s/Dashboard'
import TaskCenter from '../pages/k8s/TaskCenter'
import NamespaceAuthz from '../pages/k8s/NamespaceAuthz'
import Helm from '../pages/k8s/Helm'
import Statistics from '../pages/k8s/Statistics'
import Audit from '../pages/k8s/Audit'
import K8sResourcePage, { RESOURCE_PAGE_CONFIGS } from '../pages/k8s/K8sResourcePage'
import Fs3Dashboard from '../pages/fs3/Dashboard'
import Fs3ClusterList from '../pages/fs3/ClusterList'
import Fs3InstallWizard from '../pages/fs3/InstallWizard'
import Fs3PoolList from '../pages/fs3/PoolList'
import Fs3NodeList from '../pages/fs3/NodeList'
import Fs3DiskList from '../pages/fs3/DiskList'
import Fs3InspectionList from '../pages/fs3/InspectionList'
import TenantPackages from '../admin/pages/system/TenantPackages'
// 消息中心
import InboxManage from '../admin/pages/msg/InboxManage'
import TemplateManage from '../admin/pages/msg/TemplateManage'
import SmsManage from '../admin/pages/msg/SmsManage'
// 系统监控
import MonitorServer from '../admin/pages/monitor/MonitorServer'
import DatabaseMonitor from '../admin/pages/monitor/DatabaseMonitor'
import RedisMonitor from '../admin/pages/monitor/RedisMonitor'
import TemporalMonitor from '../admin/pages/monitor/TemporalMonitor'
import NatsMonitor from '../admin/pages/monitor/NatsMonitor'
import LiveBoard from '../admin/pages/monitor/LiveBoard'
import JobManage from '../admin/pages/monitor/JobManage'
import AlertRules from '../admin/pages/monitor/AlertRules'
import TraceView from '../admin/pages/monitor/TraceView'
// 智能客服
import CsDesk from '../admin/pages/cs/CsDesk'
import CsSites from '../admin/pages/cs/CsSites'
import SkillGroups from '../admin/pages/cs/SkillGroups'
import CsStats from '../admin/pages/cs/CsStats'
import Tickets from '../admin/pages/cs/Tickets'
import KbMisses from '../admin/pages/cs/KbMisses'
import LowRatings from '../admin/pages/cs/LowRatings'
import SensitiveWords from '../admin/pages/cs/SensitiveWords'
// AI 与智能体
import AIAssistantPage from '../admin/pages/ai/AIAssistantPage'
import Knowledge from '../admin/pages/ai/Knowledge'
import Agents from '../admin/pages/ai/Agents'
import UsageReport from '../admin/pages/ai/UsageReport'
import Quotas from '../admin/pages/ai/Quotas'

/** 登录成功 / 恢复会话后的首页:一律进用户工作台(管理员经工作台 Header「管理控制台」入口或直接输 /admin 进控制台) */
export function resolveHomePath(_permissions?: string[] | undefined | null): string {
  return '/customer/apply'
}

/** 有 token 无 user 时先调 /auth/info 恢复登录态,失败清 token 回 /login */
function RequireAuth({ children }: { children: ReactNode }) {
  const token = getToken()
  const user = useSelector((s: RootState) => s.auth.user)
  const dispatch = useDispatch<AppDispatch>()
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!token || user) return
    let cancelled = false
    authApi
      .info()
      .then((info) => {
        if (!cancelled) dispatch(setAuth({ info }))
      })
      .catch(() => {
        if (!cancelled) {
          clearToken()
          dispatch(clearAuth())
          setFailed(true)
        }
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (!token || failed) return <Navigate to="/login" replace />
  if (!user) {
    return (
      <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100vh' }}>
        <Spin size="large" tip="加载中…" />
      </div>
    )
  }
  return <>{children}</>
}

/** 根路径:一律重定向到用户工作台 */
function RootRedirect() {
  return <Navigate to="/customer/apply" replace />
}

/** 旧设计器路径重定向:需要在运行时读取 :id 参数(Navigate.to 不会做参数插值) */
function LegacyDesignerRedirect() {
  const { id } = useParams()
  return <Navigate to={`/admin/flow/designer/${id ?? ''}`} replace />
}

/** 管理控制台守卫:无管理权限 → 玻璃风 403 */
function AdminGuard({ children }: { children: ReactNode }) {
  const permissions = useSelector((s: RootState) => s.auth.permissions)
  if (!isAdminPermissions(permissions)) return <Navigate to="/admin/403" replace />
  return <>{children}</>
}

export default function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<Login />} />

      {/* 根路径:一律重定向到用户工作台 */}
      <Route
        path="/"
        element={
          <RequireAuth>
            <RootRedirect />
          </RequireAuth>
        }
      />

      {/* 用户工作台(玻璃风):/customer/*、/workbench/* */}
      <Route
        path="/"
        element={
          <RequireAuth>
            <UserLayout />
          </RequireAuth>
        }
      >
        <Route path="customer/apply" element={<CustomerApply />} />
        <Route path="customer/query" element={<CustomerQuery />} />
        <Route path="workbench/todo" element={<Todo />} />
        <Route path="workbench/done" element={<Done />} />
        <Route path="workbench/requested" element={<Requested />} />
        {/* K8s 运维：菜单挂用户工作台（2026-12 调整）；/admin/k8s/* 旧路径保留兼容 */}
        {/* K8s 管理：路径逐项对齐参照站 k8smanager */}
        <Route path="k8s/dashboard" element={<Dashboard />} />
        <Route path="k8s/clusters" element={<ClusterList />} />
        <Route path="k8s/tasks" element={<TaskCenter />} />
        <Route path="k8s/nodes" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.nodes} />} />
        <Route path="k8s/namespaces" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.namespaces} />} />
        <Route path="k8s/namespace-authz" element={<NamespaceAuthz />} />
        <Route path="k8s/config" element={<BaselineList />} />
        <Route path="k8s/workloads" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.workloads} />} />
        <Route path="k8s/pods" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.pods} />} />
        <Route path="k8s/images" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.images} />} />
        <Route path="k8s/network" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.network} />} />
        <Route path="k8s/configs" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.configs} />} />
        <Route path="k8s/storage" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.storage} />} />
        <Route path="k8s/helm" element={<Helm />} />
        <Route path="k8s/events" element={<K8sResourcePage config={RESOURCE_PAGE_CONFIGS.events} />} />
        <Route path="k8s/statistics" element={<Statistics />} />
        <Route path="k8s/audit" element={<Audit />} />
        {/* 旧聚合路径保留兼容，避免既有书签 404 */}
        <Route path="k8s/baselines" element={<BaselineList />} />
        <Route path="k8s/resources" element={<ResourceList />} />
        <Route path="k8s/governance" element={<Governance />} />
        <Route path="k8s/deployments" element={<DeploymentList />} />
        {/* 机器管理：独立顶层菜单，路径对齐上游 machines/servers */}
        <Route path="machines/servers" element={<MachineList />} />
        {/* 3FS 存储管理：与 K8s 管理同级 */}
        <Route path="fs3/dashboard" element={<Fs3Dashboard />} />
        <Route path="fs3/clusters" element={<Fs3ClusterList />} />
        <Route path="fs3/install/:k8sId" element={<Fs3InstallWizard />} />
        <Route path="fs3/pools" element={<Fs3PoolList />} />
        <Route path="fs3/nodes" element={<Fs3NodeList />} />
        <Route path="fs3/disks" element={<Fs3DiskList />} />
        <Route path="fs3/inspections" element={<Fs3InspectionList />} />
      </Route>

      {/* 管理控制台(玻璃主题):/admin/* */}
      <Route path="/admin/403" element={<RequireAuth><GlassForbidden /></RequireAuth>} />
      <Route
        path="/admin"
        element={
          <RequireAuth>
            <AdminGuard>
              <AdminLayout />
            </AdminGuard>
          </RequireAuth>
        }
      >
        <Route index element={<Navigate to="/admin/dashboard" replace />} />
        <Route path="dashboard" element={<AdminDashboard />} />
        <Route path="system/users" element={<UserManage />} />
        <Route path="system/roles" element={<RoleManage />} />
        <Route path="system/permissions" element={<PermissionManage />} />
        <Route path="system/resources" element={<ResourceManage />} />
        <Route path="system/depts" element={<DeptManage />} />
        <Route path="system/posts" element={<PostManage />} />
        <Route path="system/dicts" element={<DictManage />} />
        <Route path="system/tenants" element={<TenantManage />} />
        <Route path="system/tenant-packages" element={<TenantPackages />} />
        <Route path="system/settings" element={<SettingManage />} />
        <Route path="k8s/baselines" element={<BaselineList />} />
        <Route path="k8s/clusters" element={<ClusterList />} />
        <Route path="k8s/resources" element={<ResourceList />} />
        <Route path="k8s/governance" element={<Governance />} />
        <Route path="k8s/deployments" element={<DeploymentList />} />
        <Route path="machines/servers" element={<MachineList />} />
        <Route path="flow/definitions" element={<FlowDefinitions />} />
        <Route path="flow/designer/:id" element={<FlowDesigner />} />
        <Route path="temporalflow" element={<TemporalFlowListPage />} />
        <Route path="temporalflow/designer/:id" element={<TemporalFlowDesignerPage />} />
        <Route path="temporalflow/designer/new" element={<TemporalFlowDesignerPage />} />
        {/* 流程实例 / 任务管理已切换 Temporal；旧 V1 路径做书签兼容重定向 */}
        <Route path="temporalflow/runs" element={<TemporalRuns />} />
        <Route path="temporalflow/tasks" element={<TemporalTasks />} />
        <Route path="flow/instances" element={<Navigate to="/admin/temporalflow/runs" replace />} />
        <Route path="flow/tasks" element={<Navigate to="/admin/temporalflow/tasks" replace />} />
        <Route path="ai-model-config" element={<AIModelConfigPage />} />
        <Route path="isolation" element={<IsolationPage />} />
        <Route path="logs/operation" element={<OperationLogs />} />
        <Route path="logs/login" element={<LoginLogs />} />
        <Route path="logs/audit" element={<AuditLogs />} />
        <Route path="online-users" element={<OnlineUsers />} />
        <Route path="notice" element={<NoticeManage />} />
        <Route path="msg/inbox" element={<InboxManage />} />
        <Route path="msg/templates" element={<TemplateManage />} />
        <Route path="msg/sms" element={<SmsManage />} />
        <Route path="errcodes" element={<ErrCodes />} />
        {/* 系统监控:旧 /admin/monitor 重定向到服务器监控 */}
        <Route path="monitor" element={<Navigate to="/admin/monitor/server" replace />} />
        <Route path="monitor/server" element={<MonitorServer />} />
        <Route path="monitor/database" element={<DatabaseMonitor />} />
        <Route path="monitor/redis" element={<RedisMonitor />} />
        <Route path="monitor/temporal" element={<TemporalMonitor />} />
        <Route path="monitor/nats" element={<NatsMonitor />} />
        <Route path="monitor/board" element={<LiveBoard />} />
        <Route path="monitor/job" element={<JobManage />} />
        <Route path="monitor/alerts" element={<AlertRules />} />
        <Route path="monitor/trace" element={<TraceView />} />
        {/* 智能客服 */}
        <Route path="cs/desk" element={<CsDesk />} />
        <Route path="cs/sites" element={<CsSites />} />
        <Route path="cs/skills" element={<SkillGroups />} />
        <Route path="cs/stats" element={<CsStats />} />
        <Route path="cs/tickets" element={<Tickets />} />
        <Route path="cs/kb-misses" element={<KbMisses />} />
        <Route path="cs/low-ratings" element={<LowRatings />} />
        <Route path="cs/sensitive" element={<SensitiveWords />} />
        {/* AI 与智能体 */}
        <Route path="ai/assistant" element={<AIAssistantPage />} />
        <Route path="ai/knowledge" element={<Knowledge />} />
        <Route path="ai/agents" element={<Agents />} />
        <Route path="ai/usage" element={<UsageReport />} />
        <Route path="ai/quotas" element={<Quotas />} />
        <Route path="biz/customers" element={<CustomerQuery />} />
        <Route path="biz/approval" element={<Todo />} />
      </Route>

      {/* 旧路径书签兼容:重定向到 /admin 对应页面 */}
      <Route path="/system/users" element={<Navigate to="/admin/system/users" replace />} />
      <Route path="/system/roles" element={<Navigate to="/admin/system/roles" replace />} />
      <Route path="/system/permissions" element={<Navigate to="/admin/system/permissions" replace />} />
      <Route path="/system/resources" element={<Navigate to="/admin/system/resources" replace />} />
      <Route path="/flow/definitions" element={<Navigate to="/admin/flow/definitions" replace />} />
      <Route path="/flow/instances" element={<Navigate to="/admin/flow/instances" replace />} />
      <Route path="/flow/tasks" element={<Navigate to="/admin/flow/tasks" replace />} />
      <Route path="/flow/designer/:id" element={<LegacyDesignerRedirect />} />

      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}
