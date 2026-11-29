// fetch 统一封装：自动附加 Bearer、统一解包 data、401 跳登录、错误 toast
import { getToken, clearAuth } from './auth'
import { toast } from './toast'
import { bus } from './bus'

export class ApiError extends Error {
  code: string
  status: number
  constructor(code: string, message: string, status: number) {
    super(message)
    this.code = code
    this.status = status
  }
}

/**
 * 调用后端 API。
 * @param path   以 /api/v1 开头的路径
 * @param init   fetch 选项（body 为字符串时自动加 JSON Content-Type）
 * @param silent 静默模式：401 不跳转、错误不 toast（用于公开页探测）
 */
export async function api<T = any>(path: string, init: RequestInit = {}, silent = false): Promise<T> {
  const headers = new Headers(init.headers)
  const token = getToken()
  if (token) headers.set('Authorization', 'Bearer ' + token)
  if (typeof init.body === 'string' && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  let res: Response
  try {
    res = await fetch(path, { ...init, headers })
  } catch (e) {
    const msg = '网络请求失败，请检查服务是否在线'
    if (!silent) toast(msg, 'error')
    throw new ApiError('NETWORK', msg, 0)
  }
  if (res.status === 401) {
    // 会话失效：清理本地凭证并跳转登录页
    clearAuth()
    bus.emit('auth:expired')
    if (!silent && location.hash !== '#/login') location.hash = '#/login'
    throw new ApiError('UNAUTHORIZED', '登录已失效，请重新登录', 401)
  }
  let json: any = null
  try {
    json = await res.json()
  } catch {
    /* 部分接口无 JSON 体 */
  }
  if (!res.ok) {
    const code = json?.error?.code || 'HTTP_' + res.status
    const msg = json?.error?.message || `请求失败（${res.status}）`
    if (!silent) toast(msg, 'error')
    throw new ApiError(code, msg, res.status)
  }
  return json?.data as T
}

// 便捷方法
export const get = <T = any>(path: string, silent = false) => api<T>(path, {}, silent)
export const post = <T = any>(path: string, body?: any) =>
  api<T>(path, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
export const patch = <T = any>(path: string, body: any) =>
  api<T>(path, { method: 'PATCH', body: JSON.stringify(body) })
export const put = <T = any>(path: string, body: any) =>
  api<T>(path, { method: 'PUT', body: JSON.stringify(body) })
export const del = <T = any>(path: string) => api<T>(path, { method: 'DELETE' })

/** 生成 UUID：优先 crypto.randomUUID，LAN 明文 HTTP 等非安全上下文回退 getRandomValues */
export function uuid(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  const b = new Uint8Array(16)
  crypto.getRandomValues(b)
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const h = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}

/** 二维码图片地址：img 标签无法携带 Authorization 头，使用 ?token= 查询参数。
 *  传入配对码时二维码 URL 携带 pair 参数，手机扫码后免输入自动配对（v1.1）。 */
export function qrUrl(pairCode?: string): string {
  let u = '/api/v1/connect/qr?token=' + encodeURIComponent(getToken())
  if (pairCode) u += '&pair=' + encodeURIComponent(pairCode)
  return u
}