import { http, type PageResult } from '../request'

export interface Fs3Cluster {
  id: number
  organization_id: number
  k8s_cluster_id: number
  name: string
  cluster_id: string
  k8s_context: string
  namespace: string
  mgmtd_address: string
  admin_pod: string
  admin_config: string
  kubeconfig_path: string
  has_kubeconfig: boolean
  status: string
  last_test_status: string
  last_test_message: string
  last_tested_at: string
  last_synced_at: string
  node_count: number
  storage_node_count: number
  target_count: number
  chain_count: number
  client_count: number
  total_capacity_bytes: number
  used_capacity_bytes: number
  remark: string
  created_at: string
  updated_at: string
}

export interface Fs3K8sCluster {
  id: number
  name: string
  api_server: string
  status: string
  status_display: string
  kube_version: string
  node_count: number
  has_kubeconfig: boolean
  fs3_cluster_id: number
  has_fs3: boolean
}

export interface Fs3DetectResult {
  k8s_cluster_id: number
  namespace: string
  installed: boolean
  has_namespace: boolean
  has_release: boolean
  admin_running: boolean
  has_mgmtd: boolean
  mgmtd_address: string
  pod_total: number
  pod_running: number
  components: Record<string, number>
  message: string
}

export interface Fs3InstallPlan {
  k8s_cluster_id: number
  namespace: string
  release_name: string
  preflight: {
    node_count: number
    node_count_ok: boolean
    node_names: string[]
    helm_available: boolean
    helm_path: string
    chart_available: boolean
    chart_path: string
    manifests_available: boolean
    manifests_path: string
  }
  warnings: string[]
  steps: { name: string; manual?: boolean; command?: string; description?: string }[]
  manual: boolean
}

export interface Fs3InstallJob {
  id: number
  k8s_cluster_id: number
  cluster_pk: number
  namespace: string
  release_name: string
  status: string
  stage: string
  message: string
  log: string
  params: string
  created_by: string
  started_at: string
  finished_at: string
  created_at: string
  updated_at: string
}

export interface Fs3Summary {
  node_count: number
  storage_node_count: number
  meta_node_count: number
  mgmtd_node_count: number
  target_count: number
  chain_count: number
  client_count: number
  pool_count: number
  total_capacity_bytes: number
  used_capacity_bytes: number
  usage_pct: number
  offline_target_count: number
  unhealthy_chain_count: number
  disk_warning_count: number
  disk_critical_count: number
  health: 'healthy' | 'warning' | 'danger' | 'unknown'
  health_message: string
}

export interface Fs3Node {
  node_id: string
  node_type: string
  status: string
  hostname: string
  pid: string
  tags: string
  last_heartbeat: string
  config_version: string
  release_version: string
  registered: boolean
  updated_at: string
}

export interface Fs3Disk {
  node_id: string
  disk_index: number
  mount_path: string
  device: string
  filesystem: string
  capacity_bytes: number
  used_bytes: number
  available_bytes: number
  usage_pct: number
  status: 'healthy' | 'warning' | 'critical' | 'unknown'
  target_count: number
  serving_count: number
  updated_at: string
}

export interface Fs3Chain {
  chain_id: string
  chain_version: number
  status: string
  referenced_by: number
  preferred_order: string
  targets: string
  updated_at: string
}

export interface Fs3ChainTable {
  chain_table_id: number
  version: number
  chain_count: number
  replica_count: number
  description: string
  updated_at: string
}

export interface Fs3Target {
  target_id: string
  chain_id: string
  role: string
  public_state: string
  local_state: string
  node_id: string
  disk_index: number
  used_size: number
  updated_at: string
}

export interface Fs3Pool {
  id: number
  cluster_pk: number
  name: string
  chain_table_id: number
  chain_table_version: number
  replica_count: number
  chain_count: number
  chunk_size: string
  stripe_size: string
  chain_ids: string
  status: string
  description: string
  created_at: string
  updated_at: string
}

