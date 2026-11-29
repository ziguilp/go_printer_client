<script setup lang="ts">
// 初始化 / 登录页：先探测 setup/status 决定展示初始化还是登录表单
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { get, post } from '../api'
import { setAuth } from '../auth'
import { toast } from '../toast'
import { startWs } from '../ws'
import Icon from '../components/Icon.vue'

const router = useRouter()
const loading = ref(true)
const initialized = ref(true)
const submitting = ref(false)
const username = ref('')
const password = ref('')
const password2 = ref('')

onMounted(async () => {
  try {
    const s = await get<{ initialized: boolean }>('/api/v1/setup/status', true)
    initialized.value = !!s?.initialized
  } catch {
    // 服务不可达时默认展示登录表单，提交时再报错
    initialized.value = true
  } finally {
    loading.value = false
  }
})

async function submit() {
  if (!username.value || !password.value) {
    toast('请输入用户名和密码', 'warning')
    return
  }
  if (!initialized.value) {
    // 初始化校验：用户名≥3、密码≥8
    if (username.value.trim().length < 3) return toast('用户名至少 3 个字符', 'warning')
    if (password.value.length < 8) return toast('密码至少 8 个字符', 'warning')
    if (password.value !== password2.value) return toast('两次输入的密码不一致', 'warning')
  }
  submitting.value = true
  try {
    const path = initialized.value ? '/api/v1/auth/login' : '/api/v1/setup/init'
    const data = await post<{ token: string; role: string }>(path, {
      username: username.value.trim(),
      password: password.value,
    })
    setAuth(data.token, data.role)
    startWs()
    toast(initialized.value ? '登录成功' : '初始化成功，已自动登录', 'success')
    router.push('/')
  } catch {
    /* 错误已由 api 封装 toast */
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="auth-page">
    <div class="auth-box">
      <div class="brand"><Icon name="printer" :size="26" /> 打印代理</div>
      <div class="card">
        <h2>{{ initialized ? '管理员登录' : '首次初始化' }}</h2>
        <p v-if="!initialized" class="muted" style="margin-top: 0">创建管理员账号以开始使用打印代理。</p>
        <div v-if="loading" class="empty">正在检测服务状态…</div>
        <form v-else @submit.prevent="submit">
          <div class="field">
            <label>用户名</label>
            <input v-model="username" type="text" autocomplete="username" :placeholder="initialized ? '管理员用户名' : '至少 3 个字符'" />
          </div>
          <div class="field">
            <label>密码</label>
            <input v-model="password" type="password" autocomplete="current-password" :placeholder="initialized ? '密码' : '至少 8 个字符'" />
          </div>
          <div v-if="!initialized" class="field">
            <label>确认密码</label>
            <input v-model="password2" type="password" autocomplete="new-password" placeholder="再次输入密码" />
          </div>
          <button class="btn primary block lg" type="submit" :disabled="submitting">
            {{ submitting ? '提交中…' : initialized ? '登 录' : '初始化并登录' }}
          </button>
        </form>
        <p style="text-align: center; margin-bottom: 0">
          <router-link to="/connect">手机配对入口 →</router-link>
        </p>
      </div>
    </div>
  </div>
</template>