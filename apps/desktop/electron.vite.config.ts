import { defineConfig } from 'electron-vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  main: {
    resolve: { tsconfigPaths: true }
  },
  renderer: {
    resolve: { tsconfigPaths: true },
    plugins: [react(), tailwindcss()]
  }
})
