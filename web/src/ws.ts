// WebSocket 事件流：断线指数退避重连（3s 起，上限 30s）
import { getToken } from './auth'
import { bus } from './bus'

let ws: WebSocket | null = null
let timer: number | null = null
let delay = 3000
let stopped = true

function connect() {
  if (stopped) return
  const token = getToken()
  if (!token) return
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  ws = new WebSocket(`${proto}://${location.host}/api/v1/events?token=${encodeURIComponent(token)}`)
  ws.onopen = () => {
    delay = 3000 // 连接成功后重置退避
  }
  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data)
      if (msg && msg.type) bus.emit(msg.type, msg)
    } catch {
      /* 忽略非 JSON 消息 */
    }
  }
  ws.onclose = () => {
    ws = null
    if (stopped) return
    // 指数退避重连
    timer = window.setTimeout(connect, delay)
    delay = Math.min(delay * 2, 30000)
  }
  ws.onerror = () => {
    ws?.close()
  }
}

export function startWs() {
  if (!stopped) return
  stopped = false
  delay = 3000
  connect()
}

export function stopWs() {
  stopped = true
  if (timer !== null) {
    clearTimeout(timer)
    timer = null
  }
  ws?.close()
  ws = null
}