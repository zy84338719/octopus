import { get, post } from './request'

export interface AgentSession {
  id: number
  sessionId: string
  agent: string
  projectName: string
  branch: string
  state: string
  priority: string
  lastEvent: string
  lastMessage: string
  reminderWorthy: boolean
  ackedBy: string
  escalatedCount: number
  lastEventAt: number
}

export interface AgentSessionListResp {
  list: AgentSession[]
  total: number
}

export interface AgentSessionFilter {
  agent?: string
  state?: string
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

export const agentSessionList = (filter: AgentSessionFilter) =>
  get<AgentSessionListResp>('/api/v2/agent/session/list' + toQuery({ ...filter }))

export interface AgentSessionConfirmResp {
  success: boolean
  message: string
}

/** 网页端会话确认（与 IM 指令 ok/deny/done 同一状态机） */
export const agentSessionConfirm = (id: number, action: 'ok' | 'deny' | 'done', reason = '') =>
  post<AgentSessionConfirmResp>('/api/v2/agent/session/confirm', { id, action, reason })
