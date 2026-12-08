import { get, post } from './request'

export interface ContentSource {
  type: string
  name: string
  description: string
  category: string
  sampleOutput?: string
  templateSnippet?: string
  configFields?: Record<string, unknown>[]
}

export const contentSources = () => get<{ list: ContentSource[] }>('/api/v2/content/sources')
export const contentPreview = (type: string, config: string) =>
  post<unknown>('/api/v2/content/preview', { type, config })
