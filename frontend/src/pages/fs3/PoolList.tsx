import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Row, Col, Select, Space, Table, Tag, message } from 'antd'
import { DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined, ThunderboltOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, type Fs3ChainTable, type Fs3Pool } from '../../api/fs3'
import { ClusterSelect, useFs3Cluster } from './common'

export default function Fs3PoolList() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [pools, setPools] = useState<Fs3Pool[]>([])
  const [tables, setTables] = useState<Fs3ChainTable[]>([])
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Fs3Pool | null>(null)
  const [destroying, setDestroying] = useState<Fs3Pool | null>(null)
  const [form] = Form.useForm()
  const [destroyForm] = Form.useForm()
  const [messageApi, holder] = message.useMessage()

  const load = useCallback(async () => {
    if (!clusterId) return
    setBusy(true)
    try {
      const [p, t] = await Promise.all([fs3Api.pools(clusterId), fs3Api.chainTables(clusterId)])
      setPools(p.list)
      setTables(t)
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
      messageApi.success('存储池与链式表已同步')
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setSyncing(false)
    }
  }

  const openCreate = (table?: Fs3ChainTable) => {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({
      replica_count: table?.replica_count || 1,
      chain_table_id: table?.chain_table_id,
      chain_table_version: table?.version,
      chain_count: table?.chain_count,
    })
    setOpen(true)
  }

  const openEdit = (row: Fs3Pool) => {
    setEditing(row)
    form.resetFields()
    form.setFieldsValue(row)
    setOpen(true)
  }

  const submit = async () => {
    if (!clusterId) return
    const values = await form.validateFields()
    try {
      if (editing) await fs3Api.updatePool(editing.id, values)
      else await fs3Api.createPool(clusterId, values)
      messageApi.success(editing ? '存储池已更新' : '存储池已创建')
      setOpen(false)
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const remove = async (row: Fs3Pool) => {
    try {
      await fs3Api.deletePool(row.id)
      messageApi.success('已删除')
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const openDestroy = (row: Fs3Pool) => {
    setDestroying(row)
    destroyForm.resetFields()
  }

  const submitDestroy = async () => {
    if (!destroying) return
    const values = await destroyForm.validateFields()
    try {
      await fs3Api.destroyPool(destroying.id, values.confirm_name)
      messageApi.success('存储池数据已销毁并删除元数据')
      setDestroying(null)
      await load()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const poolColumns: ColumnsType<Fs3Pool> = [
    { title: '存储池', dataIndex: 'name', width: 160 },
    { title: '链式表', dataIndex: 'chain_table_id', width: 100, render: (v: number, r) => v ? `#${v} v${r.chain_table_version}` : '-' },
    { title: '副本数', dataIndex: 'replica_count', width: 80 },
    { title: '链数', dataIndex: 'chain_count', width: 80 },
    { title: 'Chunk Size', dataIndex: 'chunk_size', width: 110, render: (v: string) => v || '-' },
    { title: 'Stripe Size', dataIndex: 'stripe_size', width: 110, render: (v: string) => v || '-' },
    { title: '状态', dataIndex: 'status', width: 90, render: (v: string) => <Tag color={v === 'active' ? 'green' : 'default'}>{v}</Tag> },
    { title: '描述', dataIndex: 'description', ellipsis: true },
    { title: '创建时间', dataIndex: 'created_at', width: 170 },
    {
      title: '操作', width: 220, fixed: 'right',
      render: (_, r) => (
        <Space>
          <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(r)}>编辑</Button>
          <Button size="small" danger icon={<ThunderboltOutlined />} onClick={() => openDestroy(r)}>销毁</Button>
          <Popconfirm title={`确认仅删除存储池 ${r.name} 的元数据？`} onConfirm={() => remove(r)}>
            <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  const tableColumns: ColumnsType<Fs3ChainTable> = [
    { title: '链式表 ID', dataIndex: 'chain_table_id', width: 110 },
    { title: '版本', dataIndex: 'version', width: 70 },
    { title: '链数', dataIndex: 'chain_count', width: 80 },
    { title: '副本数', dataIndex: 'replica_count', width: 80 },
    { title: '描述', dataIndex: 'description' },
    { title: '更新时间', dataIndex: 'updated_at', width: 170 },
    { title: '操作', width: 130, render: (_, r) => <Button size="small" icon={<PlusOutlined />} onClick={() => openCreate(r)}>登记为存储池</Button> },
  ]

  return (
    <Card
      title="3FS 存储池"
      extra={<ClusterSelect clusters={clusters} value={clusterId} onChange={setClusterId} onSync={sync} syncing={syncing} />}
    >
      {holder}
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load} loading={busy}>刷新</Button>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => openCreate()}>新增存储池</Button>
      </Space>
      <Row gutter={[16, 16]}>
        <Col span={24}>
          <Card size="small" title="已纳管存储池" type="inner">
            <Table rowKey="id" columns={poolColumns} dataSource={pools} loading={loading || busy} scroll={{ x: 1300 }} pagination={{ pageSize: 10 }} />
          </Card>
        </Col>
        <Col span={24}>
          <Card size="small" title="3FS 链式表（实时快照）" type="inner">
            <Table rowKey={(r) => `${r.chain_table_id}-${r.version}`} columns={tableColumns} dataSource={tables} loading={busy} scroll={{ x: 900 }} pagination={false} />
          </Card>
        </Col>
      </Row>
      <Modal
        title={`销毁存储池 · ${destroying?.name || ''}`}
        open={!!destroying}
        onCancel={() => setDestroying(null)}
        onOk={submitDestroy}
        okText="确认销毁"
        okButtonProps={{ danger: true }}
        width={560}
        destroyOnClose
      >
        <p>销毁会先清理 chain table（必须配置 <code>FS3_DROP_CHAIN_TABLE_CMD</code>，否则拒绝销毁），再删除平台元数据。若其他存储池仍引用同一 chain table 将被拒绝；仅删除登记请使用「删除」。</p>
        <p>请输入存储池名称 <strong>{destroying?.name}</strong> 以确认：</p>
        <Form form={destroyForm} layout="vertical">
          <Form.Item
            name="confirm_name"
            label="存储池名称"
            rules={[
              { required: true, message: '请输入存储池名称' },
              {
                validator: (_, value) => value === destroying?.name
                  ? Promise.resolve()
                  : Promise.reject(new Error('名称不匹配，操作未执行')),
              },
            ]}
          >
            <Input placeholder={destroying?.name} />
          </Form.Item>
        </Form>
      </Modal>
      <Modal title={editing ? `编辑存储池 · ${editing.name}` : '新增存储池'} open={open} onCancel={() => setOpen(false)} onOk={submit} width={680} destroyOnClose>
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="存储池名称" rules={[{ required: true, message: '请输入存储池名称' }]}><Input placeholder="如：stage-pool / cold-pool" /></Form.Item>
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="chain_table_id" label="绑定链式表 ID">
                <Select
                  allowClear
                  placeholder="选择 3FS 链式表"
                  options={tables.map((t) => ({ value: t.chain_table_id, label: `#${t.chain_table_id} v${t.version} · ${t.chain_count} 链 / ${t.replica_count} 副本` }))}
                  onChange={(v) => {
                    const t = tables.find((x) => x.chain_table_id === v)
                    if (t) form.setFieldsValue({ chain_table_version: t.version, replica_count: t.replica_count, chain_count: t.chain_count })
                  }}
                />
              </Form.Item>
            </Col>
            <Col span={6}><Form.Item name="chain_table_version" label="链式表版本"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
            <Col span={6}><Form.Item name="replica_count" label="副本数"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item></Col>
          </Row>
          <Row gutter={16}>
            <Col span={8}><Form.Item name="chain_count" label="链数量"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item></Col>
            <Col span={8}><Form.Item name="chunk_size" label="Chunk Size"><Input placeholder="如 1MB" /></Form.Item></Col>
            <Col span={8}><Form.Item name="stripe_size" label="Stripe Size"><Input placeholder="如 64KB" /></Form.Item></Col>
          </Row>
          <Form.Item name="chain_ids" label="绑定链 ID（逗号分隔，可选）"><Input placeholder="900100001,900100002" /></Form.Item>
          <Form.Item name="status" label="状态" initialValue="active">
            <Select options={[{ value: 'active', label: 'active' }, { value: 'disabled', label: 'disabled' }]} />
          </Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={3} /></Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
