import { get, post } from './request'

export interface Task {
  id: number
  name: string
  status: string
  specialData: string
  triggerToken: string
  triggerTime?: number
  holidayTactics: string
  templateId: number
  channelId: number
  variables: string
  digestWindowHours: number
  uid: string
}

export interface TaskListResp {
  list: Task[]
  total: number
}

export interface TaskForm {
  id?: number
  name: string
  status: string
  holidayTactics: string
  templateId: number
  channelId: number
  variables: string
  digestWindowHours?: number
}

export interface TestTaskResult {
  executed: boolean
  message?: string
}

export const taskList = (page: number, pageSize: number) =>
  get<TaskListResp>(`/api/v2/task/list?page=${page}&pageSize=${pageSize}`)
export const taskDetail = (id: number) => get<Task>('/api/v2/task/detail?id=' + id)
export const taskCreate = (data: TaskForm) => post<Task>('/api/v2/task/create', data)
export const taskUpdate = (data: TaskForm) => post<void>('/api/v2/task/update', data)
export const taskDelete = (id: number) => post<void>('/api/v2/task/delete', { id })
export const taskTest = (id: number) => post<TestTaskResult>('/api/v2/task/test', { id })
