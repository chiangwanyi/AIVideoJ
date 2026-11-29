import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import { switchToMobileIfNeeded } from './mobile/detect'

// 必须在挂载前判：等 App 起来再改 hash 会先闪一下桌面版
switchToMobileIfNeeded()

createApp(App).mount('#app')
