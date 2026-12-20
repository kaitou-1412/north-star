import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// `pnpm dev` proxies the API to the Go server on :7474.
export default defineConfig({
  plugins: [react()],
  build: { outDir: 'dist', emptyOutDir: true },
  server: { port: 5174, proxy: { '/api': 'http://127.0.0.1:7474' } },
})
