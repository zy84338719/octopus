import { get, post } from './request'

export interface MsgTemplate {
  id: number
  name: string
  templateContent: string
  variables: string
  category: string
  description: string
  isDefault: boolean
  creatorId?: string
  createdAt: string
  updatedAt: string
}

export interface MsgTemplateListResp {
  list: MsgTemplate[]
}

export interface MsgTemplateForm {
  id?: number
  name: string
  templateContent: string
  variables?: string
  category?: string
  description?: string
}

export const templateList = (category?: string) =>
  get<MsgTemplateListResp>('/api/v2/msg-template/list' + (category ? `?category=${encodeURIComponent(category)}` : ''))

export const templateCreate = (data: MsgTemplateForm) =>
  post<MsgTemplate>('/api/v2/msg-template/create', data)

export const templateUpdate = (data: MsgTemplateForm) =>
  post<void>('/api/v2/msg-template/update', data)

export const templateDelete = (id: number) =>
  post<void>('/api/v2/msg-template/delete', { id })
