<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import ProjectListView from './views/ProjectListView.vue'
import ProjectView from './views/ProjectView.vue'

/**
 * 极简 hash 路由：只有两个视图，先不引 vue-router。
 * 等页面涨到五个以上（镜头/素材/工作流/合成）再换成正式路由。
 */
const hash = ref(location.hash)

const route = computed(() => {
  const parts = hash.value.replace(/^#\/?/, '').split('/').filter(Boolean)
  if (parts[0] === 'p') {
    const id = Number(parts[1])
    if (Number.isInteger(id) && id > 0) return { name: 'project' as const, id }
  }
  return { name: 'projects' as const, id: 0 }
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
  <ProjectView v-if="route.name === 'project'" :key="route.id" :id="route.id" />
  <ProjectListView v-else />
</template>
