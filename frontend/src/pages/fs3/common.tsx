import { useEffect, useState } from 'react'
import { Button, Select, Space, Tag, Tooltip } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { fs3Api, type Fs3Cluster } from '../../api/fs3'

/** 加载 3FS 集群列表，并维护当前选中集群（默认第一个）。 */
export function useFs3Cluster() {
  const [clusters, setClusters] = useState<Fs3Cluster[]>([])
  const [clusterId, setClusterId] = useState<number | undefined>(undefined)
  const [loading, setLoading] = useState(false)
  useEffect(() => {
    let alive = true
    setLoading(true)
    fs3Api
      .clusters({ page: 1, size: 200 })
      .then((r) => {
        if (!alive) return
        setClusters(r.list)
        setClusterId((prev) => (prev && r.list.some((c) => c.id === prev) ? prev : r.list[0]?.id))
      })
      .catch(() => undefined)
      .finally(() => alive && setLoading(false))
    return () => {
      alive = false
    }
  }, [])
  const cluster = clusters.find((c) => c.id === clusterId)
  return { clusters, clusterId, setClusterId, cluster, loading, reload: () => fs3Api.clusters({ page: 1, size: 200 }).then((r) => setClusters(r.list)) }
}

export function ClusterSelect(props: {
  clusters: Fs3Cluster[]
  value?: number
  onChange: (id: number) => void
  onSync?: () => void
  syncing?: boolean
}) {
  return (
    <Space wrap>
      <span style={{ color: '#8c8c8c' }}>当前集群</span>
      <Select
        style={{ minWidth: 260 }}
        value={props.value}
        onChange={props.onChange}
        options={props.clusters.map((c) => ({
          value: c.id,
          label: `${c.name} · ${c.namespace} (${c.status || 'unknown'})`,
        }))}
        placeholder="请选择 3FS 集群"
      />
      {props.onSync ? (
        <Button icon={<ReloadOutlined />} loading={props.syncing} onClick={props.onSync}>
          同步实时状态
        </Button>
      ) : null}
    </Space>
  )
}

const healthColor: Record<string, string> = {
  healthy: 'green',
  warning: 'orange',
  danger: 'red',
  unknown: 'default',
  available: 'green',
  unavailable: 'red',
  configured: 'blue',
  pass: 'green',
  warn: 'orange',
  fail: 'red',
  running: 'blue',
}

export function HealthTag(props: { status?: string; text?: string }) {
  const s = props.status || 'unknown'
  return <Tag color={healthColor[s] || 'default'}>{props.text || s}</Tag>
}

const nodeTypeColor: Record<string, string> = {
  MGMTD: 'purple',
  META: 'blue',
  STORAGE: 'cyan',
}

export function NodeTypeTag({ type }: { type: string }) {
  return <Tag color={nodeTypeColor[type] || 'default'}>{type || '-'}</Tag>
}

export function TargetStateTag({ publicState, localState }: { publicState: string; localState: string }) {
  const ok = publicState === 'SERVING' && localState === 'UPTODATE'
  return (
    <Tooltip title={`public=${publicState} local=${localState}`}>
      <Tag color={ok ? 'green' : 'red'}>{ok ? 'SERVING' : `${publicState}/${localState}`}</Tag>
    </Tooltip>
  )
}

export function usageColor(pct: number): string {
  if (pct >= 95) return '#cf1322'
  if (pct >= 85) return '#d46b08'
  return '#1677ff'
}
