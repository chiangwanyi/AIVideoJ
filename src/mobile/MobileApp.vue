<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { PROJECT_TABS, type ProjectTab } from '../lib/types'
import MEditingClosed from './views/MEditingClosed.vue'
import MEditor from './views/MEditor.vue'
import MProjectHome from './views/MProjectHome.vue'
import MProjectList from './views/MProjectList.vue'
import { MOBILE_EDITING_ENABLED } from './editing'

/**
 * 移动端路由。和桌面共用一套 hash 规则，只是多一层 /m 前缀：
 * #/m                    项目列表
 * #/m/p/:id              项目概览
 * #/m/p/:id/:tab         资源 / 分镜 / 工作流 / 导出
 * #/m/p/:id/shots/:sid   分镜详情
 * #/m/p/:id/resources/:rid/edit  视频编辑器（全屏，不带底部导航）
 *
 * 移动端暂不开放剪辑（见 editing.ts），这个深链会落到「暂不开放」说明页，
 * 而不是挂 MEditor —— 后端那句「找不到 ffmpeg」是桌面端措辞，在手机上会误导。
 */
const hash = ref(location.hash)

const parts = computed(() => {
  const seg = hash.value.replace(/^#\/?/, '').split('/').filter(Boolean)
  return seg[0] === 'm' ? seg.slice(1) : []
})

const projectId = computed(() => {
  const id = Number(parts.value[1])
  return parts.value[0] === 'p' && Number.isInteger(id) && id > 0 ? id : 0
})

const isEditor = computed(() => {
  const p = parts.value
  return projectId.value > 0 && p[2] === 'resources' && Number(p[3]) > 0 && p[4] === 'edit'
})

const editorResourceId = computed(() => (isEditor.value ? Number(parts.value[3]) : 0))

const isProject = computed(() => projectId.value > 0 && !isEditor.value)

const tab = computed<ProjectTab>(() => {
  const t = parts.value[2] ?? ''
  return (PROJECT_TABS as readonly string[]).includes(t) ? (t as ProjectTab) : 'overview'
})

const shotId = computed(() => {
  if (tab.value !== 'shots') return 0
  const id = Number(parts.value[3])
  return Number.isInteger(id) && id > 0 ? id : 0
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
  <div class="m-app min-h-full">
    <MEditor
      v-if="isEditor && MOBILE_EDITING_ENABLED"
      :key="`edit-${projectId}-${editorResourceId}`"
      :project-id="projectId"
      :resource-id="editorResourceId"
    />
    <MEditingClosed v-else-if="isEditor" :key="`edit-closed-${projectId}`" :project-id="projectId" />
    <MProjectHome
      v-else-if="isProject"
      :key="`p-${projectId}`"
      :id="projectId"
      :tab="tab"
      :shot-id="shotId"
    />
    <MProjectList v-else />
  </div>
</template>
