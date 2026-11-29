// 极简事件总线（mitt 风格，自写零依赖）
type Handler = (payload?: any) => void

const handlers = new Map<string, Set<Handler>>()

export const bus = {
  on(event: string, fn: Handler) {
    if (!handlers.has(event)) handlers.set(event, new Set())
    handlers.get(event)!.add(fn)
  },
  off(event: string, fn: Handler) {
    handlers.get(event)?.delete(fn)
  },
  emit(event: string, payload?: any) {
    handlers.get(event)?.forEach((fn) => fn(payload))
  },
}