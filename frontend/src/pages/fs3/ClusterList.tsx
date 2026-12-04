import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Descriptions, Modal, Space, Table, Tag, message } from 'antd'
import { ApiOutlined, ArrowRightOutlined, CloudServerOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { useNavigate } from 'react-router-dom'
import { fs3Api, type Fs3DetectResult, type Fs3K8sCluster } from '../../api/fs3'

export default function Fs3ClusterList() {
  const navigate = useNavigate()
  const [rows, setRows] = useState<Fs3K8sCluster[]>([])
  const [loading, setLoading] = useState(false)
  const [detecting, setDetecting] = useState<number | null>(null)
  const [detectResult, setDetectResult] = useState<Fs3DetectResult | null>(null)
  const [onboarding, setOnboarding] = useState<number | null>(null)
  const [messageApi, holder] = message.useMessage()

  const reload = useCallback(async () => {
    setLoading(true)
    try {
      const r = await fs3Api.k8sClusters({ page: 1, size: 200 })
      setRows(r.list)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void reload()
  }, [reload])

  const handleDetect = async (row: Fs3K8sCluster) => {
    setDetecting(row.id)
    try {
      const r = await fs3Api.detect3FS(row.id)
      setDetectResult(r)
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setDetecting(null)
    }
  }

  const handleOnboard = async (k8sId: number) => {
    setOnboarding(k8sId)
    try {
      const r = await fs3Api.onboard3FS(k8sId, {})
      messageApi.success(`已纳管 3FS 集群：${r.name}`)
      setDetectResult(null)
      await reload()
      // 跳转到总览
      navigate(`/fs3/dashboard?cluster=${r.id}`)
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setOnboarding(null)
    }
  }

  const statusColor: Record<string, string> = {
    available: 'success',
    configured: 'processing',
    unavailable: 'error',
    deploying: 'warning',
    disabled: 'default',
    unconfigured: 'default',
  }

  const columns: ColumnsType<Fs3K8sCluster> = [
    { title: 'K8s 集群', dataIndex: 'name', width: 160 },
    { title: 'API Server', dataIndex: 'api_server', width: 240, ellipsis: true },
    { title: '状态', dataIndex: 'status', width: 110, render: (v: string, r) => <Tag color={statusColor[v] || 'default'}>{r.status_display || v}</Tag> },
    { title: 'K8s 版本', dataIndex: 'kube_version', width: 130 },
    { title: '节点数', dataIndex: 'node_count', width: 90 },
    {
      title: '3FS 状态',
      width: 140,
      render: (_, r) => {
        if (r.fs3_cluster_id > 0) return <Tag color="success">已纳管</Tag>
        if (r.has_fs3) return <Tag color="warning">有 3FS / 未纳管</Tag>
        return <Tag>未探测</Tag>
      },
    },
    {
      title: '操作',
      width: 260,
      fixed: 'right',
      render: (_, row) => (
        <Space>
          <Button size="small" icon={<ApiOutlined />} loading={detecting === row.id} onClick={() => handleDetect(row)}>探测</Button>
          {row.fs3_cluster_id > 0 ? (
            <Button size="small" type="primary" icon={<ArrowRightOutlined />} onClick={() => navigate(`/fs3/dashboard?cluster=${row.fs3_cluster_id}`)}>进入集群</Button>
          ) : (
            <Button size="small" type="primary" icon={<PlusOutlined />} onClick={() => navigate(`/fs3/install/${row.id}`)}>安装向导</Button>
          )}
        </Space>
      ),
    },
  ]

  return (
    <Card
      title="3FS 存储纳管"
      extra={
        <Space>
          <Button icon={<ReloadOutlined />} onClick={reload} loading={loading}>刷新</Button>
        </Space>
      }
    >
      {holder}
      <Table
        rowKey="id"
        columns={columns}
        dataSource={rows}
        loading={loading}
        scroll={{ x: 1100 }}
        pagination={{ pageSize: 10 }}
      />
      <Modal
        title="3FS 探测结果"
        open={!!detectResult}
        onCancel={() => setDetectResult(null)}
        footer={null}
        width={640}
      >
        {detectResult && (
          <>
            <Descriptions bordered size="small" column={2}>
              <Descriptions.Item label="命名空间">{detectResult.namespace}</Descriptions.Item>
              <Descriptions.Item label="是否已安装">
                {detectResult.installed ? <Tag color="success">已安装</Tag> : <Tag>未安装</Tag>}
              </Descriptions.Item>
              <Descriptions.Item label="命名空间存在">{detectResult.has_namespace ? '是' : '否'}</Descriptions.Item>
              <Descriptions.Item label="Helm release">{detectResult.has_release ? '是' : '否'}</Descriptions.Item>
              <Descriptions.Item label="admin-cli 就绪">{detectResult.admin_running ? '是' : '否'}</Descriptions.Item>
              <Descriptions.Item label="mgmtd svc">{detectResult.has_mgmtd ? '是' : '否'}</Descriptions.Item>
              <Descriptions.Item label="Pod 状态">{detectResult.pod_running}/{detectResult.pod_total} Running</Descriptions.Item>
              <Descriptions.Item label="Mgmtd 地址">{detectResult.mgmtd_address}</Descriptions.Item>
            </Descriptions>
            <div style={{ marginTop: 16 }}>
              <Space>
                {detectResult.installed ? (
                  <Button type="primary" icon={<CloudServerOutlined />} loading={onboarding === detectResult.k8s_cluster_id} onClick={() => handleOnboard(detectResult.k8s_cluster_id)}>
                    纳管 3FS
                  </Button>
                ) : (
                  <Button type="primary" icon={<PlusOutlined />} onClick={() => { setDetectResult(null); navigate(`/fs3/install/${detectResult.k8s_cluster_id}`) }}>
                    进入安装向导
                  </Button>
                )}
                <Button onClick={() => setDetectResult(null)}>关闭</Button>
              </Space>
            </div>
          </>
        )}
      </Modal>
    </Card>
  )
}
