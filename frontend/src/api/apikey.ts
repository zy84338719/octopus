import { get, post } from './request'

export interface ApiKey {
  id: number
  name: string
  keyPrefix: string
  rateLimitPerMin: number
  enabled: boolean
  lastUsedAt?: string
  createdAt: string
}

export interface ApiKeyListResp {
  list: ApiKey[]
  total: number
}

export interface ApiKeyCreateResp {
  success: boolean
  /** 明文密钥，仅创建响应返回一次，务必立即保存 */
  key: string
  item: ApiKey
}

export const apiKeyList = () => get<ApiKeyListResp>('/api/v2/apikey/list')
export const apiKeyCreate = (data: { name: string; rateLimitPerMin?: number }) =>
  post<ApiKeyCreateResp>('/api/v2/apikey/create', data)
export const apiKeyUpdate = (
  id: number,
  data: { name?: string; rateLimitPerMin?: number; enabled?: boolean },
) => post<void>('/api/v2/apikey/update', { id, ...data })
export const apiKeyDelete = (id: number) => post<void>('/api/v2/apikey/delete', { id })
