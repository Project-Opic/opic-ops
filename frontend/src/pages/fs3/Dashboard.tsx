import { useCallback, useEffect, useState } from 'react'
import { Alert, Button, Card, Col, Descriptions, Empty, Progress, Row, Space, Spin, Statistic, Table, Tag } from 'antd'
import { ReloadOutlined, SafetyCertificateOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fs3Api, fmtBytes, type Fs3ChainTable, type Fs3Disk, type Fs3Inspection, type Fs3Overview } from '../../api/fs3'
import { ClusterSelect, HealthTag, usageColor, useFs3Cluster } from './common'

export default function Fs3Dashboard() {
  const { clusters, clusterId, setClusterId, loading } = useFs3Cluster()
  const [data, setData] = useState<Fs3Overview | null>(null)
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)

  const load = useCallback(
    async (refresh = false) => {
      if (!clusterId) return
      setBusy(true)
      try {
        const res = await fs3Api.overview(clusterId, refresh)
        setData(res)
      } catch {
        setData(null)
      } finally {
        setBusy(false)
      }
    },
    [clusterId],
  )

  useEffect(() => {
    void load(false)
  }, [load])

  const sync = async () => {
    if (!clusterId) return
    setSyncing(true)
    try {
      await fs3Api.syncCluster(clusterId)
      await load(false)
    } finally {
      setSyncing(false)
    }
  }

  const diskColumns: ColumnsType<Fs3Disk> = [
    { title: '存储节点', dataIndex: 'node_id', width: 150 },
    { title: '磁盘', dataIndex: 'disk_index', width: 70, render: (v: number) => `disk${v}` },
    { title: '挂载点', dataIndex: 'mount_path', width: 130 },
    { title: '设备', dataIndex: 'device', width: 150 },
    { title: '容量', dataIndex: 'capacity_bytes', width: 110, render: (v: number) => fmtBytes(v) },
    { title: '已用', dataIndex: 'used_bytes', width: 110, render: (v: number) => fmtBytes(v) },
    {
      title: '使用率',
      dataIndex: 'usage_pct',
      width: 190,
      render: (v: number, row) => (
        <Space direction="vertical" size={0} style={{ width: '100%' }}>
          <Progress percent={Number(v || 0)} size="small" strokeColor={usageColor(Number(v || 0))} format={(p) => `${p}%`} />
          <Tag color={row.status === 'critical' ? 'red' : row.status === 'warning' ? 'orange' : 'green'}>{row.status}</Tag>
        </Space>
      ),
    },
    { title: '目标', dataIndex: 'target_count', width: 90 },
    { title: '在线', dataIndex: 'serving_count', width: 70 },
  ]

  const tableColumns: ColumnsType<Fs3ChainTable> = [
    { title: '链式表 ID', dataIndex: 'chain_table_id', width: 110 },
    { title: '版本', dataIndex: 'version', width: 70 },
    { title: '链数', dataIndex: 'chain_count', width: 80 },
    { title: '副本数', dataIndex: 'replica_count', width: 80 },
    { title: '描述', dataIndex: 'description' },
  ]

  const s = data?.summary
  const totalCap = Number(s?.total_capacity_bytes || 0)
  const usedCap = Number(s?.used_capacity_bytes || 0)
  const pct = totalCap > 0 ? Math.round((usedCap * 10000) / totalCap) / 100 : 0
  const chains = data?.chains || []
  const healthyChains = chains.filter((c) => c.status === 'SERVING').length

  return (
    <div>
      <Space style={{ marginBottom: 16 }} wrap>
        <ClusterSelect clusters={clusters} value={clusterId} onChange={setClusterId} onSync={sync} syncing={syncing} />
        <Button icon={<ReloadOutlined />} onClick={() => load(false)} loading={busy}>
          刷新页面
        </Button>
      </Space>
      <Spin spinning={loading || busy}>
        {!data ? (
          <Card>
            <Empty description="暂无 3FS 集群数据，请先在「集群接入」纳管集群" />
          </Card>
        ) : (
          <Space direction="vertical" size={16} style={{ width: '100%' }}>
            <Alert
              type={s?.health === 'danger' ? 'error' : s?.health === 'warning' ? 'warning' : s?.health === 'unknown' ? 'info' : 'success'}
              showIcon
              message={`集群健康：${s?.health_message || '-'}`}
              description={`最后同步：${data.last_synced_at || '尚未同步'}`}
            />
            <Row gutter={[16, 16]}>
              <Col xs={12} md={8} xl={4}><Card><Statistic title="节点总数" value={s?.node_count || 0} /></Card></Col>
              <Col xs={12} md={8} xl={4}><Card><Statistic title="存储节点" value={s?.storage_node_count || 0} suffix={`/ ${s?.meta_node_count || 0} meta`} /></Card></Col>
              <Col xs={12} md={8} xl={4}><Card><Statistic title="存储目标" value={s?.target_count || 0} /></Card></Col>
              <Col xs={12} md={8} xl={4}><Card><Statistic title="链" value={s?.chain_count || 0} suffix={`/ ${healthyChains} 正常`} /></Card></Col>
              <Col xs={12} md={8} xl={4}><Card><Statistic title="客户端" value={s?.client_count || 0} /></Card></Col>
              <Col xs={12} md={8} xl={4}><Card><Statistic title="纳管存储池" value={s?.pool_count || 0} /></Card></Col>
            </Row>

            <Card title="容量水位" extra={<span>{fmtBytes(usedCap)} / {fmtBytes(totalCap)}</span>}>
              <Progress percent={pct} strokeColor={usageColor(pct)} status={pct >= 95 ? 'exception' : 'normal'} />
              <Space wrap style={{ marginTop: 8 }}>
                <Tag color="red">离线目标 {s?.offline_target_count || 0}</Tag>
                <Tag color="orange">异常链 {s?.unhealthy_chain_count || 0}</Tag>
                <Tag color="gold">磁盘预警 {s?.disk_warning_count || 0}</Tag>
                <Tag color="red">磁盘高危 {s?.disk_critical_count || 0}</Tag>
              </Space>
            </Card>

            <Card title="磁盘容量与目标状态" size="small">
              <Table rowKey={(r) => `${r.node_id}-${r.disk_index}`} columns={diskColumns} dataSource={data.disks} pagination={false} scroll={{ x: 1050 }} />
            </Card>

            <Row gutter={[16, 16]}>
              <Col xs={24} xl={14}>
                <Card title="3FS 链式表（存储池底表）" size="small">
                  <Table rowKey={(r) => `${r.chain_table_id}-${r.version}`} columns={tableColumns} dataSource={data.chain_tables} pagination={false} size="small" />
                </Card>
              </Col>
              <Col xs={24} xl={10}>
                <Card title="最近巡检" size="small" extra={<SafetyCertificateOutlined />}>
                  {data.inspections.length === 0 ? (
                    <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无巡检记录" />
                  ) : (
                    <Space direction="vertical" style={{ width: '100%' }}>
                      {data.inspections.map((it: Fs3Inspection) => (
                        <Descriptions key={it.id} size="small" column={1} bordered>
                          <Descriptions.Item label="名称">{it.name}</Descriptions.Item>
                          <Descriptions.Item label="结果"><HealthTag status={it.status} text={`${it.status} · ${it.score} 分`} /></Descriptions.Item>
                          <Descriptions.Item label="统计">通过 {it.passed_items} / 警告 {it.warning_items} / 失败 {it.failed_items}</Descriptions.Item>
                          <Descriptions.Item label="时间">{it.finished_at || it.created_at}</Descriptions.Item>
                        </Descriptions>
                      ))}
                    </Space>
                  )}
                </Card>
              </Col>
            </Row>
          </Space>
        )}
      </Spin>
    </div>
  )
}
