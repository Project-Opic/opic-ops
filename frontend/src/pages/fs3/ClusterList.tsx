import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Form, Input, Modal, Popconfirm, Space, Table, Tag, message } from 'antd'
import { ApiOutlined, DeleteOutlined, EditOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, type Fs3Cluster } from '../../api/fs3'
import { HealthTag } from './common'

export default function Fs3ClusterList() {
  const [rows, setRows] = useState<Fs3Cluster[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Fs3Cluster | null>(null)
  const [running, setRunning] = useState<string>('')
  const [form] = Form.useForm()
  const [messageApi, holder] = message.useMessage()

  const reload = useCallback(async () => {
    setLoading(true)
    try {
      const r = await fs3Api.clusters({ page: 1, size: 200 })
      setRows(r.list)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void reload()
  }, [reload])

  const openEdit = (row?: Fs3Cluster) => {
    setEditing(row || null)
    form.resetFields()
    if (row) {
      form.setFieldsValue({
        name: row.name,
        cluster_id: row.cluster_id,
        namespace: row.namespace,
        admin_pod: row.admin_pod,
        admin_config: row.admin_config,
        mgmtd_address: row.mgmtd_address,
        kubeconfig_path: row.kubeconfig_path,
        remark: row.remark,
      })
    } else {
      form.setFieldsValue({ cluster_id: 'containerized', namespace: '3fs', admin_pod: 'admin-cli-3fs', admin_config: '/etc/3fs/admin_cli.toml', kubeconfig_path: '/run/3fs/kubeconfig' })
    }
    setOpen(true)
  }

  const submit = async () => {
    const values = await form.validateFields()
    try {
      if (editing) await fs3Api.updateCluster(editing.id, values)
      else await fs3Api.createCluster(values)
      messageApi.success(editing ? '集群已更新' : '集群已纳管')
      setOpen(false)
      void reload()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const runAction = async (key: string, row: Fs3Cluster) => {
    setRunning(`${key}-${row.id}`)
    try {
      if (key === 'test') {
        const r: any = await fs3Api.testCluster(row.id)
        messageApi.success(r?.message || '连接检测通过')
      } else if (key === 'sync') {
        await fs3Api.syncCluster(row.id)
        messageApi.success('同步完成')
      } else if (key === 'delete') {
        await fs3Api.deleteCluster(row.id)
        messageApi.success('已删除')
      }
      await reload()
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setRunning('')
    }
  }

  const columns: ColumnsType<Fs3Cluster> = [
    { title: '名称', dataIndex: 'name', width: 140 },
    { title: '集群 ID', dataIndex: 'cluster_id', width: 120 },
    { title: '命名空间', dataIndex: 'namespace', width: 90 },
    { title: 'admin-cli Pod', dataIndex: 'admin_pod', width: 150 },
    { title: 'Mgmtd', dataIndex: 'mgmtd_address', width: 210, ellipsis: true },
    { title: '状态', dataIndex: 'status', width: 100, render: (v: string) => <HealthTag status={v} /> },
    { title: '节点', dataIndex: 'node_count', width: 70 },
    { title: '存储', dataIndex: 'storage_node_count', width: 70 },
    { title: '目标', dataIndex: 'target_count', width: 70 },
    { title: '链', dataIndex: 'chain_count', width: 70 },
    { title: '最后同步', dataIndex: 'last_synced_at', width: 170, render: (v: string) => v || <Tag>未同步</Tag> },
    {
      title: '操作',
      width: 280,
      fixed: 'right',
      render: (_, row) => (
        <Space>
          <Button size="small" icon={<ApiOutlined />} loading={running === `test-${row.id}`} onClick={() => runAction('test', row)}>检测</Button>
          <Button size="small" icon={<ReloadOutlined />} loading={running === `sync-${row.id}`} onClick={() => runAction('sync', row)}>同步</Button>
          <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(row)}>编辑</Button>
          <Popconfirm title={`确认删除 ${row.name}？`} onConfirm={() => runAction('delete', row)}>
            <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  return (
    <Card
      title="3FS 集群接入"
      extra={<Space><Button icon={<ReloadOutlined />} onClick={reload} loading={loading}>刷新</Button><Button type="primary" icon={<PlusOutlined />} onClick={() => openEdit()}>纳管集群</Button></Space>}
    >
      {holder}
      <Table rowKey="id" columns={columns} dataSource={rows} loading={loading} scroll={{ x: 1500 }} pagination={{ pageSize: 10 }} />
      <Modal title={editing ? `编辑集群 · ${editing.name}` : '纳管 3FS 集群'} open={open} onCancel={() => setOpen(false)} onOk={submit} width={720} destroyOnClose>
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="集群名称" rules={[{ required: true, message: '请输入集群名称' }]}><Input placeholder="ali3fs" /></Form.Item>
          <Space style={{ width: '100%' }} size={16}>
            <Form.Item name="cluster_id" label="3FS Cluster ID" style={{ width: 220 }}><Input placeholder="containerized" /></Form.Item>
            <Form.Item name="namespace" label="Kubernetes 命名空间" style={{ width: 220 }}><Input placeholder="3fs" /></Form.Item>
          </Space>
          <Space style={{ width: '100%' }} size={16}>
            <Form.Item name="admin_pod" label="admin-cli Pod" style={{ width: 220 }}><Input /></Form.Item>
            <Form.Item name="admin_config" label="admin_cli 配置" style={{ width: 420 }}><Input /></Form.Item>
          </Space>
          <Form.Item name="mgmtd_address" label="Mgmtd 地址"><Input placeholder="RDMA://mgmtd-3fs:8000" /></Form.Item>
          <Form.Item name="kubeconfig_path" label="KubeConfig 挂载路径"><Input placeholder="/run/3fs/kubeconfig" /></Form.Item>
          <Form.Item name="kubeconfig" label="KubeConfig 内容（上传后加密存储；留空表示不修改）">
            <Input.TextArea rows={5} placeholder="apiVersion: v1 ..." />
          </Form.Item>
          <Form.Item name="remark" label="备注"><Input.TextArea rows={2} /></Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
