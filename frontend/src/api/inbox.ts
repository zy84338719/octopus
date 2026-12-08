import { get, post } from './request'

export interface InboxItem {
  id: number
  source: string
  ref: string
  title: string
  content: string
  priority: string
  channelName: string
  read: boolean
  createdAt: number
}

export interface InboxListResp {
  list: InboxItem[]
  total: number
  unreadCount: number
}

export interface InboxFilter {
  unreadOnly?: boolean
  source?: string
  priority?: string
  page: number
  pageSize: number
}

function toQuery(params: Record<string, unknown>): string {
  const parts = Object.entries(params)
    .filter(([, v]) => v !== undefined && v !== null && v !== '')
    .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
  return parts.length ? '?' + parts.join('&') : ''
}

export const inboxList = (filter: InboxFilter) =>
  get<InboxListResp>('/api/v2/inbox/list' + toQuery({ ...filter }))
export const inboxUnreadCount = () =>
  get<number>('/api/v2/inbox/unread_count')
export const inboxRead = (ids?: number[], all?: boolean) =>
  post<{ marked: number }>('/api/v2/inbox/read', { ids, all })
