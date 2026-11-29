<script setup lang="ts">
// 客户端与配对（admin）：配对码生成 + 二维码 + 客户端列表 + API Token 管理
import { ref, reactive, onMounted } from 'vue'
import { get, post, del, qrUrl } from '../api'
import { toast } from '../toast'
import Modal from '../components/Modal.vue'
import Icon from '../components/Icon.vue'

const printers = ref<any[]>([])
const clients = ref<any[]>([])
const tokens = ref<any[]>([])
const urls = ref<string[]>([])
const qr = ref('')

// 配对码表单
const pairForm = reactive({ scope: 'all', selected: [] as string[], raw: false, ttl_hours: 24 })
const pairing = ref(false)
const pairResult = ref<{ code: string; expires_at: string } | null>(null)

// Token 表单与明文弹窗
const tokenForm = reactive({ name: '', role: 'operator', raw_allowed: false, ttl_hours: 0 })
const creatingToken = ref(false)
const plainToken = ref<{ token: string; name: string } | null>(null)

function fmtTime(t?: string) {
  return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '—'
}
function expired(t?: string) {
  return !!t && new Date(t).getTime() < Date.now()
}

async function load() {
  try {
    const [p, c, t] = await Promise.all([
      get<any[]>('/api/v1/printers'),
      get<any[]>('/api/v1/clients'),
      get<any[]>('/api/v1/tokens'),
    ])
    printers.value = p || []
    clients.value = c || []
    tokens.value = t || []
  } catch {
    /* 已 toast */
  }
  try {
    const info = await get<{ urls: string[] }>('/api/v1/connect/info', true)
    urls.value = info?.urls || []
  } catch {
    urls.value = []
  }
  qr.value = qrUrl()
}

async function genCode() {
  if (pairForm.scope === 'some' && !pairForm.selected.length) {
    return toast('请至少选择一台打印机', 'warning')
  }
  pairing.value = true
  try {
    const body = {
      printers: pairForm.scope === 'all' ? ['*'] : pairForm.selected,
      raw: pairForm.raw,
      ttl_hours: Number(pairForm.ttl_hours) || 24,
    }
    pairResult.value = await post('/api/v1/clients/pairing-code', body)
    // v1.1：二维码携带配对码，手机扫码免输入自动连接
    qr.value = qrUrl(pairResult.value!.code)
    toast('配对码已生成，手机扫码即可自动连接', 'success')
  } catch {
    /* 已 toast */
  } finally {
    pairing.value = false
  }
}

async function revokeClient(c: any) {
  if (!confirm(`确定撤销客户端「${c.name}」吗？其所有授权将被清理。`)) return
  try {
    await del(`/api/v1/clients/${c.id}`)
    toast('客户端已撤销', 'success')
    load()
  } catch {
    /* 已 toast */
  }
}

async function createToken() {
  if (!tokenForm.name.trim()) return toast('请输入 Token 名称', 'warning')
  creatingToken.value = true
  try {
    const body: any = { name: tokenForm.name.trim(), role: tokenForm.role, raw_allowed: tokenForm.raw_allowed }
    if (Number(tokenForm.ttl_hours) > 0) body.ttl_hours = Number(tokenForm.ttl_hours)
    const r = await post<{ token: string; name: string }>('/api/v1/tokens', body)
    plainToken.value = r
    tokenForm.name = ''
    load()
  } catch {
    /* 已 toast */
  } finally {
    creatingToken.value = false
  }
}

async function revokeToken(t: any) {
  if (!confirm(`确定撤销 Token「${t.name}」吗？`)) return
  try {
    await del(`/api/v1/tokens/${t.id}`)
    toast('Token 已撤销', 'success')
    load()
  } catch {
    /* 已 toast */
  }
}

async function copyToken() {
  if (!plainToken.value) return
  const text = plainToken.value.token
  try {
    await navigator.clipboard.writeText(text)
    toast('已复制到剪贴板', 'success')
  } catch {
    // 非安全上下文回退：临时 textarea + execCommand
    const ta = document.createElement('textarea')
    ta.value = text
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    document.body.removeChild(ta)
    toast('已复制到剪贴板', 'success')
  }
}

onMounted(load)
</script>

