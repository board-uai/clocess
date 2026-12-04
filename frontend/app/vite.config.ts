import { fileURLToPath, URL } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  return {
    plugins: [react(), tailwindcss()],
    /* one copy of the static assets, shared with the website */
    publicDir: fileURLToPath(new URL('../shared/public', import.meta.url)),
    /* must match "paths" in tsconfig.app.json */
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    server: {
      host: true,
      port: 5174,
      proxy: {
        '/api': { target: env.VITE_BACKEND_URL, changeOrigin: true, xfwd: true },
      },
    },
  }
})
