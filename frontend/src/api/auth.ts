import { get } from './request'

const TOKEN_KEY = 'octopus_token'
const REFRESH_KEY = 'octopus_refresh_token'

export interface UserInfo {
  userId: string
  username: string
  role: string
}

export interface LoginResp {
  accessToken: string
  refreshToken: string
  expiresIn: number
  userInfo: { id: number; username: string; nickname: string; roles: string[] }
  mustChangePassword: boolean
  totpRequired: boolean
  tmpToken: string
}

export interface CaptchaResp {
  enabled: boolean
  captchaId: string
  imageBase64: string
}

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}
export function setToken(t: string) {
  localStorage.setItem(TOKEN_KEY, t)
}
export function getRefreshToken(): string {
  return localStorage.getItem(REFRESH_KEY) || ''
}
export function setRefreshToken(t: string) {
  localStorage.setItem(REFRESH_KEY, t)
}
export function clearTokens() {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(REFRESH_KEY)
}

export function isLoggedIn(): boolean {
  return !!getToken()
}

// ---- zeus passport 登录链路（经 zeus 网关直连 passport /api/v1/passport/auth/*）----

export async function getCaptcha(): Promise<CaptchaResp> {
  // 静默获取：验证码接口失败时前端按 enabled=false 处理
  const resp = await fetch('/api/v1/passport/auth/captcha')
  if (!resp.ok) return { enabled: false, captchaId: '', imageBase64: '' }
  const body = await resp.json()
  if (body.code !== 0) return { enabled: false, captchaId: '', imageBase64: '' }
  return body.data
}

export async function login(payload: {
  username: string
  password: string
  captchaId?: string
  captchaValue?: string
}): Promise<LoginResp> {
  const resp = await fetch('/api/v1/passport/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
  const body = await resp.json().catch(() => null)
  if (!body || body.code !== 0) {
    throw new Error(body?.message || `登录失败 (${resp.status})`)
  }
  return body.data as LoginResp
}

export async function loginStoreTokens(data: LoginResp) {
  setToken(data.accessToken)
  setRefreshToken(data.refreshToken)
}

/** TOTP 二次验证：tmpToken 走 Bearer 头换取正式 token */
export async function totpVerify(code: string, tmpToken: string): Promise<LoginResp> {
  const resp = await fetch('/api/v1/passport/auth/totp/verify', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${tmpToken}` },
    body: JSON.stringify({ code }),
  })
  const body = await resp.json().catch(() => null)
  if (!body || body.code !== 0) {
    throw new Error(body?.message || '验证码错误')
  }
  return body.data as LoginResp
}

export async function refreshToken(): Promise<boolean> {
  const rt = getRefreshToken()
  if (!rt) return false
  try {
    const resp = await fetch('/api/v1/passport/auth/refresh', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refreshToken: rt }),
    })
    const body = await resp.json().catch(() => null)
    if (body && body.code === 0 && body.data?.accessToken) {
      setToken(body.data.accessToken)
      setRefreshToken(body.data.refreshToken)
      return true
    }
    return false
  } catch {
    return false
  }
}

export async function logout() {
  const rt = getRefreshToken()
  try {
    await fetch('/api/v1/passport/auth/logout', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${getToken()}` },
      body: JSON.stringify({ refreshToken: rt }),
    })
  } catch { /* ignore */ }
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(REFRESH_KEY)
}

export const getMe = () => get<UserInfo>('/api/v2/user/info')
