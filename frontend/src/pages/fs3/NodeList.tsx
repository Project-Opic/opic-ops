import { useCallback, useEffect, useState } from 'react'
import { Alert, Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Row, Col, Select, Space, Table, Tag, message } from 'antd'
import { DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined, ThunderboltOutlined, UserAddOutlined, UserDeleteOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, type Fs3Node } from '../../api/fs3'
import { ClusterSelect, HealthTag, NodeTypeTag, useFs3Cluster } from './common'

const NODE_TYPES = [
  { value: 'MGMTD', label: 'MGMTD' },
  { value: 'META', label: 'META' },
  { value: 'STORAGE', label: 'STORAGE' },
  { value: 'CLIENT', label: 'CLIENT' },
]

const emptyNode: Partial<Fs3Node> = {
  node_id: '',
  node_type: 'STORAGE',
  status: 'REGISTERED',
  hostname: '',
  pid: '',
  tags: '',
  config_version: '',
  release_version: '',
  registered: true,
}

export default function Fs3NodeList() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [rows, setRows] = useState<Fs3Node[]>([])
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Fs3Node | null>(null)
  const [lifecycleOpen, setLifecycleOpen] = useState(false)
  const [lifecycleNode, setLifecycleNode] = useState<Fs3Node | null>(null)
  const [lifecycleAction, setLifecycleAction] = useState<'add' | 'remove'>('add')
  const [form] = Form.useForm()
  const [lifecycleForm] = Form.useForm()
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

  const openCreate = () => {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue(emptyNode)
    setOpen(true)
  }

  const openEdit = (row: Fs3Node) => {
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
        await fs3Api.updateNode(clusterId, editing.node_id, values)
        messageApi.success('节点已更新')
      } else {
        await fs3Api.createNode(clusterId, values)
        messageApi.success('节点已创建')
      }
      setOpen(false)
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const remove = async (row: Fs3Node) => {
    if (!clusterId) return
    try {
      await fs3Api.deleteNode(clusterId, row.node_id)
      messageApi.success('节点已删除')
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const openLifecycle = (row: Fs3Node | null, action: 'add' | 'remove') => {
    setLifecycleNode(row)
    setLifecycleAction(action)
    lifecycleForm.resetFields()
    if (action === 'add') {
      lifecycleForm.setFieldsValue({ node_type: 'STORAGE', machine_id: undefined, remove_from_k8s: true })
    } else if (row) {
      lifecycleForm.setFieldsValue({ remove_from_k8s: true, confirm_node_id: undefined })
    }
    setLifecycleOpen(true)
  }

  const submitLifecycle = async () => {
    if (!clusterId) return
    const values = await lifecycleForm.validateFields()
    try {
      const targetNodeId = lifecycleAction === 'add' ? values.node_id : lifecycleNode?.node_id
      if (!targetNodeId) return
      const res = await fs3Api.nodeLifecycle(clusterId, targetNodeId, lifecycleAction, values)
      messageApi.success(lifecycleAction === 'add' ? '节点加入指令已下发' : '节点销毁指令已下发')
      setLifecycleOpen(false)
      await load()
      if (res.k8s_deployment_id) {
        messageApi.info(`K8s 扩容任务已创建：#${res.k8s_deployment_id}`)
      }
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const columns: ColumnsType<Fs3Node> = [
    { title: '节点 ID', dataIndex: 'node_id', width: 100 },
    { title: '类型', dataIndex: 'node_type', width: 100, render: (v: string) => <NodeTypeTag type={v} /> },
    { title: '状态', dataIndex: 'status', width: 180, render: (v: string) => <HealthTag status={/PRIMARY|CONNECTED|REGISTERED/.test(v) ? 'healthy' : 'warning'} text={v} /> },
    { title: '主机名 / Pod', dataIndex: 'hostname', width: 180 },
    { title: '标签', dataIndex: 'tags', width: 160, render: (v: string) => v || '-' },
    { title: '最后心跳', dataIndex: 'last_heartbeat', width: 170 },
    { title: '配置版本', dataIndex: 'config_version', width: 130 },
    { title: 'Release', dataIndex: 'release_version', width: 200, ellipsis: true },
    {
      title: '维护',
      width: 360,
      fixed: 'right',
      render: (_, row) => (
        <Space>
          <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(row)}>编辑</Button>
          <Button size="small" danger icon={<ThunderboltOutlined />} onClick={() => openLifecycle(row, 'remove')}>销毁</Button>
          <Popconfirm title={`确认注销节点 ${row.node_id}？`} onConfirm={() => action(row, 'unregister')}>
            <Button size="small" danger icon={<UserDeleteOutlined />}>注销</Button>
          </Popconfirm>
          <Popconfirm title={`确认重新注册节点 ${row.node_id}？`} onConfirm={() => action(row, 'register')}>
            <Button size="small" icon={<UserAddOutlined />}>注册</Button>
          </Popconfirm>
          <Popconfirm title={`确认删除节点 ${row.node_id} 的元数据？`} onConfirm={() => remove(row)}>
            <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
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
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增节点（元数据）</Button>
        <Button type="primary" danger icon={<ThunderboltOutlined />} onClick={() => openLifecycle(null, 'add')}>加入 3FS（真实）</Button>
        <Tag color="purple">MGMTD</Tag><Tag color="blue">META</Tag><Tag color="cyan">STORAGE</Tag>
      </Space>
      <Table rowKey="node_id" columns={columns} dataSource={rows} loading={loading || busy} scroll={{ x: 1600 }} pagination={{ pageSize: 20 }} />
      <Modal title={editing ? `编辑节点 · ${editing.node_id}` : '新增节点'} open={open} onCancel={() => setOpen(false)} onOk={submit} width={680} destroyOnClose>
        <Form form={form} layout="vertical">
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="node_id" label="节点 ID" rules={[{ required: true, message: '请输入节点 ID' }]}>
                <Input disabled={!!editing} placeholder="如 10000" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="node_type" label="节点类型" rules={[{ required: true }]} initialValue="STORAGE">
                <Select options={NODE_TYPES} />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="status" label="状态" initialValue="REGISTERED"><Input placeholder="如 REGISTERED" /></Form.Item></Col>
            <Col span={12}><Form.Item name="hostname" label="主机名 / Pod"><Input placeholder="如 10000" /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="pid" label="PID"><Input placeholder="进程 ID" /></Form.Item></Col>
            <Col span={12}><Form.Item name="tags" label="标签（逗号分隔）"><Input placeholder="ssd,zone-a" /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={12}><Form.Item name="config_version" label="配置版本"><Input /></Form.Item></Col>
            <Col span={12}><Form.Item name="release_version" label="Release"><Input /></Form.Item></Col>
          </Row>
          <Form.Item name="registered" label="已注册" initialValue={true}>
            <Select options={[{ value: true, label: '是' }, { value: false, label: '否' }]} />
          </Form.Item>
        </Form>
      </Modal>
      <Modal
        title={lifecycleAction === 'add' ? '加入 3FS 节点（真实生命周期）' : `销毁节点 · ${lifecycleNode?.node_id}`}
        open={lifecycleOpen}
        onCancel={() => setLifecycleOpen(false)}
        onOk={submitLifecycle}
        width={680}
        destroyOnClose
      >
        <Form form={lifecycleForm} layout="vertical">
          {lifecycleAction === 'add' && (
            <>
              <Alert message="高风险操作" description="该操作会调用 admin_cli register-node 注册节点，并可选创建 K8s add_worker 扩容任务。请确认节点已就绪。" type="warning" showIcon style={{ marginBottom: 16 }} />
              <Row gutter={16}>
                <Col span={12}>
                  <Form.Item name="node_id" label="节点 ID" rules={[{ required: true }]}>
                    <Input placeholder="如 10000" />
                  </Form.Item>
                </Col>
                <Col span={12}>
                  <Form.Item name="node_type" label="节点类型" rules={[{ required: true }]} initialValue="STORAGE">
                    <Select options={NODE_TYPES} />
                  </Form.Item>
                </Col>
              </Row>
              <Form.Item name="machine_id" label="K8s 机器 ID（可选，填写则创建 add_worker 扩容任务）">
                <InputNumber min={1} style={{ width: '100%' }} placeholder="如 12" />
              </Form.Item>
            </>
          )}
          {lifecycleAction === 'remove' && (
            <>
              <Alert message="高危操作" description="该操作会依次：下线/移除该节点所有 target → unregister-node → 可选从 K8s drain/delete node。数据可能受影响，请谨慎。" type="error" showIcon style={{ marginBottom: 16 }} />
              <Form.Item name="remove_from_k8s" label="同时从 K8s 移除节点" initialValue={true}>
                <Select options={[{ value: true, label: '是（drain + delete node）' }, { value: false, label: '否' }]} />
              </Form.Item>
              <Form.Item
                name="confirm_node_id"
                label={`请输入节点 ID ${lifecycleNode?.node_id || ''} 以确认`}
                rules={[
                  { required: true, message: '请输入节点 ID' },
                  {
                    validator: (_, value) => value === lifecycleNode?.node_id
                      ? Promise.resolve()
                      : Promise.reject(new Error('节点 ID 不匹配，操作未执行')),
                  },
                ]}
              >
                <Input placeholder={lifecycleNode?.node_id} />
              </Form.Item>
            </>
          )}
        </Form>
      </Modal>
    </Card>
  )
}
