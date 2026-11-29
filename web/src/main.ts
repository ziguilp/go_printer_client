import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import { getToken } from './auth'
import { startWs } from './ws'
import { bus } from './bus'
import { stopWs } from './ws'
import './style.css'

// 会话过期时断开事件流
bus.on('auth:expired', () => stopWs())

const app = createApp(App)
app.use(router)
app.mount('#app')

if (getToken()) startWs()