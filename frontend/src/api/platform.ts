export interface Platform {
  id: number
  type: number
  name: string
  desc: string
  icon: string
  httpMethod: string
  signatureMethod: string
  payloadTemplates: string
  defaultHeaders: string
  configSchema: string
  isSystem: boolean
}

export interface PlatformForm {
  type?: number
  name: string
  desc: string
  icon: string
  http_method: string
  signature_method: string
  payload_templates: string
  default_headers: string
  config_schema: string
}

export interface MsgPreviewReq {
  platform_type: number
  content: string
  msg_type: string
}

export interface PlatformListResp {
  list: Platform[]
  total: number
}

import { get, post } from './request'

export const platformList = () => get<PlatformListResp>('/api/v2/platform/list')
export const platformCreate = (data: PlatformForm) => post<void>('/api/v2/platform/create', data)
export const platformUpdate = (data: PlatformForm) => post<void>('/api/v2/platform/update', data)
export const platformDelete = (type: number) => post<void>('/api/v2/platform/delete', { type })
export const platformPreview = (data: MsgPreviewReq) => post<{ renderedPayload: string }>('/api/v2/platform/preview', data)
