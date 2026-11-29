// 认证状态的本地存储封装
const TOKEN_KEY = 'pa_token'
const ROLE_KEY = 'pa_role'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function getRole(): string {
  return localStorage.getItem(ROLE_KEY) || ''
}

export function isAdmin(): boolean {
  return getRole() === 'admin'
}

export function setAuth(token: string, role: string) {
  localStorage.setItem(TOKEN_KEY, token)
  localStorage.setItem(ROLE_KEY, role || 'client')
}

export function clearAuth() {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(ROLE_KEY)
}