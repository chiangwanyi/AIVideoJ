<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import ProjectListView from './views/ProjectListView.vue'
import ProjectView from './views/ProjectView.vue'
import { PROJECT_TABS, type ProjectTab } from './lib/types'

/**
 * 极简 hash 路由：项目列表 + 项目内子模块，先不引 vue-router。
 * #/                 项目列表
 * #/p/:id            项目概览
 * #/p/:id/:tab       项目子模块（resources / shots / workflows / export）
 * #/p/:id/shots/:sid 分镜详情页（独立页面，不再是弹窗）
 * 等页面继续涨再换成正式路由。
 */
const hash = ref(location.hash)

const route = computed(() => {
  const parts = hash.value.replace(/^#\/?/, '').split('/').filter(Boolean)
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
  window.scrollTo(0, 0)
}

onMounted(() => {
  sync()
  window.addEventListener('hashchange', sync)
})
onUnmounted(() => window.removeEventListener('hashchange', sync))
</script>

<template>
  <ProjectView
    v-if="route.name === 'project'"
    :key="route.id"
    :id="route.id"
    :tab="route.tab"
    :shot-id="route.shotId"
  />
  <ProjectListView v-else />
</template>
