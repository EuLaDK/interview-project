import { app, BrowserWindow } from 'electron'
import { join } from 'node:path'

async function createWindow() {
  const window = new BrowserWindow({
    width: 960,
    height: 640,
    backgroundColor: '#F6F9FC',
    webPreferences: { contextIsolation: true, sandbox: true, nodeIntegration: false }
  })

  const devUrl = process.env.ELECTRON_RENDERER_URL
  if (!app.isPackaged && devUrl) {
    await window.loadURL(devUrl)
  } else {
    await window.loadFile(join(import.meta.dirname, '../renderer/index.html'))
  }
}

app.whenReady().then(async () => {
  await createWindow()
  app.on('activate', () => {
    if (!BrowserWindow.getAllWindows().length) void createWindow()
  })
})

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit()
})
