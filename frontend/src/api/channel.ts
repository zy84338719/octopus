import { get, post } from './request'
import { getToken, refreshToken, clearTokens } from './auth'

// 通道类型中文名（与后端 ValidChannelTypes 对齐；动态列表以 /channel/types 为准）
export const channelTypeNames: Record<string, string> = {
  webhook: 'Webhook 机器人',
  email: '邮件',
  sms: '短信',
  wechat_mp: '微信公众号',
  wechat_app: '企业微信应用',
  dingtalk_work: '钉钉工作通知',
  prometheus: 'Prometheus 告警接入',
  zeus: 'Zeus 任务告警接入',
  agent: '智能体通知接入',
  feishu_app: '飞书应用机器人',
  weixin_claw: '微信 ClawBot',
  dingtalk_bot: '钉钉群机器人',
  wecom_bot: '企业微信机器人',
  openclaw: 'OpenClaw 助理网关',
  slack: 'Slack',
  telegram: 'Telegram Bot',
  discord: 'Discord',
  feishu_bot: '飞书群机器人',
  onebot: 'OneBot v11（QQ）',
  qq_official: 'QQ 官方机器人',
  line: 'LINE',
  kook: 'KOOK',
  matrix: 'Matrix',
  mattermost: 'Mattermost',
  satori: 'Satori',
}

// isIngestType 入向接入通道：仅接收推送，不能作为主动发送/投递目标
export function isIngestType(type: string): boolean {
  return type === 'prometheus' || type === 'zeus' || type === 'agent'
}

export interface Channel {
  id: number
  name: string
  type: string
  description: string
  config: string
  refId?: number
  status: number
  isDefault: boolean
  creatorId?: string
  createdAt: string
  updatedAt: string
}

export interface ChannelTypeInfo {
  type: string
  name: string
  description: string
  configSchema: string
}

export interface ChannelListResp {
  list: Channel[]
  total: number
}

export interface ChannelTypesResp {
  types: ChannelTypeInfo[]
}

export interface ChannelForm {
  id?: number
  name: string
  type: string
  description?: string
  config: string
  refId?: number
  status?: number
}

export const channelList = (params?: { type?: string; page?: number; pageSize?: number }) =>
  get<ChannelListResp>('/api/v2/channel/list' + buildQuery(params))

export const channelCreate = (data: ChannelForm) =>
  post<Channel>('/api/v2/channel/create', data)

export const channelUpdate = (data: ChannelForm) =>
  post<void>('/api/v2/channel/update', data)

export const channelDelete = (id: number) =>
  post<void>('/api/v2/channel/delete', { id })

export const channelTest = (id: number) =>
  post<{ success: boolean; message: string }>('/api/v2/channel/test', { id })

export const channelTypes = () =>
  get<ChannelTypesResp>('/api/v2/channel/types')

// ─── 微信 ClawBot 扫码绑定（iLink）──────────────────────────────────────────

export interface ClawQRCodeResp {
  qrcode: string
  url: string
}

export interface ClawBindStatusResp {
  status: string // waiting / scanned / confirmed / expired
}

export const channelClawQRCode = (id: number) =>
  get<ClawQRCodeResp>(`/api/v2/channel/weixin_claw/${id}/qrcode`)

export const channelClawBindStatus = (id: number, qrcode: string) =>
  get<ClawBindStatusResp>(`/api/v2/channel/weixin_claw/${id}/bind/status` + buildQuery({ qrcode }))

// 二维码 PNG（带鉴权），返回 blob 供 <img> 展示（复用统一 token 与 401 续期）
export const channelClawQRCodePNG = async (id: number, url: string): Promise<Blob> => {
  const resp = await fetch(`/api/v2/channel/weixin_claw/${id}/qrcode.png` + buildQuery({ url }), {
    headers: { Authorization: `Bearer ${getToken()}` },
  })
  if (resp.status === 401) {
    // 与统一请求层同样的单飞续期语义
    const ok = await refreshToken()
    if (ok) return channelClawQRCodePNG(id, url)
    clearTokens()
    throw new Error('登录已过期，请重新登录')
  }
  if (!resp.ok) throw new Error(`二维码获取失败 (${resp.status})`)
  return resp.blob()
}

function buildQuery(params?: Record<string, unknown>): string {
  if (!params) return ''
  const parts: string[] = []
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') parts.push(`${k}=${encodeURIComponent(String(v))}`)
  }
  return parts.length ? '?' + parts.join('&') : ''
}