export interface Fs3Metric {
  collected_at: string
  node_count: number
  storage_node_count: number
  target_count: number
  chain_count: number
  client_count: number
  total_capacity_bytes: number
  used_capacity_bytes: number
  offline_target_count: number
  unhealthy_chain_count: number
}

export interface Fs3Inspection {
  id: number
  cluster_pk: number
  name: string
  status: 'pass' | 'warning' | 'fail'
  score: number
  total_items: number
  passed_items: number
  warning_items: number
  failed_items: number
  summary: string
  started_at: string
  finished_at: string
  created_by: string
  created_at: string
  items?: Fs3InspectionItem[]
}

export interface Fs3InspectionItem {
  id: number
  category: string
  target: string
  item: string
  status: 'pass' | 'warn' | 'fail'
  message: string
}

export interface Fs3Overview {
  cluster: Fs3Cluster
  summary: Fs3Summary
  nodes: Fs3Node[]
  disks: Fs3Disk[]
  chains: Fs3Chain[]
  chain_tables: Fs3ChainTable[]
  pools: Fs3Pool[]
  metrics: Fs3Metric[]
  inspections: Fs3Inspection[]
  last_synced_at: string
}

const base = '/api/v1/fs3'

export const fs3Api = {
  clusters(params?: Record<string, unknown>) {
    return http.get<PageResult<Fs3Cluster>>(`${base}/clusters`, params)
  },
  cluster(id: number) {
    return http.get<Fs3Cluster>(`${base}/clusters/${id}`)
  },
  createCluster(data: Record<string, unknown>) {
    return http.post<Fs3Cluster>(`${base}/clusters`, data)
  },
  updateCluster(id: number, data: Record<string, unknown>) {
    return http.put<Fs3Cluster>(`${base}/clusters/${id}`, data)
  },
  deleteCluster(id: number) {
    return http.del(`${base}/clusters/${id}`)
  },
  testCluster(id: number) {
    return http.post(`${base}/clusters/${id}/test`)
  },
  syncCluster(id: number) {
    return http.post(`${base}/clusters/${id}/sync`)
  },
  overview(id: number, refresh = false) {
    return http.get<Fs3Overview>(`${base}/clusters/${id}/overview`, refresh ? { refresh: 1 } : {})
  },
  nodes(id: number) {
    return http.get<Fs3Node[]>(`${base}/clusters/${id}/nodes`)
  },
  createNode(id: number, data: Record<string, unknown>) {
    return http.post<Fs3Node>(`${base}/clusters/${id}/nodes`, data)
  },
  updateNode(id: number, nodeId: string, data: Record<string, unknown>) {
    return http.put<Fs3Node>(`${base}/clusters/${id}/nodes/${nodeId}`, data)
  },
  deleteNode(id: number, nodeId: string) {
    return http.del(`${base}/clusters/${id}/nodes/${nodeId}`)
  },
  nodeLifecycle(id: number, nodeId: string, action: 'add' | 'remove', payload?: Record<string, unknown>) {
    return http.post(`${base}/clusters/${id}/nodes/${nodeId}/lifecycle`, { lifecycle_action: action, ...payload })
  },
  disks(id: number) {
    return http.get<Fs3Disk[]>(`${base}/clusters/${id}/disks`)
  },
  createDisk(id: number, data: Record<string, unknown>) {
    return http.post<Fs3Disk>(`${base}/clusters/${id}/disks`, data)
  },
  updateDisk(id: number, nodeId: string, diskIndex: number, data: Record<string, unknown>) {
    return http.put<Fs3Disk>(`${base}/clusters/${id}/disks/${nodeId}/${diskIndex}`, data)
  },
  deleteDisk(id: number, nodeId: string, diskIndex: number) {
    return http.del(`${base}/clusters/${id}/disks/${nodeId}/${diskIndex}`)
  },
  createTarget(id: number, nodeId: string, diskIndex: number) {
    return http.post(`${base}/clusters/${id}/disks/${nodeId}/${diskIndex}/targets`)
  },
  diskLifecycle(id: number, nodeId: string, diskIndex: number, data: Record<string, unknown>) {
    return http.post(`${base}/clusters/${id}/disks/${nodeId}/${diskIndex}/lifecycle`, data)
  },
  chains(id: number) {
    return http.get<Fs3Chain[]>(`${base}/clusters/${id}/chains`)
  },
  chainTables(id: number) {
    return http.get<Fs3ChainTable[]>(`${base}/clusters/${id}/chain-tables`)
  },
  targets(id: number, params?: Record<string, unknown>) {
    return http.get<PageResult<Fs3Target>>(`${base}/clusters/${id}/targets`, { page: 1, size: 500, ...params })
  },
  pools(id: number) {
    return http.get<PageResult<Fs3Pool>>(`${base}/clusters/${id}/pools`, { page: 1, size: 200 })
  },
  createPool(id: number, data: Record<string, unknown>) {
    return http.post<Fs3Pool>(`${base}/clusters/${id}/pools`, data)
  },
  updatePool(poolId: number, data: Record<string, unknown>) {
    return http.put<Fs3Pool>(`${base}/pools/${poolId}`, data)
  },
  deletePool(poolId: number) {
    return http.del(`${base}/pools/${poolId}`)
  },
  destroyPool(poolId: number, confirmName: string) {
    return http.post(`${base}/pools/${poolId}/destroy`, { confirm_name: confirmName })
  },
  metrics(id: number) {
    return http.get<Fs3Metric[]>(`${base}/clusters/${id}/metrics`)
  },
  audits(id: number) {
    return http.get(`${base}/clusters/${id}/audits`)
  },
  inspections(id: number, params?: Record<string, unknown>) {
    return http.get<PageResult<Fs3Inspection>>(`${base}/clusters/${id}/inspections`, { page: 1, size: 50, ...params })
  },
  inspection(id: number) {
    return http.get<Fs3Inspection>(`${base}/inspections/${id}`)
  },
  runInspection(id: number, name?: string) {
    return http.post<Fs3Inspection>(`${base}/clusters/${id}/inspections`, { name })
  },
  nodeAction(id: number, nodeId: string, action: string, payload = '') {
    return http.post(`${base}/clusters/${id}/nodes/${nodeId}/action`, { action, payload })
  },
  targetAction(id: number, targetId: string, action: string, force = false) {
    return http.post(`${base}/clusters/${id}/targets/${targetId}/action`, { action, force })
  },

  // K8s 集群选择 / 安装 / 纳管
  k8sClusters(params?: Record<string, unknown>) {
    return http.get<PageResult<Fs3K8sCluster>>(`${base}/k8s-clusters`, params)
  },
  detect3FS(k8sId: number, namespace = '3fs') {
    return http.post<Fs3DetectResult>(`${base}/k8s-clusters/${k8sId}/detect`, { namespace })
  },
  onboard3FS(k8sId: number, data: Record<string, unknown>) {
    return http.post<Fs3Cluster>(`${base}/k8s-clusters/${k8sId}/onboard`, data)
  },
  installPlan(k8sId: number, data: Record<string, unknown>) {
    return http.post<Fs3InstallPlan>(`${base}/k8s-clusters/${k8sId}/install-plan`, data)
  },
  install3FS(k8sId: number, data: Record<string, unknown>) {
    return http.post<Fs3InstallJob>(`${base}/k8s-clusters/${k8sId}/install`, data)
  },
  installJobs(k8sId: number, params?: Record<string, unknown>) {
    return http.get<PageResult<Fs3InstallJob>>(`${base}/install-jobs`, { k8s_cluster_id: k8sId, ...params })
  },
  installJob(id: number) {
    return http.get<Fs3InstallJob>(`${base}/install-jobs/${id}`)
  },
  linkK8s(fs3Id: number, k8sId: number) {
    return http.post<Fs3Cluster>(`${base}/clusters/${fs3Id}/link-k8s/${k8sId}`, {})
  },
}

export function fmtBytes(n: number): string {
  if (!n || n < 0) return '0 B'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i === 0 ? 0 : 2)} ${units[i]}`
}
