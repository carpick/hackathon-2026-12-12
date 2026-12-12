import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

const apiTarget =
  process.env.VITE_API_TARGET ??
  `http://localhost:${process.env.PORT ?? '8080'}`

const backendProxy = {
  target: apiTarget,
  changeOrigin: true,
}

export default defineConfig({
  plugins: [react(), tailwindcss()],
  base: '/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/users': backendProxy,
      '/eval': backendProxy,
      '/healthz': backendProxy,
      '/openapi.yaml': backendProxy,
      '/docs': backendProxy,
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
  },
})