// 路由：hash 模式避免服务端路由依赖；守卫控制登录与 admin 权限
import { createRouter, createWebHashHistory } from 'vue-router'
import { getToken, isAdmin } from './auth'
import { toast } from './toast'
import { startWs, stopWs } from './ws'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/login', component: () => import('./views/LoginView.vue'), meta: { public: true } },
    { path: '/connect', component: () => import('./views/ConnectView.vue'), meta: { public: true } },
    { path: '/', component: () => import('./views/DashboardView.vue') },
    { path: '/printers', component: () => import('./views/PrintersView.vue') },
    { path: '/jobs', component: () => import('./views/JobsView.vue') },
    { path: '/print', component: () => import('./views/PrintView.vue') },
    { path: '/clients', component: () => import('./views/ClientsView.vue'), meta: { admin: true } },
    { path: '/settings', component: () => import('./views/SettingsView.vue'), meta: { admin: true } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.beforeEach((to) => {
  if (to.meta.public) return true
  if (!getToken()) return { path: '/login' }
  if (to.meta.admin && !isAdmin()) {
    toast('该页面需要管理员权限', 'warning')
    return { path: '/' }
  }
  return true
})

router.afterEach((to) => {
  // 登录后保持事件流连接；登出/登录页断开
  if (getToken() && to.path !== '/login') startWs()
  else stopWs()
})

export default router