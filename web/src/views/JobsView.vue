<script setup lang="ts">
// 打印任务列表：状态筛选 + 取消 + WebSocket 实时刷新
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { get, post } from '../api'
import { bus } from '../bus'
import { toast } from '../toast'
import StatusBadge from '../components/StatusBadge.vue'
import Icon from '../components/Icon.vue'

const jobs = ref<any[]>([])
const printers = ref<any[]>([])
const filter = ref('')
const loading = ref(false)

const TERMINAL = ['COMPLETED', 'FAILED', 'CANCELLED', 'UNKNOWN']
const statusOptions = [
  { value: '', label: '全部状态' },
  { value: 'RECEIVED', label: '已接收' },
  { value: 'QUEUED', label: '排队中' },
  { value: 'PRINTING', label: '打印中' },
  { value: 'SUBMITTED', label: '已提交' },
  { value: 'COMPLETED', label: '已完成' },
  { value: 'FAILED', label: '失败' },
  { value: 'CANCELLED', label: '已取消' },
  { value: 'UNKNOWN', label: '结果未知' },
]

const filtered = computed(() =>
  filter.value ? jobs.value.filter((j) => j.status === filter.value) : jobs.value
)

function printerName(id: string) {
  return printers.value.find((p) => p.id === id)?.name || id
}
function fmtTime(t?: string) {
  return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '—'
}
function canCancel(j: any) {
  return !TERMINAL.includes(j.status)
}

async function load() {
  loading.value = true
  try {
    // 服务端按状态筛选
    const q = filter.value ? `?status=${filter.value}&limit=200` : '?limit=200'
    const [j, p] = await Promise.all([get<any[]>('/api/v1/jobs' + q), get<any[]>('/api/v1/printers')])
    jobs.value = j || []
    printers.value = p || []
  } catch {
    /* 已 toast */
  } finally {
    loading.value = false
  }
}

async function cancel(j: any) {
  if (!confirm(`确定取消任务「${j.document_name || j.id}」吗？`)) return
  try {
    await post(`/api/v1/jobs/${j.id}/cancel`)
    toast('任务已取消', 'success')
    load()
  } catch {
    /* 已 toast */
  }
}

const onJob = () => load()
onMounted(() => {
  load()
  bus.on('job.status', onJob)
})
onUnmounted(() => bus.off('job.status', onJob))
</script>

<template>
  <div class="page-head">
    <h1>打印任务</h1>
    <div class="btn-row">
      <select v-model="filter" style="width: 140px" @change="load">
        <option v-for="o in statusOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
      </select>
      <button class="btn sm" :disabled="loading" @click="load"><Icon name="refresh" :size="15" /> 刷新</button>
    </div>
  </div>

  <div class="card">
    <div v-if="filtered.length" class="table-wrap">
      <table>
        <thead>
          <tr><th>文档</th><th>打印机</th><th>状态</th><th>份数</th><th>创建时间</th><th>操作</th></tr>
        </thead>
        <tbody>
          <tr v-for="j in filtered" :key="j.id">
            <td class="wrap">
              {{ j.document_name || '（未命名）' }}
              <div v-if="j.error" class="muted" style="font-size: 12px; color: var(--danger)">{{ j.error }}</div>
            </td>
            <td>{{ printerName(j.printer_id) }}</td>
            <td><StatusBadge :status="j.status" /></td>
            <td>{{ j.copies || 1 }}</td>
            <td>{{ fmtTime(j.created_at) }}</td>
            <td>
              <button v-if="canCancel(j)" class="btn sm danger" @click="cancel(j)">取消</button>
              <span v-else class="muted">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">{{ loading ? '加载中…' : '暂无任务' }}</div>
  </div>
</template>