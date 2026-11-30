<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import ToastHost from './components/ToastHost.vue'
import ProjectListView from './views/ProjectListView.vue'
import ProjectView from './views/ProjectView.vue'
import AssetLibraryView from './views/AssetLibraryView.vue'
import SettingsView from './views/SettingsView.vue'
import { isSettingsSection, readStoredSection, type SettingsSection } from './lib/nav'
import { startComfyTaskWatch, stopComfyTaskWatch } from './lib/comfyTasks'
import { PROJECT_TABS, type ProjectTab } from './lib/types'

/**
 * 极简 hash 路由：项目列表 + 项目内子模块，先不引 vue-router。
 * #/                   首页：左侧边栏（项目 / 素材 / 大模型 / ComfyUI / Agent SKILL / 通用配置）
 * #/assets             素材库（全局）
 * #/settings           设置页，落到上次停留的分区
 * #/settings/:section  设置页指定分区（llm / comfyui / skill / general）
 * #/p/:id            项目概览
 * #/p/:id/:tab       项目子模块（resources / shots / workflows / export）
 * #/p/:id/shots/:sid 分镜详情页（独立页面，不再是弹窗）
 * 等页面继续涨再换成正式路由。
 */
const hash = ref(location.hash)

const parts = computed(() => hash.value.replace(/^#\/?/, '').split('/').filter(Boolean))

const route = computed(() => {
  const seg = parts.value
  if (seg[0] === 'settings') {
    return { name: 'settings' as const, id: 0, tab: 'overview' as ProjectTab, shotId: 0 }
  }
  if (seg[0] === 'assets') {
    return { name: 'assets' as const, id: 0, tab: 'overview' as ProjectTab, shotId: 0 }
  }
  if (seg[0] === 'p') {
    const id = Number(seg[1])
    if (Number.isInteger(id) && id > 0) {
      const tab = (PROJECT_TABS as readonly string[]).includes(seg[2] ?? '')
        ? (seg[2] as ProjectTab)
        : 'overview'
      const shotId = tab === 'shots' && Number(seg[3]) > 0 ? Number(seg[3]) : 0
      return { name: 'project' as const, id, tab, shotId }
    }
  }
  return { name: 'projects' as const, id: 0, tab: 'overview' as ProjectTab, shotId: 0 }
})

/** 设置页分区：路由里没写就回落到上次停留的那个 */
const settingsSection = computed<SettingsSection>(() =>
  isSettingsSection(parts.value[1]) ? parts.value[1] : readStoredSection(),
)

function sync() {
  hash.value = location.hash
  // 全屏页切换时浏览器会保留滚动位置，落地先回顶更符合预期
  window.scrollTo(0, 0)
}

onMounted(() => {
  sync()
  window.addEventListener('hashchange', sync)
  // 出图任务的轮询挂在全站：切到别的页面也照样知道任务跑完没有
  startComfyTaskWatch()
})
onUnmounted(() => {
  window.removeEventListener('hashchange', sync)
  stopComfyTaskWatch()
})
</script>

<template>
  <SettingsView v-if="route.name === 'settings'" :section="settingsSection" />
  <AssetLibraryView v-else-if="route.name === 'assets'" />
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
