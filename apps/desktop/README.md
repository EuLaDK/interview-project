# 循迹 TracePlan 桌面端

项目规划占位。使用 Electron、React、TypeScript、Vite 和 Tailwind CSS，仅显示静态首页，不依赖后端。

在 `apps/desktop` 目录中，首次拉取项目后执行 `pnpm install` 和 `pnpm exec install-electron`。本机已安装时可直接使用 `pnpm dev`。

- `pnpm typecheck` 检查类型。
- `pnpm build` 将主进程和渲染页面构建至 `out/`。
- `pnpm preview` 打开本地构建结果。

主进程入口在 `src/main/index.ts`，React 页面在 `src/renderer/src/main.tsx`。占位页暂不需要原生能力，因此未添加 preload 桥接。electron-vite 可能提示缺少 preload 配置。
