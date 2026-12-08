import { refreshToken, clearTokens, getToken } from './auth'

export interface ApiResponse<T> {
  code: number
  message: string
  data: T
}

// 静默续期单飞：并发 401 只触发一次刷新
let refreshing: Promise<boolean> | null = null

// 认证链路端点自身不做 401 重试（避免死循环）
function isAuthEndpoint(url: string): boolean {
  return url.includes('/passport/auth/')
}

function redirectToLogin() {
  if (!location.pathname.startsWith('/login')) {
    location.href = '/login'
  }
}

async function request<T>(url: string, options?: RequestInit, retried = false): Promise<T> {
  let resp: Response
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  const token = getToken()
  if (token) headers['Authorization'] = `Bearer ${token}`
  try {
    resp = await fetch(url, { ...options, headers: { ...headers, ...(options?.headers as Record<string, string>) } })
  } catch {
    throw new Error('网络连接失败，请检查网络后重试')
  }

  // 401：单飞静默续期后原请求重试一次；失败才清 token 踢回登录页
  if (resp.status === 401 && !isAuthEndpoint(url) && !retried) {
    refreshing = refreshing || refreshToken()
    const ok = await refreshing.finally(() => { refreshing = null })
    if (ok) return request<T>(url, options, true)
    clearTokens()
    redirectToLogin()
    throw new Error('登录已过期，请重新登录')
  }

  // 续期成功后重试仍 401：token 已被服务端吊销，会话不可恢复，同样踢出
  // （否则用户留在页面上，后续每个请求都空转一轮 401→刷新→再 401）
  if (resp.status === 401 && !isAuthEndpoint(url)) {
    clearTokens()
    redirectToLogin()
    throw new Error('登录已过期，请重新登录')
  }

  let data: ApiResponse<T>
  try {
    data = await resp.json()
  } catch {
    throw new Error(`请求失败 (${resp.status})`)
  }

  if (data.code !== 0) throw new Error(data.message || '请求失败')
  return data.data
}

export function post<T>(url: string, body?: unknown): Promise<T> {
  return request<T>(url, { method: 'POST', body: body !== undefined ? JSON.stringify(body) : undefined })
}

export function get<T>(url: string): Promise<T> {
  return request<T>(url)
}
