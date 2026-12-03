<script setup lang="ts">
// 上传打印（移动端核心页）：选打印机 → 选文件 → 参数 → multipart 提交 → 实时状态卡片
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { get, api, uuid } from '../api'
import { getToken, clearAuth } from '../auth'
import { toast } from '../toast'
import { bus } from '../bus'
import StatusBadge from '../components/StatusBadge.vue'
import Icon from '../components/Icon.vue'
import { stateInfo, stateReasons, rejecting, unavailable } from '../printerState'

const printers = ref<any[]>([])
const printerId = ref('')
const file = ref<File | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const dragOver = ref(false)

const opts = reactive({
  copies: 1,
  media: 'a4',
  sides: 'one-sided',
  color: false,
  fit_page: true,
  raw: false,
})

const submitting = ref(false)
const progress = ref(0)
const job = ref<any>(null)
let pollTimer: number | null = null

const TERMINAL = ['COMPLETED', 'FAILED', 'CANCELLED', 'UNKNOWN']
const isTerminal = computed(() => job.value && TERMINAL.includes(job.value.status))
const enabledPrinters = computed(() => printers.value.filter((p) => p.enabled))
const selectedPrinter = computed(() => enabledPrinters.value.find((p) => p.id === printerId.value) || null)
// 下拉选项文案：名称 + 实时状态，便于选择
function optionLabel(p: any) {
  return `${p.name}（${stateInfo(p).label}）`
}
const fileSize = computed(() => {
  if (!file.value) return ''
  const n = file.value.size
  return n > 1048576 ? (n / 1048576).toFixed(1) + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'
})

async function loadPrinters() {
  try {
    printers.value = (await get<any[]>('/api/v1/printers')) || []
    if (!printerId.value && enabledPrinters.value.length) {
      // 默认优先选状态可用（非离线/停止/暂停）的打印机
      const ready = enabledPrinters.value.find((p) => !unavailable(p))
      printerId.value = (ready || enabledPrinters.value[0]).id
    }
  } catch {
    /* 已 toast */
  }
}

function pickFile() {
  fileInput.value?.click()
}
function onPick(e: Event) {
  const input = e.target as HTMLInputElement
  if (input.files?.length) setFile(input.files[0])
}
function onDrop(e: DragEvent) {
  dragOver.value = false
  const f = e.dataTransfer?.files?.[0]
  if (f) setFile(f)
}
function setFile(f: File) {
  file.value = f
  // 依据扩展名自动提示 RAW 模式
  const ext = f.name.split('.').pop()?.toLowerCase() || ''
  if (['zpl', 'bin'].includes(ext)) opts.raw = true
}

