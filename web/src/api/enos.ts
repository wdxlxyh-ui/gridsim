// ─── EnOS 项目与数据源 API ──────────────────────────────────────────────────
// 每个项目保存一套 OU 连接信息和一张测点清单。实例详情页的 EnOS 策略只引用项目和测点。

import { http } from './index'

export interface EnOSConnection {
  apigw_address: string
  org_id: string
  access_key: string
  /** 只在创建或修改时提交。留空表示保留已保存的值。 */
  secret_key?: string
}

export interface EnOSConnectionView {
  apigw_address: string
  org_id: string
  access_key: string
  secret_key_hint: string
  has_secret: boolean
}

export interface EnOSPoint {
  id: string
  name: string
  asset_id: string
  point_id: string
  unit: string
}

export interface EnOSProject {
  id: string
  name: string
  connection: EnOSConnectionView
  points: EnOSPoint[]
  updated_at: string
}

export interface EnOSProjectInput {
  name: string
  connection: EnOSConnection
  points: EnOSPoint[]
}

export interface EnOSPointSample {
  timestamp: number
  localtime: string
  value: number
}

export interface EnOSPointTestResult {
  window_start: string
  window_end: string
  count: number
  truncated: boolean
  latest?: EnOSPointSample
  samples: EnOSPointSample[]
}

export interface EnOSFeed {
  key: string
  project_id: string
  asset_id: string
  point_id: string
  mode: 'realtime' | 'history'
  start_ms?: number
  end_ms?: number
  buffer_minutes?: number
  loaded_until_ms: number
  complete: boolean
  samples: number
  earliest_ms?: number
  latest_ms?: number
  last_value?: number
  truncated: boolean
  last_error?: string
  idle_seconds: number
}

export async function listEnOSProjects(): Promise<EnOSProject[]> {
  const res = await http.get('/enos/projects')
  return res.data.projects || []
}

export async function createEnOSProject(input: EnOSProjectInput): Promise<EnOSProject> {
  const res = await http.post('/enos/projects', input)
  return res.data
}

export async function updateEnOSProject(id: string, input: EnOSProjectInput): Promise<EnOSProject> {
  const res = await http.put(`/enos/projects/${encodeURIComponent(id)}`, input)
  return res.data
}

export async function deleteEnOSProject(id: string): Promise<void> {
  await http.delete(`/enos/projects/${encodeURIComponent(id)}`)
}

export async function testEnOSConnection(id: string): Promise<{ ok: boolean; message?: string }> {
  const res = await http.post(`/enos/projects/${encodeURIComponent(id)}/test-connection`)
  return res.data
}

export async function testEnOSPoint(
  projectId: string,
  assetId: string,
  pointId: string,
  windowMinutes = 10,
): Promise<EnOSPointTestResult> {
  const res = await http.post(`/enos/projects/${encodeURIComponent(projectId)}/test-point`, {
    asset_id: assetId,
    point_id: pointId,
    window_minutes: windowMinutes,
  })
  return res.data
}

export async function listEnOSFeeds(): Promise<{ feeds: EnOSFeed[]; count: number }> {
  const res = await http.get('/enos/feeds')
  return res.data
}
