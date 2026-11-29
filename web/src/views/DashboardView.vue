<script setup lang="ts">
// 仪表盘：健康状态 + 打印机/任务统计 + 连接信息 + 最近任务
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { get } from '../api'
import { bus } from '../bus'
import StatusBadge from '../components/StatusBadge.vue'
import Icon from '../components/Icon.vue'

interface Health { status: string; version: string; mode: string; tls: boolean }
interface ConnectInfo { mode: string; urls: string[]; tls: boolean; mdns_name: string; security_warning?: string }

const health = ref<Health | null>(null)
const printers = ref<any[]>([])
const jobs = ref<any[]>([])
const connect = ref<ConnectInfo | null>(null)
const loadError = ref(false)

const TERMINAL = ['COMPLETED', 'FAILED', 'CANCELLED', 'UNKNOWN']
const stats = computed(() => ({
  printers: printers.value.length,
  enabled: printers.value.filter((p) => p.enabled).length,
  total: jobs.value.length,
  completed: jobs.value.filter((j) => j.status === 'COMPLETED').length,
  failed: jobs.value.filter((j) => j.status === 'FAILED').length,
  running: jobs.value.filter((j) => !TERMINAL.includes(j.status)).length,
}))
const recent = computed(() => jobs.value.slice(0, 10))

function printerName(id: string) {
  return printers.value.find((p) => p.id === id)?.name || id
}
function fmtTime(t?: string) {
  return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '—'
}

async function load() {
  try {
    const [h, p, j] = await Promise.all([
      get<Health>('/api/v1/health', true),
      get<any[]>('/api/v1/printers'),
      get<any[]>('/api/v1/jobs?limit=100'),
    ])
    health.value = h
    printers.value = p || []
    jobs.value = j || []
    loadError.value = false
  } catch {
    loadError.value = true
  }
  // 连接信息失败不阻塞仪表盘
  try {
    connect.value = await get<ConnectInfo>('/api/v1/connect/info', true)
  } catch {
    connect.value = null
  }
}

// WS 任务事件到达时刷新统计
const onJob = () => load()
onMounted(() => {
  load()
  bus.on('job.status', onJob)
})
onUnmounted(() => bus.off('job.status', onJob))
</script>

<template>
  <div class="page-head">
    <h1>仪表盘</h1>
    <button class="btn sm" @click="load"><Icon name="refresh" :size="15" /> 刷新</button>
  </div>

  <div v-if="loadError" class="alert danger">无法连接打印代理服务，请确认服务已启动。</div>
  <!-- LAN 明文 HTTP 风险醒目警告 -->
  <div v-if="connect?.security_warning" class="alert warning">⚠ {{ connect.security_warning }}</div>

  <div class="grid cols-4">
    <div class="card stat">
      <div class="label">运行模式</div>
      <div class="value">{{ health ? (health.mode === 'lan' ? '局域网' : '本机') : '—' }}</div>
      <div class="muted" style="font-size: 12px">版本 {{ health?.version || '未知' }}</div>
    </div>
    <div class="card stat">
      <div class="label">TLS 加密</div>
      <div class="value" :class="health?.tls ? 'ok' : 'bad'">{{ health ? (health.tls ? '已启用' : '未启用') : '—' }}</div>
      <div class="muted" style="font-size: 12px">{{ health?.tls ? 'HTTPS 连接' : '明文 HTTP' }}</div>
    </div>
    <div class="card stat">
      <div class="label">打印机</div>
      <div class="value">{{ stats.printers }}</div>
      <div class="muted" style="font-size: 12px">启用 {{ stats.enabled }} 台</div>
    </div>
    <div class="card stat">
      <div class="label">任务（最近 100）</div>
      <div class="value run">{{ stats.running }}</div>
      <div class="muted" style="font-size: 12px">
        完成 <span style="color: var(--success)">{{ stats.completed }}</span> ·
        失败 <span style="color: var(--danger)">{{ stats.failed }}</span>
      </div>
    </div>
  </div>

  <div class="grid cols-2">
    <div class="card">
      <h2>服务地址</h2>
      <template v-if="connect">
        <ul class="url-list">
          <li v-for="u in connect.urls" :key="u">{{ u }}</li>
        </ul>
        <p v-if="connect.mdns_name" class="muted" style="margin-bottom: 0">mDNS 名称：{{ connect.mdns_name }}</p>
      </template>
      <div v-else class="empty">暂无连接信息</div>
    </div>
    <div class="card">
      <h2>快捷操作</h2>
      <div class="btn-row">
        <router-link class="btn primary" to="/print"><Icon name="upload" :size="15" /> 上传打印</router-link>
        <router-link class="btn" to="/printers"><Icon name="printer" :size="15" /> 管理打印机</router-link>
        <router-link class="btn" to="/connect"><Icon name="link" :size="15" /> 手机连接</router-link>
      </div>
    </div>
  </div>

  <div class="card">
    <h2>最近任务</h2>
    <div v-if="recent.length" class="table-wrap">
      <table>
        <thead>
          <tr><th>文档</th><th>打印机</th><th>状态</th><th>创建时间</th></tr>
        </thead>
        <tbody>
          <tr v-for="j in recent" :key="j.id">
            <td class="wrap">{{ j.document_name || '（未命名）' }}</td>
            <td>{{ printerName(j.printer_id) }}</td>
            <td><StatusBadge :status="j.status" /></td>
            <td>{{ fmtTime(j.created_at) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">暂无打印任务</div>
    <p style="margin-bottom: 0"><router-link to="/jobs">查看全部任务 →</router-link></p>
  </div>
</template>