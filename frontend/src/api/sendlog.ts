import { get } from './request'

export interface SendLog {
  id: number
  taskId: number
  status: string
  statusCode: number
  errorMsg: string
  platformType: number
  msgType: string
  webhookUrl: string
  requestBody: string
  responseBody: string
  duration: number
  retryCount: number
  nodeId: string
  channelId: number
  channelName: string
  templateId: number
  createdAt: string
  taskName?: string
  botType?: number
}

export interface SendLogListResp {
  list: SendLog[]
  total: number
}

export interface SendLogFilter {
  taskId?: number
  status?: string
  platformType?: number
  startTime?: string
  endTime?: string
  page: number
  pageSize: number
}

export interface SendStatsItem {
  status: string
  count: number
}

export interface SendStats {
  stats: SendStatsItem[]
  total: number
}

function toQuery(params: Record<string, unknown>): string {
  const parts = Object.entries(params)
    .filter(([, v]) => v !== undefined && v !== null && v !== '')
    .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
  return parts.length ? '?' + parts.join('&') : ''
}

export const sendLogList = (filter: SendLogFilter) =>
  get<SendLogListResp>('/api/v2/sendlog/list' + toQuery({ ...filter }))
export const sendLogStats = () => get<SendStats>('/api/v2/sendlog/stats')
