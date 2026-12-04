import { useEffect, useRef, useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { Button, Card, Checkbox, Descriptions, Form, Input, List, message, Result, Space, Spin, Steps, Tag } from 'antd'
import { ArrowLeftOutlined, CheckCircleOutlined, PlayCircleOutlined, ReloadOutlined } from '@ant-design/icons'
import { fs3Api, type Fs3InstallJob, type Fs3InstallPlan } from '../../api/fs3'

export default function Fs3InstallWizard() {
  const { k8sId } = useParams<{ k8sId: string }>()
  const navigate = useNavigate()
  const id = parseInt(k8sId || '0', 10)
  const [form] = Form.useForm()
  const [currentStep, setCurrentStep] = useState(0)
  const [plan, setPlan] = useState<Fs3InstallPlan | null>(null)
  const [loading, setLoading] = useState(false)
  const [confirmed, setConfirmed] = useState(false)
  const [job, setJob] = useState<Fs3InstallJob | null>(null)
  const timer = useRef<ReturnType<typeof setInterval> | null>(null)
  const [messageApi, holder] = message.useMessage()

  const loadPlan = async () => {
    setLoading(true)
    try {
      const values = form.getFieldsValue()
      const p = await fs3Api.installPlan(id, {
        namespace: values.namespace || '3fs',
        release_name: values.release_name || '3fs',
      })
      setPlan(p)
      setCurrentStep(1)
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setLoading(false)
    }
  }

  const startInstall = async () => {
    const values = form.getFieldsValue()
    setLoading(true)
    try {
      const j = await fs3Api.install3FS(id, {
        namespace: values.namespace || '3fs',
        release_name: values.release_name || '3fs',
        helm_set: values.helm_set || '',
      })
      setJob(j)
      setCurrentStep(2)
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (!job || job.status === 'succeeded' || job.status === 'failed' || job.status === 'cancelled') {
      return
    }
    timer.current = setInterval(async () => {
      try {
        const j = await fs3Api.installJob(job.id)
        setJob(j)
      } catch {}
    }, 3000)
    return () => {
      if (timer.current) clearInterval(timer.current)
    }
  }, [job])

  if (!id) {
    return <Result status="error" title="缺少 K8s 集群 ID" />
  }

  return (
    <Card
      title="3FS 安装向导"
      extra={<Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/fs3/clusters')}>返回</Button>}
    >
      {holder}
      <Steps current={currentStep} items={[{ title: '参数' }, { title: '前置检查' }, { title: '执行安装' }]} style={{ marginBottom: 24 }} />

      {currentStep === 0 && (
        <Form form={form} layout="vertical" initialValues={{ namespace: '3fs', release_name: '3fs' }}>
          <Form.Item name="namespace" label="命名空间" rules={[{ required: true }]}>
            <Input placeholder="3fs" />
          </Form.Item>
          <Form.Item name="release_name" label="Helm release 名称" rules={[{ required: true }]}>
            <Input placeholder="3fs" />
          </Form.Item>
          <Form.Item name="helm_set" label="Helm --set 覆盖（可选，逗号分隔）">
            <Input placeholder="key1=value1,key2=value2" />
          </Form.Item>
          <Space>
            <Button type="primary" loading={loading} onClick={loadPlan}>下一步：前置检查</Button>
          </Space>
        </Form>
      )}

      {currentStep === 1 && plan && (
        <>
          <Descriptions bordered size="small" column={2}>
            <Descriptions.Item label="命名空间">{plan.namespace}</Descriptions.Item>
            <Descriptions.Item label="Release">{plan.release_name}</Descriptions.Item>
            <Descriptions.Item label="节点数">{plan.preflight.node_count} {plan.preflight.node_count_ok ? <Tag color="success">满足</Tag> : <Tag color="error">不足</Tag>}</Descriptions.Item>
            <Descriptions.Item label="Helm">{plan.preflight.helm_available ? <Tag color="success">可用</Tag> : <Tag color="error">不可用</Tag>} ({plan.preflight.helm_path})</Descriptions.Item>
            <Descriptions.Item label="Chart">{plan.preflight.chart_available ? <Tag color="success">可用</Tag> : <Tag color="error">不可用</Tag>} ({plan.preflight.chart_path})</Descriptions.Item>
            <Descriptions.Item label="Manifests">{plan.preflight.manifests_available ? <Tag color="success">可用</Tag> : <Tag color="error">不可用</Tag>} ({plan.preflight.manifests_path})</Descriptions.Item>
          </Descriptions>

          {plan.warnings.length > 0 && (
            <List
              header="警告"
              size="small"
              dataSource={plan.warnings}
              renderItem={(item) => <List.Item><Tag color="warning">注意</Tag> {item}</List.Item>}
              style={{ marginTop: 16 }}
            />
          )}

          <Card title="节点准备确认（需在各节点手动完成）" size="small" style={{ marginTop: 16 }}>
            <Checkbox checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)}>
              已确认每节点完成：数据盘格式化挂载 /mnt/data0、/mnt/data1；eRDMA 驱动 compat_mode=Y；sysctl fs.aio-max-nr ≥ 67108864
            </Checkbox>
          </Card>

          <Card title="将执行的安装步骤" size="small" style={{ marginTop: 16 }}>
            <List
              size="small"
              dataSource={plan.steps}
              renderItem={(s, idx) => (
                <List.Item>
                  {idx + 1}. {s.name}{' '}
                  {s.manual ? <Tag>手动</Tag> : s.command ? <code style={{ background: '#f5f5f5', padding: '0 4px' }}>{s.command}</code> : null}
                </List.Item>
              )}
            />
          </Card>

          <Space style={{ marginTop: 24 }}>
            <Button onClick={() => setCurrentStep(0)}>上一步</Button>
            {plan.manual ? (
              <Button type="primary" icon={<CheckCircleOutlined />} onClick={() => navigate('/fs3/clusters')}>已了解，将手动安装</Button>
            ) : (
              <Button type="primary" icon={<PlayCircleOutlined />} loading={loading} disabled={!confirmed || !plan.preflight.node_count_ok} onClick={startInstall}>开始安装</Button>
            )}
          </Space>
        </>
      )}

      {currentStep === 2 && job && (
        <>
          <Descriptions bordered size="small" column={3}>
            <Descriptions.Item label="任务 ID">{job.id}</Descriptions.Item>
            <Descriptions.Item label="状态"><Tag color={job.status === 'succeeded' ? 'success' : job.status === 'failed' ? 'error' : 'processing'}>{job.status}</Tag></Descriptions.Item>
            <Descriptions.Item label="阶段">{job.stage}</Descriptions.Item>
          </Descriptions>
          <Card title="执行日志" size="small" style={{ marginTop: 16, background: '#1e1e1e' }}>
            <pre style={{ color: '#d4d4d4', maxHeight: 400, overflow: 'auto', whiteSpace: 'pre-wrap' }}>
              {job.log || '等待日志...'}
            </pre>
          </Card>
          {job.status === 'succeeded' && (
            <Result
              status="success"
              title="3FS 安装并纳管成功"
              extra={[
                <Button key="dash" type="primary" onClick={() => navigate(`/fs3/dashboard?cluster=${job.cluster_pk}`)}>进入 3FS 总览</Button>,
                <Button key="list" onClick={() => navigate('/fs3/clusters')}>返回列表</Button>,
              ]}
            />
          )}
          {job.status === 'failed' && (
            <Result
              status="error"
              title="安装失败"
              subTitle={job.message}
              extra={[
                <Button key="retry" icon={<ReloadOutlined />} onClick={() => setCurrentStep(1)}>重试</Button>,
                <Button key="list" onClick={() => navigate('/fs3/clusters')}>返回列表</Button>,
              ]}
            />
          )}
        </>
      )}

      {currentStep === 2 && !job && <Spin tip="启动安装任务..." />}
    </Card>
  )
}
