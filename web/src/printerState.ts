// 打印机实时状态的统一展示映射（打印机管理页与上传打印页共用）。
// 状态由后端枚举周期刷新（v1.1.1），前端仅做中文/颜色映射，不伪造。

export const stateMap: Record<string, { cls: string; label: string }> = {
  idle: { cls: 'green', label: '空闲' },
  processing: { cls: 'blue', label: '处理中' },
  stopped: { cls: 'red', label: '已停止' },
  offline: { cls: 'gray', label: '离线' },
  paused: { cls: 'yellow', label: '已暂停' },
}

// 状态原因中文映射（IPP/Spooler 通用关键词）
const reasonMap: Record<string, string> = {
  'offline-report': '设备离线',
  'connecting-to-device': '正在连接设备',
  'media-empty': '缺纸',
  'media-jam': '卡纸',
  'media-low': '纸张不足',
  'toner-low': '墨粉不足',
  'toner-empty': '无墨粉',
  'door-open': '舱门打开',
  'output-bin-full': '出纸盒已满',
  'marker-supply-low': '耗材不足',
  'marker-supply-empty': '耗材耗尽',
  error: '设备错误',
  paused: '队列已暂停',
}

export function reasonLabel(r: string) {
  const base = r.replace(/-(report|warning|error)$/, '')
  return reasonMap[base] || reasonMap[r] || r
}

export function stateInfo(p: any) {
  const s = p?.capabilities?.state || ''
  return stateMap[s] || { cls: 'gray', label: s || '未知' }
}

export function stateReasons(p: any): string[] {
  return (p?.capabilities?.state_reason || []).map(reasonLabel)
}

// 仅在状态已知时判定「拒绝任务」，避免未知状态误报
export function rejecting(p: any) {
  return !!p?.capabilities?.state && p?.capabilities?.accepting === false
}

// 状态是否不适合立即打印（用于选择提示）
export function unavailable(p: any) {
  const s = p?.capabilities?.state
  return s === 'offline' || s === 'stopped' || s === 'paused' || rejecting(p)
}