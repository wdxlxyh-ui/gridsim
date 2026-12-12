// ─── Global EnOS Replay API ─────────────────────────────────────────────────
// 这些接口用于管理全局 EnOS 回放提供者

import { http } from './index'

export interface EnOSStatus {
  initialized: boolean
  running: boolean
  last_fetch_ok?: boolean
  last_fetch_time?: string
  cache_stats?: Record<string, { count: number; earliest: string; latest: string; last_value: number }>
  connection?: {
    code: string
    apigw_address: string
    org_id: string
  }
}

export interface EnOSConnectionConfig {
  code: string
  apigw_address: string
  access_key: string
  secret_key: string
  org_id: string
}

export interface AssetSubscription {
  asset_id: string
  point_ids: string[]
}

export interface EnOSReplayConfig {
  enabled: boolean
  fetch_interval_sec: number
  lookback_sec: number
  delay_sec: number
  target_lag_sec: number
  replay_start_time?: string
  subscriptions: AssetSubscription[]
}

export interface EnOSConfigResponse {
  connection?: EnOSConnectionConfig
  replay?: EnOSReplayConfig
}

export async function getEnOSStatus(): Promise<EnOSStatus> {
  const res = await http.get('/enos/status')
  return res.data
}

export async function startEnOSProvider(): Promise<{ status: string; message?: string }> {
  const res = await http.post('/enos/start')
  return res.data
}

export async function stopEnOSProvider(): Promise<{ status: string; message?: string }> {
  const res = await http.post('/enos/stop')
  return res.data
}

export async function getEnOSCacheStats(): Promise<{ cache_stats: Record<string, { count: number; earliest: string; latest: string; last_value: number }> }> {
  const res = await http.get('/enos/cache-stats')
  return res.data
}

export async function getEnOSConfig(): Promise<EnOSConfigResponse> {
  const res = await http.get('/enos/config')
  return res.data
}

export async function saveEnOSConfig(config: { connection?: EnOSConnectionConfig; replay?: EnOSReplayConfig }): Promise<{ status: string; message?: string }> {
  const res = await http.put('/enos/config', config)
  return res.data
}
