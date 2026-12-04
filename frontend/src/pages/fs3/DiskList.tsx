import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, Card, Drawer, Popconfirm, Progress, Row, Col, Space, Statistic, Table, Tag, message } from 'antd'
import { CloudDownloadOutlined, DeleteOutlined, ReloadOutlined, ToolOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, fmtBytes, type Fs3Disk, type Fs3Target } from '../../api/fs3'
import { ClusterSelect, TargetStateTag, usageColor, useFs3Cluster } from './common'

export default function Fs3DiskList() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [disks, setDisks] = useState<Fs3Disk[]>([])
  const [targets, setTargets] = useState<Fs3Target[]>([])
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [drawer, setDrawer] = useState<{ node: string; disk: number } | null>(null)
  const [messageApi, holder] = message.useMessage()

  const load = useCallback(async () => {
    if (!clusterId) return
    setBusy(true)
    try {
      const [d, t] = await Promise.all([fs3Api.disks(clusterId), fs3Api.targets(clusterId)])
      setDisks(d)
      setTargets(t.list)
    } finally {
      setBusy(false)
    }
  }, [clusterId])

  useEffect(() => {
    void load()
  }, [load])

  const sync = async () => {
    if (!clusterId) return
    setSyncing(true)
    try {
      await fs3Api.syncCluster(clusterId)
      await load()
      messageApi.success('磁盘与目标状态已同步')
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setSyncing(false)
    }
  }

  const action = async (target: Fs3Target, key: string) => {
    if (!clusterId) return
    try {
      await fs3Api.targetAction(clusterId, target.target_id, key)
      messageApi.success('操作成功')
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const totalCap = disks.reduce((a, d) => a + Number(d.capacity_bytes || 0), 0)
  const usedCap = disks.reduce((a, d) => a + Number(d.used_bytes || 0), 0)
  const warning = disks.filter((d) => d.status === 'warning').length
  const critical = disks.filter((d) => d.status === 'critical').length

  const columns: ColumnsType<Fs3Disk> = [
    { title: '存储节点', dataIndex: 'node_id', width: 150 },
    { title: '磁盘', dataIndex: 'disk_index', width: 70, render: (v: number) => `disk${v}` },
    { title: '挂载点', dataIndex: 'mount_path', width: 130 },
    { title: '设备', dataIndex: 'device', width: 150 },
    { title: '容量', dataIndex: 'capacity_bytes', width: 110, render: (v: number) => fmtBytes(v) },
    { title: '已用', dataIndex: 'used_bytes', width: 110, render: (v: number) => fmtBytes(v) },
    { title: '可用', dataIndex: 'available_bytes', width: 110, render: (v: number) => fmtBytes(v) },
    {
      title: '使用率', dataIndex: 'usage_pct', width: 180,
      render: (v: number, row) => (
        <Space direction="vertical" size={0} style={{ width: '100%' }}>
          <Progress percent={Number(v || 0)} size="small" strokeColor={usageColor(Number(v || 0))} />
          <Tag color={row.status === 'critical' ? 'red' : row.status === 'warning' ? 'orange' : 'green'}>{row.status}</Tag>
        </Space>
      ),
    },
    { title: '目标 / 在线', width: 110, render: (_, r) => `${r.target_count} / ${r.serving_count}` },
    {
      title: '维护', width: 120, fixed: 'right',
      render: (_, r) => <Button size="small" icon={<ToolOutlined />} onClick={() => setDrawer({ node: r.node_id, disk: r.disk_index })}>目标</Button>,
    },
  ]

  const drawerTargets = useMemo(
    () => targets.filter((t) => t.node_id === drawer?.node && t.disk_index === drawer?.disk),
    [targets, drawer],
  )

  const targetColumns: ColumnsType<Fs3Target> = [
    { title: '目标 ID', dataIndex: 'target_id', width: 130 },
    { title: '链 ID', dataIndex: 'chain_id', width: 110 },
    { title: '角色', dataIndex: 'role', width: 70 },
    { title: '状态', width: 180, render: (_, r) => <TargetStateTag publicState={r.public_state} localState={r.local_state} /> },
    { title: '已用', dataIndex: 'used_size', width: 100, render: (v: number) => fmtBytes(v) },
    {
      title: '维护', width: 260,
      render: (_, r) => (
        <Space>
          <Popconfirm title={`确认下线目标 ${r.target_id}？`} onConfirm={() => action(r, 'offline')}>
            <Button size="small" danger icon={<CloudDownloadOutlined />}>下线</Button>
          </Popconfirm>
          <Popconfirm title={`将在该磁盘重建目标 ${r.target_id}，是否继续？`} onConfirm={() => action(r, 'rebuild')}>
            <Button size="small" icon={<ReloadOutlined />}>重建</Button>
          </Popconfirm>
          <Popconfirm title={`确认移除目标 ${r.target_id}？此操作不可撤销。`} onConfirm={() => action(r, 'remove')}>
            <Button size="small" danger icon={<DeleteOutlined />}>移除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  return (
    <Card
      title="3FS 磁盘管理"
      extra={<ClusterSelect clusters={clusters} value={clusterId} onChange={setClusterId} onSync={sync} syncing={syncing} />}
    >
      {holder}
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} md={6}><Card size="small"><Statistic title="磁盘数" value={disks.length} /></Card></Col>
        <Col xs={12} md={6}><Card size="small"><Statistic title="总容量" value={fmtBytes(totalCap)} /></Card></Col>
        <Col xs={12} md={6}><Card size="small"><Statistic title="已用容量" value={fmtBytes(usedCap)} /></Card></Col>
        <Col xs={12} md={6}><Card size="small"><Statistic title="预警 / 高危" value={`${warning} / ${critical}`} valueStyle={{ color: critical ? '#cf1322' : warning ? '#d46b08' : undefined }} /></Card></Col>
      </Row>
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load} loading={busy}>刷新</Button>
      </Space>
      <Table rowKey={(r) => `${r.node_id}-${r.disk_index}`} columns={columns} dataSource={disks} loading={loading || busy} scroll={{ x: 1300 }} pagination={{ pageSize: 20 }} />
      <Drawer
        title={`目标维护 · ${drawer?.node || ''} / disk${drawer?.disk ?? ''}`}
        open={!!drawer}
        width={900}
        onClose={() => setDrawer(null)}
      >
        <Table rowKey="target_id" columns={targetColumns} dataSource={drawerTargets} pagination={{ pageSize: 20 }} scroll={{ x: 900 }} />
      </Drawer>
    </Card>
  )
}
