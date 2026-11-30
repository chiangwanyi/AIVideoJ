<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import ShotCard from '../components/ShotCard.vue'
import ShotDialog from '../components/ShotDialog.vue'
import ShotDetail from './ShotDetail.vue'
import { api } from '../lib/api'
import { formatDuration } from '../lib/format'
import { toast } from '../lib/toast'
import type { CreateShotInput, Ratio, Shot } from '../lib/types'

const props = defineProps<{ projectId: number; defaultRatio: Ratio; shotId?: number }>()

const shots = ref<Shot[]>([])
const loading = ref(true)

async function load() {
  loading.value = true
  try {
    shots.value = await api.listShots(props.projectId)
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: load })
  } finally {
    loading.value = false
  }
}

onMounted(load)

// 从详情页返回时重新拉一次：详情里改了候选/提示词，列表的缓存就过期了
watch(
  () => props.shotId,
  (id) => {
    if (!id) void load()
  },
)

const stats = computed(() => {
  const ready = shots.value.filter((s) => s.takes.some((t) => t.isPrimary)).length
  // 有主版本就用真实片长，没有就退回计划时长 —— 和项目列表的算法保持一致
  const duration = shots.value.reduce((sum, s) => {
    const primary = s.takes.find((t) => t.isPrimary)
    return sum + (primary?.durationSec || s.durationSec || 0)
  }, 0)
  return { count: shots.value.length, ready, duration }
})

/* ---------- 新建（编辑走详情页） ---------- */

const editor = reactive({ open: false, busy: false, error: '' })

function openCreate() {
  Object.assign(editor, { open: true, busy: false, error: '' })
}

/** 卡片点击 → 详情页路由，不再开弹窗 */
function openDetail(shot: Shot) {
  location.hash = `#/p/${props.projectId}/shots/${shot.id}`
}

async function submitShot(payload: CreateShotInput) {
  editor.busy = true
  editor.error = ''
  try {
    const created = await api.createShot(props.projectId, payload)
    shots.value = [...shots.value, created]
    editor.open = false
    toast(`已创建「${created.name}」，从视频资源里挑一条挂成候选`, 'success')
  } catch (e) {
    editor.error = e instanceof Error ? e.message : String(e)
  } finally {
    editor.busy = false
  }
}

/* ---------- 拖拽排序 ---------- */

let dragFrom = -1
let orderChanged = false
const draggingId = ref(0)

function onDragStart(e: DragEvent, index: number) {
  dragFrom = index
  orderChanged = false
  draggingId.value = shots.value[index].id
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', String(shots.value[index].id))
  }
}

function onDragOver(e: DragEvent, index: number) {
  e.preventDefault()
  if (dragFrom < 0 || dragFrom === index || index >= shots.value.length) return
  const arr = shots.value
  const [moved] = arr.splice(dragFrom, 1)
  arr.splice(index, 0, moved)
  arr.forEach((s, i) => (s.position = i + 1))
  dragFrom = index
  orderChanged = true
}

async function onDragEnd() {
  const changed = orderChanged && dragFrom >= 0
  dragFrom = -1
  orderChanged = false
  draggingId.value = 0
  if (!changed) return

  try {
    shots.value = await api.reorderShots(
      props.projectId,
      shots.value.map((s) => s.id),
    )
    toast('分镜顺序已保存', 'success')
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
    await load()
  }
}

/**
 * 触屏上的排序入口：HTML5 拖拽在手机上不可用（长按会被当成滚动打断），
 * 所以卡片上另给「上移 / 下移」。逻辑和拖拽共用同一个 reorder 接口。
 */
async function moveShot(index: number, delta: number) {
  const to = index + delta
  if (to < 0 || to >= shots.value.length) return
  const before = shots.value
  const arr = shots.value.slice()
  const [moved] = arr.splice(index, 1)
  arr.splice(to, 0, moved)
  shots.value = arr.map((s, i) => ({ ...s, position: i + 1 }))
  try {
    shots.value = await api.reorderShots(
      props.projectId,
      shots.value.map((s) => s.id),
    )
    toast('分镜顺序已保存', 'success')
  } catch (e) {
    shots.value = before
    toast(e instanceof Error ? e.message : String(e), 'error')
  }
}
</script>