<template>
  <div class="page-head">
    <h1>客户端与配对</h1>
    <button class="btn sm" @click="load"><Icon name="refresh" :size="15" /> 刷新</button>
  </div>

  <div class="grid cols-2">
    <!-- 生成配对码 -->
    <div class="card">
      <h2>生成配对码</h2>
      <div class="field">
        <label>授权范围</label>
        <select v-model="pairForm.scope">
          <option value="all">全部打印机</option>
          <option value="some">指定打印机</option>
        </select>
      </div>
      <div v-if="pairForm.scope === 'some'" class="field">
        <label>选择打印机</label>
        <label v-for="p in printers" :key="p.id" class="check">
          <input type="checkbox" :value="p.id" v-model="pairForm.selected" /> {{ p.name }}
        </label>
      </div>
      <div class="field">
        <label>有效期（小时）</label>
        <input v-model.number="pairForm.ttl_hours" type="number" min="1" />
      </div>
      <label class="check"><input type="checkbox" v-model="pairForm.raw" /> 允许 RAW 直发（高风险）</label>
      <button class="btn primary block" :disabled="pairing" @click="genCode">
        {{ pairing ? '生成中…' : '生成配对码' }}
      </button>

      <template v-if="pairResult">
        <div class="pair-code">{{ pairResult.code }}</div>
        <p class="muted" style="text-align: center; margin-top: 0">
          10 分钟内有效，仅可使用一次 · 授权到期：{{ fmtTime(pairResult.expires_at) }}
        </p>
        <img v-if="qr" class="qr-img" :src="qr" alt="手机连接二维码" />
        <p class="muted" style="text-align: center">
          手机扫码<strong>自动连接</strong>（无需输入）；<br />若扫码不便，也可在连接页手动输入上方配对码。
        </p>
        <ul class="url-list">
          <li v-for="u in urls" :key="u">{{ u }}</li>
        </ul>
      </template>
    </div>

    <!-- 创建 API Token -->
    <div class="card">
      <h2>创建 API Token</h2>
      <div class="field">
        <label>名称</label>
        <input v-model="tokenForm.name" type="text" placeholder="例如：ERP 系统对接" />
      </div>
      <div class="form-row">
        <div class="field">
          <label>角色</label>
          <select v-model="tokenForm.role">
            <option value="operator">操作员（operator）</option>
            <option value="admin">管理员（admin）</option>
          </select>
        </div>
        <div class="field">
          <label>有效期（小时，0 为不限）</label>
          <input v-model.number="tokenForm.ttl_hours" type="number" min="0" />
        </div>
      </div>
      <label class="check"><input type="checkbox" v-model="tokenForm.raw_allowed" /> 允许 RAW 直发</label>
      <button class="btn primary block" :disabled="creatingToken" @click="createToken">
        {{ creatingToken ? '创建中…' : '创建 Token' }}
      </button>
    </div>
  </div>

  <!-- 客户端列表 -->
  <div class="card">
    <h2>已配对客户端</h2>
    <div v-if="clients.length" class="table-wrap">
      <table>
        <thead>
          <tr><th>名称</th><th>配对时间</th><th>过期时间</th><th>最后在线</th><th>状态</th><th>操作</th></tr>
        </thead>
        <tbody>
          <tr v-for="c in clients" :key="c.id">
            <td class="wrap">{{ c.name }}<div class="mono muted">{{ c.id }}</div></td>
            <td>{{ fmtTime(c.paired_at) }}</td>
            <td>{{ fmtTime(c.expires_at) }}</td>
            <td>{{ fmtTime(c.last_seen_at) }}</td>
            <td>
              <span v-if="c.revoked" class="badge gray">已撤销</span>
              <span v-else-if="expired(c.expires_at)" class="badge yellow">已过期</span>
              <span v-else class="badge green">有效</span>
            </td>
            <td>
              <button v-if="!c.revoked" class="btn sm danger" @click="revokeClient(c)">撤销</button>
              <span v-else class="muted">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">暂无配对客户端</div>
  </div>

  <!-- Token 列表 -->
  <div class="card">
    <h2>API Token</h2>
    <div v-if="tokens.length" class="table-wrap">
      <table>
        <thead>
          <tr><th>名称</th><th>角色</th><th>RAW</th><th>创建时间</th><th>过期时间</th><th>状态</th><th>操作</th></tr>
        </thead>
        <tbody>
          <tr v-for="t in tokens" :key="t.id">
            <td class="wrap">{{ t.name }}</td>
            <td>{{ t.role === 'admin' ? '管理员' : '操作员' }}</td>
            <td>{{ t.raw_allowed ? '允许' : '禁止' }}</td>
            <td>{{ fmtTime(t.created_at) }}</td>
            <td>{{ t.expires_at ? fmtTime(t.expires_at) : '不限' }}</td>
            <td>
              <span v-if="t.revoked" class="badge gray">已撤销</span>
              <span v-else-if="expired(t.expires_at)" class="badge yellow">已过期</span>
              <span v-else class="badge green">有效</span>
            </td>
            <td>
              <button v-if="!t.revoked" class="btn sm danger" @click="revokeToken(t)">撤销</button>
              <span v-else class="muted">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">暂无 API Token</div>
  </div>

  <!-- 明文 Token 仅显示一次 -->
  <Modal v-if="plainToken" title="Token 创建成功" @close="plainToken = null">
    <div class="alert warning">明文 Token 仅显示这一次，请立即复制并妥善保存。</div>
    <div class="field">
      <label>{{ plainToken.name }}</label>
      <div class="mono" style="background: var(--gray-soft); padding: 10px; border-radius: 8px">{{ plainToken.token }}</div>
    </div>
    <div class="btn-row" style="justify-content: flex-end">
      <button class="btn primary" @click="copyToken">复制 Token</button>
      <button class="btn" @click="plainToken = null">我已保存</button>
    </div>
  </Modal>
</template>