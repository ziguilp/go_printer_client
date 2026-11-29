// 全局 Toast 提示（组件内 reactive，无外部依赖）
import { reactive } from 'vue'

export interface ToastItem {
  id: number
  message: string
  kind: 'info' | 'success' | 'error' | 'warning'
}

export const toastState = reactive<{ items: ToastItem[] }>({ items: [] })

let seq = 0

export function toast(message: string, kind: ToastItem['kind'] = 'info', duration = 3500) {
  const id = ++seq
  toastState.items.push({ id, message, kind })
  setTimeout(() => {
    const i = toastState.items.findIndex((t) => t.id === id)
    if (i >= 0) toastState.items.splice(i, 1)
  }, duration)
}