import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiTarget = env.API_PROXY_TARGET || 'http://localhost:8080'
  // A local API gets the browser's own Host header: its cross-origin check
  // compares that with Origin, which matters when the app is opened over plain
  // HTTP on a network address. A remote API needs its own host name instead.
  const isLocalApi = ['localhost', '127.0.0.1', '[::1]'].includes(new URL(apiTarget).hostname)
  const proxy = { target: apiTarget, changeOrigin: !isLocalApi }

  return {
    plugins: [react(), tailwindcss()],
    resolve: {
      alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
    },
    server: {
      port: 5173,
      proxy: { '/api': proxy, '/health': proxy },
    },
  }
})