function stopPoll() {
  if (pollTimer !== null) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

async function refreshJob() {
  if (!job.value) return
  try {
    job.value = await get(`/api/v1/jobs/${job.value.id}`, true)
    if (TERMINAL.includes(job.value.status)) stopPoll()
  } catch {
    /* 静默轮询失败不打扰 */
  }
}

// WS 事件命中当前任务时立即刷新
function onJobEvent(msg: any) {
  if (job.value && msg?.job_id === job.value.id) {
    job.value = { ...job.value, status: msg.status }
    refreshJob()
  }
}

function submit() {
  if (!printerId.value) return toast('请选择打印机', 'warning')
  if (!file.value) return toast('请选择要打印的文件', 'warning')
  if (opts.copies < 1) return toast('份数至少为 1', 'warning')

  const fd = new FormData()
  fd.append('file', file.value)
  fd.append('printer_id', printerId.value)
  fd.append(
    'options',
    JSON.stringify({
      copies: Number(opts.copies),
      media: opts.media,
      sides: opts.sides,
      color: opts.color,
      fit_page: opts.fit_page,
      raw: opts.raw,
    })
  )
  fd.append('idempotency_key', uuid())

  submitting.value = true
  progress.value = 0
  job.value = null
  stopPoll()

  // 使用 XHR 以获得上传进度回调
  const xhr = new XMLHttpRequest()
  xhr.open('POST', '/api/v1/jobs')
  xhr.setRequestHeader('Authorization', 'Bearer ' + getToken())
  xhr.upload.onprogress = (e) => {
    if (e.lengthComputable) progress.value = Math.round((e.loaded / e.total) * 100)
  }
  xhr.onload = () => {
    submitting.value = false
    let json: any = null
    try {
      json = JSON.parse(xhr.responseText)
    } catch {
      /* 忽略解析失败 */
    }
    if (xhr.status === 401) {
      clearAuth()
      location.hash = '#/login'
      return
    }
    if (xhr.status >= 200 && xhr.status < 300) {
      progress.value = 100
      job.value = json?.data
      toast('任务已提交', 'success')
      // WS 为主，轮询兜底（5 秒），到终态停止
      pollTimer = window.setInterval(refreshJob, 5000)
    } else {
      toast(json?.error?.message || `提交失败（${xhr.status}）`, 'error')
    }
  }
  xhr.onerror = () => {
    submitting.value = false
    toast('网络错误，上传失败', 'error')
  }
  xhr.send(fd)
}

function reset() {
  job.value = null
  file.value = null
  progress.value = 0
  stopPoll()
  if (fileInput.value) fileInput.value.value = ''
}

async function cancelJob() {
  if (!job.value) return
  try {
    await api(`/api/v1/jobs/${job.value.id}/cancel`, { method: 'POST' })
    toast('任务已取消', 'success')
    refreshJob()
  } catch {
    /* 已 toast */
  }
}

// 打印机状态每 30 秒自动刷新（与后端周期同步一致），选择时看到的始终是最新状态
let printerTimer: number | null = null
onMounted(() => {
  loadPrinters()
  printerTimer = window.setInterval(loadPrinters, 30000)
  bus.on('job.status', onJobEvent)
})
onUnmounted(() => {
  bus.off('job.status', onJobEvent)
  if (printerTimer !== null) clearInterval(printerTimer)
  stopPoll()
})
</script>

<template>
  <div class="page-head"><h1>上传打印</h1></div>

  <!-- 提交后的任务状态卡片 -->
  <div v-if="job" class="card">
    <h2>任务状态</h2>
    <dl class="kv">
      <dt>文档</dt><dd>{{ job.document_name || file?.name || '（未命名）' }}</dd>
      <dt>状态</dt><dd><StatusBadge :status="job.status" /></dd>
      <dt>任务 ID</dt><dd class="mono">{{ job.id }}</dd>
      <dt v-if="job.error">错误</dt><dd v-if="job.error" style="color: var(--danger)">{{ job.error }}</dd>
    </dl>
    <div v-if="job.status === 'UNKNOWN'" class="alert warning" style="margin-top: 10px">
      无法确认打印最终结果，请到打印机旁核实输出。
    </div>
    <div class="btn-row" style="margin-top: 12px">
      <button v-if="!isTerminal" class="btn danger mobile-lg" @click="cancelJob">取消任务</button>
      <button class="btn primary mobile-lg" @click="reset">继续打印下一份</button>
    </div>
  </div>

  <div v-else class="card">
    <div class="field">
      <label>选择打印机</label>
      <select v-model="printerId">
        <option value="" disabled>请选择打印机</option>
        <option v-for="p in enabledPrinters" :key="p.id" :value="p.id">{{ optionLabel(p) }}</option>
      </select>
      <!-- 选中打印机的实时状态与原因 -->
      <div v-if="selectedPrinter" style="margin-top: 6px">
        <span class="badge" :class="stateInfo(selectedPrinter).cls">{{ stateInfo(selectedPrinter).label }}</span>
        <span v-if="rejecting(selectedPrinter)" class="badge red" style="margin-left: 4px">拒绝任务</span>
        <span v-if="stateReasons(selectedPrinter).length" class="muted" style="margin-left: 6px; font-size: 12px">
          {{ stateReasons(selectedPrinter).join('、') }}
        </span>
      </div>
      <div v-if="selectedPrinter && unavailable(selectedPrinter)" class="alert warning" style="margin-top: 8px">
        该打印机当前{{ stateInfo(selectedPrinter).label }}，任务可能无法输出，建议改选状态为「空闲」的打印机。
      </div>
      <div v-if="!enabledPrinters.length" class="hint">暂无可用打印机，请先在「打印机管理」中添加或启用。</div>
    </div>

    <div class="field">
      <label>选择文件</label>
      <input
        ref="fileInput"
        type="file"
        accept=".pdf,.png,.jpg,.jpeg,.txt,.zpl,.bin"
        style="display: none"
        @change="onPick"
      />
      <div
        class="dropzone"
        :class="{ over: dragOver }"
        @click="pickFile"
        @dragover.prevent="dragOver = true"
        @dragleave.prevent="dragOver = false"
        @drop.prevent="onDrop"
      >
        <template v-if="file">
          <div class="file-name">{{ file.name }}</div>
          <div>{{ fileSize }} · 点击或拖拽可更换</div>
        </template>
        <template v-else>
          <Icon name="upload" :size="28" />
          <div>点击选择或拖拽文件到此处</div>
          <div style="font-size: 12px">支持 PDF / PNG / JPG / TXT / ZPL / BIN</div>
        </template>
      </div>
    </div>

    <div class="form-row">
      <div class="field">
        <label>份数</label>
        <input v-model.number="opts.copies" type="number" min="1" max="999" />
      </div>
      <div class="field">
        <label>纸张</label>
        <select v-model="opts.media">
          <option value="a4">A4</option>
          <option value="letter">Letter</option>
          <option value="a5">A5</option>
          <option value="receipt-80mm">80mm 小票纸</option>
        </select>
      </div>
      <div class="field">
        <label>单双面</label>
        <select v-model="opts.sides">
          <option value="one-sided">单面</option>
          <option value="two-sided-long-edge">双面（长边翻转）</option>
          <option value="two-sided-short-edge">双面（短边翻转）</option>
        </select>
      </div>
    </div>

    <label class="check"><input type="checkbox" v-model="opts.color" /> 彩色打印</label>
    <label class="check"><input type="checkbox" v-model="opts.fit_page" /> 适配页面（自动缩放）</label>
    <label class="check"><input type="checkbox" v-model="opts.raw" /> RAW 模式（指令直发，需管理员单独授权）</label>
    <div v-if="opts.raw" class="alert warning">RAW 模式将把文件内容原样发送到打印机，仅适用于 ZPL/ESC-POS 等指令文件。</div>

    <div v-if="submitting" class="progress"><div class="bar" :style="{ width: progress + '%' }" /></div>
    <div v-if="submitting" class="muted" style="text-align: center; margin-bottom: 8px">上传中 {{ progress }}%</div>

    <button class="btn primary block lg" :disabled="submitting" @click="submit">
      {{ submitting ? '提交中…' : '开始打印' }}
    </button>
  </div>
</template>