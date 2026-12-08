import { get, post } from './request'

export interface AlertTicket {
  id: number
  fingerprint: string
  source: string
  status: string
  severity: string
  title: string
  suppressedCount: number
  escalatedCount: number
  escalating: boolean
  firstSeenAt: number
  lastNotifiedAt: number
  resolvedAt?: number
  channelName?: string
}

export interface AlertTicketListResp {
  list: AlertTicket[]
  total: number
}

export interface AlertTicketFilter {
  status?: string
  source?: string
  page: number
  pageSize: number
}

function toQuery(params: Record<string, unknown>): string {
  const parts = Object.entries(params)
    .filter(([, v]) => v !== undefined && v !== null && v !== '')
    .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
  return parts.length ? '?' + parts.join('&') : ''
}

export const alertTicketList = (filter: AlertTicketFilter) =>
  get<AlertTicketListResp>('/api/v2/alert/ticket/list' + toQuery({ ...filter }))
export const alertTicketResolve = (id: number, reason?: string) =>
  post<void>('/api/v2/alert/ticket/resolve', { id, reason })
