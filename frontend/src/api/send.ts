import { post } from './request'

export interface SendChannelResult {
  channelId: number
  channelName: string
  status: string
  error?: string
  duration: number
  statusCode: number
}

export interface SendResp {
  results: SendChannelResult[]
  total: number
  success: number
  failed: number
}

export interface SendQuickResp {
  status: string
  error?: string
  duration: number
  statusCode: number
}

export interface SendForm {
  templateId?: number
  channelIds: number[]
  variables?: Record<string, string>
  msgType?: string
}

export interface SendQuickForm {
  channelId: number
  content: string
  msgType?: string
}

export const send = (data: SendForm) =>
  post<SendResp>('/api/v2/send', data)

export const sendQuick = (data: SendQuickForm) =>
  post<SendQuickResp>('/api/v2/send/quick', data)
