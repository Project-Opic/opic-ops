import { useCallback, useEffect, useMemo, useState } from 'react'
import { Alert, Button, Card, Drawer, Form, Input, InputNumber, Modal, Popconfirm, Progress, Row, Col, Select, Space, Statistic, Table, Tag, message } from 'antd'
import { CloudDownloadOutlined, DeleteOutlined, EditOutlined, PlusCircleOutlined, PlusOutlined, ReloadOutlined, ThunderboltOutlined, ToolOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, fmtBytes, type Fs3Disk, type Fs3Target } from '../../api/fs3'
import { ClusterSelect, TargetStateTag, usageColor, useFs3Cluster } from './common'

const emptyDisk: Partial<Fs3Disk> = {
  node_id: '',
  disk_index: 0,
  mount_path: '/mnt/data0',
  device: '',
  filesystem: 'ext4',
  capacity_bytes: 0,
  used_bytes: 0,
  available_bytes: 0,
  usage_pct: 0,
  status: 'healthy',
  target_count: 0,
  serving_count: 0,
}

export default function Fs3DiskList() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [disks, setDisks] = useState<Fs3Disk[]>([])
  const [targets, setTargets] = useState<Fs3Target[]>([])
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [open, setOpen] = useState(false)
  const [drawer, setDrawer] = useState<{ node: string; disk: number } | null>(null)
  const [editing, setEditing] = useState<Fs3Disk | null>(null)
  const [lifecycleDisk, setLifecycleDisk] = useState<Fs3Disk | null>(null)
  const [lifecycleOpen, setLifecycleOpen] = useState(false)
  const [form] = Form.useForm()
  const [lifecycleForm] = Form.useForm()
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

  const createTarget = async () => {
    if (!clusterId || !drawer) return
    try {
      await fs3Api.createTarget(clusterId, drawer.node, drawer.disk)
      messageApi.success('目标创建指令已下发')
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const openCreate = () => {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue(emptyDisk)
    setOpen(true)
  }

  const openEdit = (row: Fs3Disk) => {
    setEditing(row)
    form.resetFields()
    form.setFieldsValue({ ...row })
    setOpen(true)
  }

  const submit = async () => {
    if (!clusterId) return
    const values = await form.validateFields()
    try {
      if (editing) {
        await fs3Api.updateDisk(clusterId, editing.node_id, editing.disk_index, values)
        messageApi.success('磁盘已更新')
      } else {
        await fs3Api.createDisk(clusterId, values)
        messageApi.success('磁盘已创建')
      }
      setOpen(false)
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const remove = async (row: Fs3Disk) => {
    if (!clusterId) return
    try {
      await fs3Api.deleteDisk(clusterId, row.node_id, row.disk_index)
      messageApi.success('磁盘已删除')
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const openDiskLifecycle = (row: Fs3Disk) => {
    setLifecycleDisk(row)
    lifecycleForm.resetFields()
    lifecycleForm.setFieldsValue({
      device: row.device,
      filesystem: row.filesystem || 'ext4',
      mount_path: row.mount_path || `/mnt/data${row.disk_index}`,
      confirm_device: undefined,
    })
    setLifecycleOpen(true)
  }

  const submitDiskLifecycle = async () => {
    if (!clusterId || !lifecycleDisk) return
    const values = await lifecycleForm.validateFields()
    try {
      await fs3Api.diskLifecycle(clusterId, lifecycleDisk.node_id, lifecycleDisk.disk_index, values)
      messageApi.success('磁盘格式化并创建目标指令已下发')
      setLifecycleOpen(false)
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
    { title: '文件系统', dataIndex: 'filesystem', width: 100 },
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
      title: '维护', width: 300, fixed: 'right',
      render: (_, r) => (
        <Space>
          <Button size="small" icon={<ToolOutlined />} onClick={() => setDrawer({ node: r.node_id, disk: r.disk_index })}>目标</Button>
          <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(r)}>编辑</Button>
          <Button size="small" danger icon={<ThunderboltOutlined />} onClick={() => openDiskLifecycle(r)}>格式化并建目标</Button>
          <Popconfirm title={`确认删除 ${r.node_id}/disk${r.disk_index} 的元数据？`} onConfirm={() => remove(r)}>
            <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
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
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增磁盘</Button>
      </Space>
      <Table rowKey={(r) => `${r.node_id}-${r.disk_index}`} columns={columns} dataSource={disks} loading={loading || busy} scroll={{ x: 1500 }} pagination={{ pageSize: 20 }} />
      <Drawer
        title={`目标维护 · ${drawer?.node || ''} / disk${drawer?.disk ?? ''}`}
        open={!!drawer}
        width={900}
        onClose={() => setDrawer(null)}
        extra={
          <Popconfirm title={`确认在 ${drawer?.node || ''}/disk${drawer?.disk ?? ''} 上创建新目标？`} onConfirm={createTarget}>
            <Button type="primary" icon={<PlusCircleOutlined />}>创建目标</Button>
          </Popconfirm>
        }
      >
        <Table rowKey="target_id" columns={targetColumns} dataSource={drawerTargets} pagination={{ pageSize: 20 }} scroll={{ x: 900 }} />
      </Drawer>
      <Modal title={editing ? `编辑磁盘 · ${editing.node_id}/disk${editing.disk_index}` : '新增磁盘'} open={open} onCancel={() => setOpen(false)} onOk={submit} width={680} destroyOnClose>
        <Form form={form} layout="vertical">
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="node_id" label="所属节点 ID" rules={[{ required: true, message: '请输入节点 ID' }]}>
                <Input disabled={!!editing} placeholder="如 10000" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="disk_index" label="磁盘索引" rules={[{ required: true }]} initialValue={0}>
                <InputNumber min={0} style={{ width: '100%' }} disabled={!!editing} />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="mount_path" label="挂载点" rules={[{ required: true }]} initialValue="/mnt/data0"><Input /></Form.Item></Col>
            <Col span={12}><Form.Item name="device" label="设备" rules={[{ required: true }]}><Input placeholder="如 /dev/nvme2n1" /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="filesystem" label="文件系统" initialValue="ext4"><Input /></Form.Item></Col>
            <Col span={12}>
              <Form.Item name="status" label="状态" initialValue="healthy">
                <Select options={[{ value: 'healthy', label: 'healthy' }, { value: 'warning', label: 'warning' }, { value: 'critical', label: 'critical' }, { value: 'unknown', label: 'unknown' }]} />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="capacity_bytes" label="容量（字节）" rules={[{ required: true }]} initialValue={0}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
            <Col span={8}><Form.Item name="used_bytes" label="已用（字节）" initialValue={0}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
            <Col span={8}><Form.Item name="available_bytes" label="可用（字节）" initialValue={0}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="usage_pct" label="使用率（%）" initialValue={0}><InputNumber min={0} max={100} style={{ width: '100%' }} /></Form.Item></Col>
            <Col span={8}><Form.Item name="target_count" label="目标数" initialValue={0}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
            <Col span={8}><Form.Item name="serving_count" label="在线目标数" initialValue={0}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
          </Row>
        </Form>
      </Modal>
      <Modal
        title={`格式化磁盘并创建目标 · ${lifecycleDisk?.node_id || ''}/disk${lifecycleDisk?.disk_index ?? ''}`}
        open={lifecycleOpen}
        onCancel={() => setLifecycleOpen(false)}
        onOk={submitDiskLifecycle}
        width={680}
        destroyOnClose
      >
        <Alert message="高危操作" description="该操作会在 storage Pod 内执行 mkfs 与 mount，然后调用 admin_cli create-targets。请确认设备路径正确且数据已备份。" type="error" showIcon style={{ marginBottom: 16 }} />
        <Form form={lifecycleForm} layout="vertical">
          <Form.Item name="device" label="设备路径" rules={[{ required: true }]}><Input placeholder="如 /dev/nvme2n1" /></Form.Item>
          <Form.Item
            name="confirm_device"
            label="再次输入设备路径以确认格式化"
            rules={[
              { required: true, message: '请输入设备路径' },
              {
                validator: (_, value) => value === lifecycleForm.getFieldValue('device')
                  ? Promise.resolve()
                  : Promise.reject(new Error('设备路径不匹配，操作未执行')),
              },
            ]}
          >
            <Input placeholder="如 /dev/nvme2n1" />
          </Form.Item>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="filesystem" label="文件系统" initialValue="ext4"><Input /></Form.Item></Col>
            <Col span={12}><Form.Item name="mount_path" label="挂载点" rules={[{ required: true }]}><Input placeholder="如 /mnt/data0" /></Form.Item></Col>
          </Row>
        </Form>
      </Modal>
    </Card>
  )
}
