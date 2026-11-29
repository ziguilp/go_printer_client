<script setup lang="ts">
// 应用外壳：桌面侧边栏 + 移动端底部导航；公开页（登录/连接）独立渲染
import { ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from './components/Icon.vue'
import ToastHost from './components/ToastHost.vue'
import { isAdmin, clearAuth, getRole } from './auth'
import { stopWs } from './ws'

const route = useRoute()
const router = useRouter()
const moreOpen = ref(false)

const isPublic = computed(() => !!route.meta.public)
const admin = computed(() => isAdmin())
const roleLabel = computed(() => (getRole() === 'admin' ? '管理员' : getRole() === 'operator' ? '操作员' : '客户端'))

function logout() {
  clearAuth()
  stopWs()
  moreOpen.value = false
  router.push('/login')
}
</script>

<template>
  <ToastHost />
  <!-- 公开页不带外壳 -->
  <router-view v-if="isPublic" />

  <div v-else class="layout">
    <!-- 桌面侧边栏 -->
    <aside class="sidebar">
      <div class="brand"><Icon name="printer" :size="22" /> 打印代理</div>
      <nav class="nav">
        <router-link to="/"><Icon name="dashboard" /> 仪表盘</router-link>
        <router-link to="/print"><Icon name="upload" /> 上传打印</router-link>
        <router-link to="/jobs"><Icon name="jobs" /> 打印任务</router-link>
        <router-link to="/printers"><Icon name="printer" /> 打印机管理</router-link>
        <router-link v-if="admin" to="/clients"><Icon name="clients" /> 客户端与配对</router-link>
        <router-link v-if="admin" to="/settings"><Icon name="settings" /> 设置</router-link>
        <router-link to="/connect"><Icon name="link" /> 手机连接</router-link>
      </nav>
      <div class="sidebar-footer">
        <div class="role-tag">当前角色：{{ roleLabel }}</div>
        <button class="btn block sm" @click="logout"><Icon name="logout" :size="15" /> 退出登录</button>
      </div>
    </aside>

    <main class="main">
      <router-view />
    </main>

    <!-- 移动端底部导航 -->
    <nav class="bottom-nav">
      <div class="items">
        <router-link to="/"><Icon name="dashboard" :size="20" />仪表盘</router-link>
        <router-link to="/print"><Icon name="upload" :size="20" />打印</router-link>
        <router-link to="/jobs"><Icon name="jobs" :size="20" />任务</router-link>
        <router-link to="/printers"><Icon name="printer" :size="20" />打印机</router-link>
        <button @click="moreOpen = !moreOpen"><Icon name="more" :size="20" />更多</button>
      </div>
    </nav>
    <div v-if="moreOpen" class="more-mask" @click="moreOpen = false" />
    <div v-if="moreOpen" class="more-menu">
      <router-link v-if="admin" to="/clients" @click="moreOpen = false">客户端与配对</router-link>
      <router-link v-if="admin" to="/settings" @click="moreOpen = false">设置</router-link>
      <router-link to="/connect" @click="moreOpen = false">手机连接</router-link>
      <button @click="logout">退出登录（{{ roleLabel }}）</button>
    </div>
  </div>
</template>