import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import { switchToMobileIfNeeded } from './mobile/detect'
import { setApiBase } from './lib/api'

// 嵌入式壳（Tauri / APK）里，前端由壳的资源协议提供，Go 后端在同一进程的
// loopback 端口上，两者不同源，相对路径 /api 会打空。浏览器里跑则什么都不改。
if ('__TAURI_INTERNALS__' in window) {
  setApiBase(import.meta.env.VITE_API_BASE || 'http://127.0.0.1:18080')
}

// 必须在挂载前判：等 App 起来再改 hash 会先闪一下桌面版
switchToMobileIfNeeded()

createApp(App).mount('#app')
