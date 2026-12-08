import { get } from './request'

// 当前登录身份（zeus 模式下来自 JWT claims；用户管理已迁 zeus 平台）
export interface UserInfo {
  userId: string
  username: string
  role: string
}

export const userInfo = () => get<UserInfo>('/api/v2/user/info')
