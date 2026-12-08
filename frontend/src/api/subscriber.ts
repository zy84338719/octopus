import { get, post } from './request'

export interface Subscriber {
  id: number
  uid: string
  displayName: string
  channels: number[]
  sources: string[]
  quietStartMin?: number
  quietEndMin?: number
  quiet?: string
  enabled: boolean
}

export interface SubscriberListResp {
  list: Subscriber[]
  total: number
}

export interface SubscriberForm {
  uid: string
  displayName?: string
  channels?: number[]
  sources?: string[]
  quietStartMin?: number
  quietEndMin?: number
  enabled: boolean
}

export const subscriberList = () => get<SubscriberListResp>('/api/v2/subscriber/list')
export const subscriberCreate = (data: SubscriberForm) =>
  post<void>('/api/v2/subscriber/create', data)
export const subscriberUpdate = (id: number, data: Omit<SubscriberForm, 'uid'>) =>
  post<void>('/api/v2/subscriber/update', { id, ...data })
export const subscriberDelete = (id: number) =>
  post<void>('/api/v2/subscriber/delete', { id })
