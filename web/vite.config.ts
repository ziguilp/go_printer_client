import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// base 设为相对路径，保证嵌入 Go 二进制后与部署路径无关
export default defineConfig({
  base: './',
  plugins: [vue()],
  server: {
    // 开发期代理到本机 Print Agent，WebSocket 一并代理
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:17890',
        changeOrigin: true,
        ws: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    target: 'es2018',
  },
})