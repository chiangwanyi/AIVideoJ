<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import MobileApp from './mobile/MobileApp.vue'
import ToastHost from './components/ToastHost.vue'
import ProjectListView from './views/ProjectListView.vue'
import ProjectView from './views/ProjectView.vue'
import SettingsView from './views/SettingsView.vue'
import { PROJECT_TABS, type ProjectTab } from './lib/types'

/**
 * 极简 hash 路由：项目列表 + 项目内子模块，先不引 vue-router。
 * #/                 项目列表
 * #/settings         全局设置（大模型接入等）
 * #/p/:id            项目概览
 * #/p/:id/:tab       项目子模块（resources / shots / workflows / export）
 * #/p/:id/shots/:sid 分镜详情页（独立页面，不再是弹窗）
 * #/m/...            移动端入口，路由结构与上面对齐，交给 MobileApp 自己解析
 * 等页面继续涨再换成正式路由。
 */
const hash = ref(location.hash)

/** 移动端是独立的一套视图，只按 hash 分流，不靠 UA 嗅探 */
const isMobileShell = computed(() => /^#\/m(\/|$)/.test(hash.value))

const route = computed(() => {
  const parts = hash.value.replace(/^#\/?/, '').split('/').filter(Boolean)
  if (parts[0] === 'settings') {
    return { name: 'settings' as const, id: 0, tab: 'overview' as ProjectTab, shotId: 0 }
  }
  if (parts[0] === 'p') {
    const id = Number(parts[1])
    if (Number.isInteger(id) && id > 0) {
      const tab = (PROJECT_TABS as readonly string[]).includes(parts[2] ?? '')
        ? (parts[2] as ProjectTab)
        : 'overview'
      const shotId = tab === 'shots' && Number(parts[3]) > 0 ? Number(parts[3]) : 0
      return { name: 'project' as const, id, tab, shotId }
    }
  }
  return { name: 'projects' as const, id: 0, tab: 'overview' as ProjectTab, shotId: 0 }
})

function sync() {
  hash.value = location.hash
  // 抽屉/全屏页切换时浏览器会保留滚动位置，落地先回顶更符合手机上的预期
  window.scrollTo(0, 0)
}

onMounted(() => {
  sync()
  window.addEventListener('hashchange', sync)
})
onUnmounted(() => window.removeEventListener('hashchange', sync))
</script>

<template>
  <MobileApp v-if="isMobileShell" />
  <SettingsView v-else-if="route.name === 'settings'" />
  <ProjectView
    v-else-if="route.name === 'project'"
    :key="route.id"
    :id="route.id"
    :tab="route.tab"
    :shot-id="route.shotId"
  />
  <ProjectListView v-else />
  <ToastHost />
</template>
