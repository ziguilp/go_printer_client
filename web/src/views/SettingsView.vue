<script setup lang="ts">
// 设置（admin）：运行模式 / 监听 / HTTPS / mDNS / 日志 / CORS；保存后触发热重启
import { ref, reactive, onMounted, watch } from 'vue'
import { get, patch } from '../api'
import { toast } from '../toast'

const loading = ref(true)
const saving = ref(false)
const restarting = ref(false)

const form = reactive({
  mode: 'local',
  host: '127.0.0.1',
  port: 17890,
  tls_enabled: false,
  mdns_enabled: false,
  log_level: 'info',
  cors: '',
})
const dataDir = ref('')
const limits = ref<{ file_ttl_hours?: number; max_upload_mb?: number }>({})

// v1.1：切换运行模式时自动联动监听地址（本机→127.0.0.1，局域网→0.0.0.0）
watch(
  () => form.mode,
  (m, old) => {
    if (m === old) return
    form.host = m === 'lan' ? '0.0.0.0' : '127.0.0.1'
  }
)

async function load() {
  loading.value = true
  try {
    const s = await get<any>('/api/v1/settings')
    form.mode = s.mode || 'local'
    form.host = s.host || '127.0.0.1'
    form.port = s.port || 17890
    form.tls_enabled = !!s.tls_enabled
    form.mdns_enabled = !!s.mdns_enabled
    form.log_level = s.log_level || 'info'
    form.cors = (s.cors_allow_origins || []).join(', ')
    dataDir.value = s.data_dir || ''
    limits.value = { file_ttl_hours: s.file_ttl_hours, max_upload_mb: s.max_upload_mb }
  } catch {
    /* 已 toast */
  } finally {
    loading.value = false
  }
}

async function save() {
  // 切换到 LAN 模式需二次确认安全风险
  if (form.mode === 'lan') {
    const ok = confirm(
      '切换到局域网（LAN）模式后，服务将对局域网内其他设备可见。\n' +
        '若未启用 HTTPS，数据将以明文传输，存在被窃听风险。\n\n确定继续吗？'
    )
    if (!ok) return
  }
  const port = Number(form.port)
  if (!port || port < 1 || port > 65535) return toast('端口范围应为 1-65535', 'warning')

  saving.value = true
  try {
    const body = {
      mode: form.mode,
      host: form.host.trim(),
      port,
      tls_enabled: form.tls_enabled,
      mdns_enabled: form.mdns_enabled,
      log_level: form.log_level,
      cors_allow_origins: form.cors
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
    }
    await patch('/api/v1/settings', body)
    toast('设置已保存，服务正在重启…', 'success')
    restarting.value = true
    // 3 秒后重新拉取健康状态确认服务恢复
    setTimeout(async () => {
      try {
        const h = await get<any>('/api/v1/health', true)
        toast(`服务已恢复（${h?.mode === 'lan' ? '局域网模式' : '本机模式'}）`, 'success')
        load()
      } catch {
        toast('服务尚未恢复，若监听地址已变更请访问新地址', 'warning', 6000)
      } finally {
        restarting.value = false
      }
    }, 3000)
  } catch {
    /* 已 toast */
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="page-head"><h1>设置</h1></div>

  <div v-if="restarting" class="alert info">服务正在重启，请稍候…</div>
  <div v-if="loading" class="card"><div class="empty">加载中…</div></div>

  <template v-else>
    <div class="card">
      <h2>运行模式</h2>
      <div class="field">
        <label>模式</label>
        <select v-model="form.mode">
          <option value="local">本机模式（仅 127.0.0.1 可访问）</option>
          <option value="lan">局域网模式（允许手机等设备接入）</option>
        </select>
        <div class="hint">局域网模式建议同时启用 HTTPS。</div>
      </div>
      <div v-if="form.mode === 'lan' && !form.tls_enabled" class="alert warning">
        ⚠ 局域网模式 + 未启用 HTTPS：配对码与打印内容将明文传输，存在安全风险。
      </div>
      <div class="form-row">
        <div class="field">
          <label>监听地址</label>
          <input v-model="form.host" type="text" placeholder="127.0.0.1 或 0.0.0.0" />
          <div class="hint">切换模式时自动设为 127.0.0.1（本机）/ 0.0.0.0（局域网），可手动覆盖。</div>
        </div>
        <div class="field">
          <label>端口</label>
          <input v-model.number="form.port" type="number" min="1" max="65535" />
        </div>
      </div>
      <label class="check"><input type="checkbox" v-model="form.tls_enabled" /> 启用 HTTPS（TLS）</label>
      <label class="check"><input type="checkbox" v-model="form.mdns_enabled" /> 启用 mDNS 服务发现（print-agent.local）</label>
    </div>

    <div class="card">
      <h2>日志与安全</h2>
      <div class="field">
        <label>日志级别</label>
        <select v-model="form.log_level">
          <option value="debug">debug（调试）</option>
          <option value="info">info（常规）</option>
          <option value="warn">warn（警告）</option>
          <option value="error">error（仅错误）</option>
        </select>
      </div>
      <div class="field">
        <label>CORS 白名单</label>
        <input v-model="form.cors" type="text" placeholder="https://example.com, https://app.internal（逗号分隔，留空为不开放）" />
        <div class="hint">仅允许列表中的来源跨域调用 API。</div>
      </div>
    </div>

    <div class="card">
      <h2>只读信息</h2>
      <dl class="kv">
        <dt>数据目录</dt><dd class="mono">{{ dataDir || '—' }}</dd>
        <dt>上传上限</dt><dd>{{ limits.max_upload_mb ? limits.max_upload_mb + ' MB' : '—' }}</dd>
        <dt>文件保留</dt><dd>{{ limits.file_ttl_hours ? limits.file_ttl_hours + ' 小时' : '—' }}</dd>
      </dl>
    </div>

    <button class="btn primary lg mobile-lg" :disabled="saving || restarting" @click="save">
      {{ saving ? '保存中…' : '保存设置' }}
    </button>
    <p class="muted">修改监听地址 / 端口 / TLS 后服务将自动热重启。</p>
  </template>
</template>