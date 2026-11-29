<script setup lang="ts">
// 手机连接页（公开）：二维码 + 服务地址 + 配对码换 Token → 跳转上传打印
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { get, post, qrUrl } from '../api'
import { getToken, setAuth } from '../auth'
import { toast } from '../toast'
import { startWs } from '../ws'
import Icon from '../components/Icon.vue'

const router = useRouter()
const loggedIn = ref(!!getToken())
const urls = ref<string[]>([])
const warning = ref('')
const mdnsName = ref('')
const qr = ref('')
const infoLoaded = ref(false)

const code = ref('')
const name = ref('')
const pairing = ref(false)

onMounted(async () => {
  // 未登录时无法调用需认证的 connect/info，仅展示配对表单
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

async function pair() {
  const c = code.value.trim()
  if (!/^\d{6}$/.test(c)) return toast('请输入 6 位数字配对码', 'warning')
  pairing.value = true
  try {
    const r = await post<{ token: string; role: string }>('/api/v1/auth/pair', {
      code: c,
      name: name.value.trim() || '手机设备',
    })
    setAuth(r.token, r.role || 'client')
    startWs()
    toast('配对成功，已登录', 'success')
    router.push('/print')
  } catch {
    /* 已 toast */
  } finally {
    pairing.value = false
  }
}
</script>

<template>
  <div class="auth-page">
    <div class="auth-box">
      <div class="brand"><Icon name="printer" :size="26" /> 手机连接</div>

      <div v-if="warning" class="alert warning">⚠ {{ warning }}</div>

      <!-- 已登录：展示二维码与地址 -->
      <div v-if="loggedIn && infoLoaded" class="card">
        <h2>扫码连接</h2>
        <img class="qr-img" :src="qr" alt="连接二维码" />
        <ul class="url-list">
          <li v-for="u in urls" :key="u">{{ u }}</li>
        </ul>
        <p v-if="mdnsName" class="muted" style="margin-bottom: 0">mDNS：{{ mdnsName }}</p>
      </div>

      <!-- 配对表单 -->
      <div class="card">
        <h2>输入配对码</h2>
        <p class="muted" style="margin-top: 0">在管理端「客户端与配对」页面生成 6 位配对码。</p>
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
          <label>设备名称</label>
          <input v-model="name" type="text" placeholder="例如：我的 iPhone" />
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