<script setup lang="ts">
// 手机连接页（公开）：
// v1.1 改进：
//  1. 本机模式下明确提示「手机连接不可用，需切换局域网模式」
//  2. 扫描携带配对码的二维码（#/connect?pair=xxxxxx）→ 免输入自动配对进入打印页
//  3. 保留手动输入配对码作为兜底，并给出清晰步骤说明
import { ref, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { get, post, qrUrl } from '../api'
import { getToken, setAuth, isAdmin } from '../auth'
import { toast } from '../toast'
import { startWs } from '../ws'
import Icon from '../components/Icon.vue'

const router = useRouter()
const route = useRoute()
const loggedIn = ref(!!getToken())
const urls = ref<string[]>([])
const warning = ref('')
const mdnsName = ref('')
const qr = ref('')
const infoLoaded = ref(false)

// 运行模式（health 为公开接口，未登录也可探测）
const mode = ref('')
const modeLoaded = ref(false)

const code = ref('')
const name = ref('')
const pairing = ref(false)

// 自动配对状态（扫码进入）
const autoState = ref<'' | 'connecting' | 'error'>('')
const autoError = ref('')

/** 从 User-Agent 推断设备名，免去手动输入 */
function deviceName(): string {
  const ua = navigator.userAgent
  if (/iPhone/.test(ua)) return 'iPhone'
  if (/iPad/.test(ua)) return 'iPad'
  if (/Android/.test(ua)) return 'Android 设备'
  if (/Macintosh/.test(ua)) return 'Mac'
  if (/Windows/.test(ua)) return 'Windows PC'
  return '手机设备'
}

/** 执行配对（自动/手动共用） */
async function doPair(c: string, deviceLabel: string): Promise<boolean> {
  try {
    const r = await post<{ token: string; role: string }>('/api/v1/auth/pair', {
      code: c,
      name: deviceLabel,
    })
    setAuth(r.token, r.role || 'client')
    startWs()
    toast('连接成功，开始打印吧', 'success')
    router.replace('/print')
    return true
  } catch (e: any) {
    autoError.value = e?.message || '配对失败'
    return false
  }
}

async function pair() {
  const c = code.value.trim()
  if (!/^\d{6}$/.test(c)) return toast('请输入 6 位数字配对码', 'warning')
  pairing.value = true
  await doPair(c, name.value.trim() || deviceName())
  pairing.value = false
}

onMounted(async () => {
  // 1. 探测运行模式（公开接口）
  try {
    const h = await get<any>('/api/v1/health', true)
    mode.value = h?.mode || ''
    modeLoaded.value = true
  } catch {
    modeLoaded.value = true
  }

  // 2. 扫码自动配对：URL 携带 pair 参数且当前未以管理员登录
  const pairCode = String(route.query.pair || '')
  if (/^\d{6}$/.test(pairCode) && !isAdmin()) {
    autoState.value = 'connecting'
    const ok = await doPair(pairCode, deviceName())
    if (!ok) autoState.value = 'error'
    return
  }

  // 3. 已登录：展示二维码与地址
  if (!loggedIn.value) return
  qr.value = qrUrl()
  try {
    const info = await get<any>('/api/v1/connect/info', true)
    urls.value = info?.urls || []
    warning.value = info?.security_warning || ''
    mdnsName.value = info?.mdns_name || ''
    infoLoaded.value = true
  } catch {
    /* 静默：仍可配对 */
  }
})
</script>

<template>
  <div class="auth-page">
    <div class="auth-box">
      <div class="brand"><Icon name="printer" :size="26" /> 手机连接</div>

      <!-- 自动配对进行中 -->
      <div v-if="autoState === 'connecting'" class="card">
        <h2>正在连接…</h2>
        <p class="muted">正在验证配对码并建立连接，请稍候。</p>
      </div>

      <!-- 自动配对失败 → 兜底手动输入 -->
      <div v-else-if="autoState === 'error'" class="card">
        <div class="alert warning">自动连接失败：{{ autoError }}<br />配对码可能已过期或已使用，请在管理端重新生成后扫码，或手动输入新配对码。</div>
      </div>

      <!-- v1.1：本机模式不可用提示 -->
      <div v-if="modeLoaded && mode === 'local' && autoState !== 'connecting'" class="card">
        <div class="alert warning">
          当前为<strong>本机模式</strong>，仅允许本电脑访问，手机连接不可用。<br />
          请管理员在「设置」中将运行模式切换为<strong>局域网模式</strong>后重试。
        </div>
        <router-link v-if="isAdmin()" class="btn primary block" to="/settings">前往设置切换模式</router-link>
      </div>

      <div v-if="warning" class="alert warning">⚠ {{ warning }}</div>

      <!-- 已登录且为局域网模式：展示二维码与地址 -->
      <div v-if="loggedIn && infoLoaded && mode !== 'local'" class="card">
        <h2>扫码连接</h2>
        <img class="qr-img" :src="qr" alt="连接二维码" />
        <p class="muted" style="text-align: center">
          提示：在「客户端与配对」页生成配对码后，二维码会携带配对码，手机扫码<strong>免输入自动连接</strong>。
        </p>
        <ul class="url-list">
          <li v-for="u in urls" :key="u">{{ u }}</li>
        </ul>
        <p v-if="mdnsName" class="muted" style="margin-bottom: 0">mDNS：{{ mdnsName }}</p>
      </div>

      <!-- 手动配对（兜底）：局域网模式或自动配对失败时显示 -->
      <div v-if="mode !== 'local' && autoState !== 'connecting'" class="card">
        <h2>手动输入配对码</h2>
        <ol class="muted" style="margin-top: 0; padding-left: 20px; line-height: 1.9">
          <li>管理员在「客户端与配对」页点击「生成配对码」</li>
          <li>手机扫描页面上的二维码（自动连接，无需以下步骤）</li>
          <li>若无法扫码：在下方输入 6 位配对码，点击「配对并开始打印」</li>
        </ol>
        <div class="field">
          <label>配对码</label>
          <input
            v-model="code"
            type="text"
            inputmode="numeric"
            maxlength="6"
            placeholder="6 位数字"
            style="text-align: center; font-size: 22px; letter-spacing: 8px"
          />
        </div>
        <div class="field">
          <label>设备名称（可选）</label>
          <input v-model="name" type="text" :placeholder="'默认：' + deviceName()" />
        </div>
        <button class="btn primary block lg" :disabled="pairing" @click="pair">
          {{ pairing ? '配对中…' : '配对并开始打印' }}
        </button>
      </div>

      <p style="text-align: center">
        <router-link v-if="loggedIn" to="/">← 返回管理界面</router-link>
        <router-link v-else to="/login">管理员登录 →</router-link>
      </p>
    </div>
  </div>
</template>