<template>
  <!-- 分镜详情是独立页面，不再盖弹窗 -->
  <ShotDetail
    v-if="shotId"
    :key="shotId"
    :project-id="projectId"
    :shot-id="shotId"
    :default-ratio="defaultRatio"
  />

  <div v-else>
    <div class="flex flex-wrap items-start gap-x-3 gap-y-2.5">
      <div class="min-w-0 flex-1 max-sm:basis-full">
        <h2 class="text-[15px] font-semibold tracking-tight text-fg">分镜</h2>
        <p class="mt-0.5 text-[11.5px] text-fg-subtle">
          <template v-if="stats.count">
            <span class="font-mono">{{ stats.count }}</span> 个分镜 · 已出片
            <span class="font-mono">{{ stats.ready }}</span> 个
            <template v-if="stats.duration > 0">
              · 预计成片 <span class="font-mono">{{ formatDuration(Math.round(stats.duration)) }}</span>
            </template>
            · 拖拽卡片调整成片顺序
          </template>
          <template v-else>一个分镜就是成片里的一个片段，顺序即成片顺序</template>
        </p>
      </div>
      <div
        class="ml-auto flex shrink-0 gap-2 max-sm:ml-0 max-sm:w-full max-sm:[&>*]:flex-1 max-sm:[&>*]:justify-center"
      >
        <a
          :href="`#/p/${projectId}/resources`"
          class="inline-flex h-[30px] items-center gap-1.5 rounded-lg border border-line bg-raised/60 px-3 text-[12.5px] text-fg transition hover:bg-raised"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
            <path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z" />
          </svg>
          视频资源
        </a>
        <button
          type="button"
          class="inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
          @click="openCreate"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round">
            <path d="M12 5v14M5 12h14" />
          </svg>
          新分镜
        </button>
      </div>
    </div>

    <div v-if="loading" class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(212px,1fr))] gap-3">
      <div v-for="i in 4" :key="i" class="aspect-[16/11] animate-pulse rounded-xl border border-line bg-panel/50" />
    </div>

    <div
      v-else-if="shots.length"
      class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(212px,1fr))] gap-3"
    >
      <div
        v-for="(s, i) in shots"
        :key="s.id"
        draggable="true"
        class="cursor-grab transition active:cursor-grabbing"
        :class="draggingId === s.id ? 'opacity-40' : ''"
        @dragstart="onDragStart($event, i)"
        @dragover="onDragOver($event, i)"
        @drop.prevent
        @dragend="onDragEnd"
      >
        <ShotCard
          :shot="s"
          :first="i === 0"
          :last="i === shots.length - 1"
          @open="openDetail(s)"
          @move="moveShot(i, $event)"
        />
      </div>
    </div>

    <div
      v-else
      class="mt-4 grid place-items-center gap-2 rounded-xl border border-dashed border-line px-6 py-14 text-center"
    >
      <div class="grid size-10 place-items-center rounded-xl border border-line text-fg-subtle">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 5h16v14H4zM8 5v14M16 5v14M4 9h4M4 15h4M16 9h4M16 15h4" />
        </svg>
      </div>
      <p class="text-[12.5px] text-fg-body">这个项目还没有分镜</p>
      <p class="text-[11.5px] text-fg-subtle">
        先建分镜，再把视频资源挂成候选；生成链路要等工作流模块
      </p>
      <button
        type="button"
        class="mt-1 inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
        @click="openCreate"
      >
        新建第一个分镜
      </button>
    </div>

    <p v-if="shots.length && !loading" class="mt-4 text-[11px] leading-relaxed text-fg-subtle">
      点卡片进详情页管理候选与提示词：同一分镜的多次产出沉淀为候选，切换主版本不覆盖文件；拖拽卡片调整顺序，顺序即合成顺序。
    </p>

    <ShotDialog
      :open="editor.open"
      mode="create"
      :default-ratio="defaultRatio"
      :submitting="editor.busy"
      :error="editor.error"
      @close="editor.open = false"
      @submit="submitShot"
    />
  </div>
</template>
