import { createRoot } from 'react-dom/client'
import '@renderer/index.css'

createRoot(document.getElementById('root')!).render(
  <main className="grid min-h-screen place-content-center gap-4 bg-[#F6F9FC] text-center">
    <h1 className="text-3xl font-semibold text-[#076E61]">循迹 TracePlan</h1>
    <p className="text-sm tracking-wider text-slate-600">桌面端 · 规划中</p>
  </main>
)
