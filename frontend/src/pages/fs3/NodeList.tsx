import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Form, Input, Modal, Popconfirm, Space, Table, Tag, message } from 'antd'
import { EditOutlined, ReloadOutlined, UserAddOutlined, UserDeleteOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, type Fs3Node } from '../../api/fs3'
import { ClusterSelect, HealthTag, NodeTypeTag, useFs3Cluster } from './common'

export default function Fs3NodeList() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [rows, setRows] = useState<Fs3Node[]>([])
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [editing, setEditing] = useState<Fs3Node | null>(null)
  const [form] = Form.useForm()
  const [messageApi, holder] = message.useMessage()

  const load = useCallback(async () => {
    if (!clusterId) return
    setBusy(true)
    try {
      setRows(await fs3Api.nodes(clusterId))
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
      messageApi.success('节点状态已同步')
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setSyncing(false)
    }
  }

  const action = async (row: Fs3Node, key: string, payload = '') => {
    if (!clusterId) return
    try {
      await fs3Api.nodeAction(clusterId, row.node_id, key, payload)
      messageApi.success('操作成功')
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const saveTags = async () => {
    if (!editing) return
    const values = await form.validateFields()
    await action(editing, 'tags', values.tags || '')
    setEditing(null)
  }

  const columns: ColumnsType<Fs3Node> = [
    { title: '节点 ID', dataIndex: 'node_id', width: 100 },
    { title: '类型', dataIndex: 'node_type', width: 100, render: (v: string) => <NodeTypeTag type={v} /> },
    { title: '状态', dataIndex: 'status', width: 180, render: (v: string) => <HealthTag status={/PRIMARY|CONNECTED/.test(v) ? 'healthy' : 'warning'} text={v} /> },
    { title: '主机名 / Pod', dataIndex: 'hostname', width: 180 },
    { title: '标签', dataIndex: 'tags', width: 160, render: (v: string) => v || '-' },
    { title: '最后心跳', dataIndex: 'last_heartbeat', width: 170 },
    { title: '配置版本', dataIndex: 'config_version', width: 130 },
    { title: 'Release', dataIndex: 'release_version', width: 200, ellipsis: true },
    {
      title: '维护',
      width: 260,
      fixed: 'right',
      render: (_, row) => (
        <Space>
          <Button size="small" icon={<EditOutlined />} onClick={() => { setEditing(row); form.setFieldsValue({ tags: row.tags }) }}>标签</Button>
          <Popconfirm title={`确认注销节点 ${row.node_id}？`} onConfirm={() => action(row, 'unregister')}>
            <Button size="small" danger icon={<UserDeleteOutlined />}>注销</Button>
          </Popconfirm>
          <Popconfirm title={`确认重新注册节点 ${row.node_id}？`} onConfirm={() => action(row, 'register')}>
            <Button size="small" icon={<UserAddOutlined />}>注册</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  return (
    <Card
      title="3FS 节点管理"
      extra={<ClusterSelect clusters={clusters} value={clusterId} onChange={setClusterId} onSync={sync} syncing={syncing} />}
    >
      {holder}
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load} loading={busy}>刷新</Button>
        <Tag color="purple">MGMTD</Tag><Tag color="blue">META</Tag><Tag color="cyan">STORAGE</Tag>
      </Space>
      <Table rowKey="node_id" columns={columns} dataSource={rows} loading={loading || busy} scroll={{ x: 1400 }} pagination={{ pageSize: 20 }} />
      <Modal title={`编辑节点标签 · ${editing?.node_id || ''}`} open={!!editing} onCancel={() => setEditing(null)} onOk={saveTags} destroyOnClose>
        <Form form={form} layout="vertical">
          <Form.Item name="tags" label="标签（逗号分隔，留空表示清空）"><Input placeholder="ssd,zone-a" /></Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
