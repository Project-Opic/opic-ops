import { useCallback, useEffect, useState } from 'react'
import { Button, Card, Descriptions, Drawer, Space, Table, Tag, message } from 'antd'
import { EyeOutlined, PlayCircleOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, type Fs3Inspection, type Fs3InspectionItem } from '../../api/fs3'
import { ClusterSelect, HealthTag, useFs3Cluster } from './common'

export default function Fs3InspectionList() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [rows, setRows] = useState<Fs3Inspection[]>([])
  const [busy, setBusy] = useState(false)
  const [running, setRunning] = useState(false)
  const [detail, setDetail] = useState<Fs3Inspection | null>(null)
  const [messageApi, holder] = message.useMessage()

  const load = useCallback(async () => {
    if (!clusterId) return
    setBusy(true)
    try {
      const r = await fs3Api.inspections(clusterId)
      setRows(r.list)
    } finally {
      setBusy(false)
    }
  }, [clusterId])

  useEffect(() => {
    void load()
  }, [load])

  const run = async () => {
    if (!clusterId) return
    setRunning(true)
    try {
      const r = await fs3Api.runInspection(clusterId)
      messageApi.success(`巡检完成：${r.summary}`)
      await load()
      setDetail(r)
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    } finally {
      setRunning(false)
    }
  }

  const view = async (row: Fs3Inspection) => {
    try {
      setDetail(await fs3Api.inspection(row.id))
    } catch (e) {
      messageApi.error(e instanceof Error ? e.message : String(e))
    }
  }

  const columns: ColumnsType<Fs3Inspection> = [
    { title: '巡检名称', dataIndex: 'name', width: 260 },
    { title: '结果', dataIndex: 'status', width: 110, render: (v: string, r) => <HealthTag status={v} text={`${v} · ${r.score} 分`} /> },
    { title: '通过', dataIndex: 'passed_items', width: 80 },
    { title: '警告', dataIndex: 'warning_items', width: 80 },
    { title: '失败', dataIndex: 'failed_items', width: 80 },
    { title: '摘要', dataIndex: 'summary', ellipsis: true },
    { title: '执行人', dataIndex: 'created_by', width: 100 },
    { title: '完成时间', dataIndex: 'finished_at', width: 170 },
    { title: '操作', width: 100, fixed: 'right', render: (_, r) => <Button size="small" icon={<EyeOutlined />} onClick={() => view(r)}>详情</Button> },
  ]

  const itemColumns: ColumnsType<Fs3InspectionItem> = [
    { title: '类别', dataIndex: 'category', width: 110 },
    { title: '对象', dataIndex: 'target', width: 220 },
    { title: '检查项', dataIndex: 'item', width: 160 },
    { title: '结果', dataIndex: 'status', width: 90, render: (v: string) => <Tag color={v === 'fail' ? 'red' : v === 'warn' ? 'orange' : 'green'}>{v}</Tag> },
    { title: '说明', dataIndex: 'message', ellipsis: true },
  ]

  return (
    <Card
      title="3FS 巡检中心"
      extra={<ClusterSelect clusters={clusters} value={clusterId} onChange={setClusterId} />}
    >
      {holder}
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load} loading={busy}>刷新</Button>
        <Button type="primary" icon={<PlayCircleOutlined />} loading={running} onClick={run}>立即巡检</Button>
      </Space>
      <Table rowKey="id" columns={columns} dataSource={rows} loading={loading || busy} scroll={{ x: 1200 }} pagination={{ pageSize: 10 }} />
      <Drawer title={`巡检详情 · ${detail?.name || ''}`} open={!!detail} width={1000} onClose={() => setDetail(null)}>
        {detail ? (
          <Space direction="vertical" size={16} style={{ width: '100%' }}>
            <Descriptions bordered size="small" column={2}>
              <Descriptions.Item label="结果"><HealthTag status={detail.status} text={`${detail.status} · ${detail.score} 分`} /></Descriptions.Item>
              <Descriptions.Item label="统计">通过 {detail.passed_items} / 警告 {detail.warning_items} / 失败 {detail.failed_items}</Descriptions.Item>
              <Descriptions.Item label="开始时间">{detail.started_at}</Descriptions.Item>
              <Descriptions.Item label="完成时间">{detail.finished_at}</Descriptions.Item>
              <Descriptions.Item label="摘要" span={2}>{detail.summary}</Descriptions.Item>
            </Descriptions>
            <Table rowKey="id" columns={itemColumns} dataSource={detail.items || []} size="small" pagination={{ pageSize: 50 }} scroll={{ x: 850 }} />
          </Space>
        ) : null}
      </Drawer>
    </Card>
  )
}
