<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ShotCard from '../components/ShotCard.vue'
import ShotDetailDialog from '../components/ShotDetailDialog.vue'
import ShotDialog from '../components/ShotDialog.vue'
import { api } from '../lib/api'
import { formatDuration } from '../lib/format'
import type { CreateShotInput, Ratio, Resource, Shot } from '../lib/types'

const props = defineProps<{ projectId: number; defaultRatio: Ratio }>()

const shots = ref<Shot[]>([])
const videos = ref<Resource[]>([])
const loading = ref(true)
const error = ref('')
const notice = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [list, resources] = await Promise.all([
      api.listShots(props.projectId),
      api.listResources(props.projectId),
    ])
    shots.value = list
    videos.value = resources.filter((r) => r.kind === 'video')
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)

const stats = computed(() => {
  const ready = shots.value.filter((s) => s.takes.some((t) => t.isPrimary)).length
  // 有主版本就用真实片长，没有就退回计划时长 —— 和项目列表的算法保持一致
  const duration = shots.value.reduce((sum, s) => {
    const primary = s.takes.find((t) => t.isPrimary)
    return sum + (primary?.durationSec || s.durationSec || 0)
  }, 0)
  return { count: shots.value.length, ready, duration }
})

function replaceShot(updated: Shot) {
  const i = shots.value.findIndex((s) => s.id === updated.id)
  if (i >= 0) shots.value[i] = updated
}

/* ---------- 新建 / 编辑 ---------- */

const editor = reactive({
  open: false,
  mode: 'create' as 'create' | 'edit',
  shotId: 0,
  busy: false,
  error: '',
})

const editingShot = computed(() => shots.value.find((s) => s.id === editor.shotId) ?? null)

function openCreate() {
  Object.assign(editor, { open: true, mode: 'create', shotId: 0, busy: false, error: '' })
}

function openEdit(shot: Shot) {
  detail.open = false
  Object.assign(editor, { open: true, mode: 'edit', shotId: shot.id, busy: false, error: '' })
}

async function submitShot(payload: CreateShotInput) {
  editor.busy = true
  editor.error = ''
  try {
    if (editor.mode === 'edit' && editor.shotId) {
      const updated = await api.updateShot(props.projectId, editor.shotId, payload)
      replaceShot(updated)
      editor.open = false
      // 从详情里点「编辑」的，保存后回到详情，省得用户再点一次卡片
      detail.open = true
      detail.shotId = updated.id
      notice.value = `已更新「${updated.name}」`
    } else {
      const created = await api.createShot(props.projectId, payload)
      shots.value = [...shots.value, created]
      editor.open = false
      notice.value = `已创建「${created.name}」，从视频资源里挑一条挂成候选`
    }
  } catch (e) {
    editor.error = e instanceof Error ? e.message : String(e)
  } finally {
    editor.busy = false
  }
}

/* ---------- 详情 / 候选 ---------- */

const detail = reactive({ open: false, shotId: 0, busy: false, error: '' })

const detailShot = computed(() => shots.value.find((s) => s.id === detail.shotId) ?? null)

function openDetail(shot: Shot) {
  Object.assign(detail, { open: true, shotId: shot.id, busy: false, error: '' })
}

async function runDetail(action: () => Promise<Shot>, okText: string) {
  detail.busy = true
  detail.error = ''
  try {
    const updated = await action()
    replaceShot(updated)
    notice.value = okText
  } catch (e) {
    detail.error = e instanceof Error ? e.message : String(e)
  } finally {
    detail.busy = false
  }
}

function onAddTake(payload: { resourceId: number; seed: number | null; note: string }) {
  if (!detailShot.value) return
  const sid = detailShot.value.id
  void runDetail(() => api.addShotTake(props.projectId, sid, payload), '已添加候选')
}

function onSetPrimary(takeId: number) {
  if (!detailShot.value) return
  const sid = detailShot.value.id
  void runDetail(() => api.setPrimaryTake(props.projectId, sid, takeId), '已切换主版本')
}

function onRemoveTake(takeId: number) {
  if (!detailShot.value) return
  const sid = detailShot.value.id
  void runDetail(() => api.deleteShotTake(props.projectId, sid, takeId), '已移除候选（资源文件保留）')
}

/* ---------- 删除镜头 ---------- */

const removing = reactive({ open: false, shotId: 0, busy: false, error: '' })

const removingShot = computed(() => shots.value.find((s) => s.id === removing.shotId) ?? null)

function askRemove() {
  if (!detailShot.value) return
  const shot = detailShot.value
  detail.open = false
  Object.assign(removing, { open: true, shotId: shot.id, busy: false, error: '' })
}

async function confirmRemove() {
  removing.busy = true
  removing.error = ''
  try {
    await api.deleteShot(props.projectId, removing.shotId)
    // 删完序号会重排，直接整表拉一次比前端自己算靠谱
    shots.value = await api.listShots(props.projectId)
    removing.open = false
    notice.value = '镜头已删除，候选记录一并清掉，视频文件还在资源里'
  } catch (e) {
    removing.error = e instanceof Error ? e.message : String(e)
    removing.busy = false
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
    notice.value = '镜头顺序已保存'
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
    await load()
  }
}
</script>

<template>
  <div>
    <div class="flex items-start gap-3">
      <div class="min-w-0">
        <h2 class="text-[15px] font-semibold tracking-tight text-zinc-100">镜头</h2>
        <p class="mt-0.5 text-[11.5px] text-zinc-500">
          <template v-if="stats.count">
            <span class="font-mono">{{ stats.count }}</span> 个镜头 · 已出片
            <span class="font-mono">{{ stats.ready }}</span> 个
            <template v-if="stats.duration > 0">
              · 预计成片 <span class="font-mono">{{ formatDuration(Math.round(stats.duration)) }}</span>
            </template>
            · 拖拽卡片调整成片顺序
          </template>
          <template v-else>一个镜头就是成片里的一个片段，顺序即成片顺序</template>
        </p>
      </div>
      <div class="ml-auto flex shrink-0 gap-2">
        <a
          :href="`#/p/${projectId}/resources`"
          class="inline-flex h-[30px] items-center gap-1.5 rounded-lg border border-white/10 bg-zinc-800/60 px-3 text-[12.5px] text-zinc-200 transition hover:bg-zinc-800"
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
          新镜头
        </button>
      </div>
    </div>

    <p v-if="error" class="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-rose-300">
      {{ error }}
      <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
    </p>
    <p v-else-if="notice" class="mt-3 rounded-lg border border-emerald-500/25 bg-emerald-500/[0.06] px-3 py-2 text-[12px] text-emerald-300">
      {{ notice }}
    </p>

    <div v-if="loading" class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(212px,1fr))] gap-3">
      <div v-for="i in 4" :key="i" class="aspect-[16/11] animate-pulse rounded-xl border border-white/[0.06] bg-zinc-900/50" />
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
        <ShotCard :shot="s" @open="openDetail(s)" />
      </div>
    </div>

    <div
      v-else
      class="mt-4 grid place-items-center gap-2 rounded-xl border border-dashed border-white/10 px-6 py-14 text-center"
    >
      <div class="grid size-10 place-items-center rounded-xl border border-white/10 text-zinc-600">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 5h16v14H4zM8 5v14M16 5v14M4 9h4M4 15h4M16 9h4M16 15h4" />
        </svg>
      </div>
      <p class="text-[12.5px] text-zinc-300">这个项目还没有镜头</p>
      <p class="text-[11.5px] text-zinc-500">
        先建镜头，再把视频资源挂成候选；生成链路要等工作流模块
      </p>
      <button
        type="button"
        class="mt-1 inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
        @click="openCreate"
      >
        新建第一个镜头
      </button>
    </div>

    <p v-if="shots.length && !loading" class="mt-4 text-[11px] leading-relaxed text-zinc-600">
      点卡片管理候选：同一镜头的多次产出沉淀为候选，切换主版本不覆盖文件；拖拽卡片调整顺序，顺序即合成顺序。
    </p>

    <ShotDialog
      :open="editor.open"
      :mode="editor.mode"
      :shot="editingShot"
      :default-ratio="defaultRatio"
      :submitting="editor.busy"
      :error="editor.error"
      @close="editor.open = false"
      @submit="submitShot"
    />

    <ShotDetailDialog
      :open="detail.open"
      :shot="detailShot"
      :videos="videos"
      :busy="detail.busy"
      :error="detail.error"
      @close="detail.open = false"
      @edit="detailShot && openEdit(detailShot)"
      @remove="askRemove"
      @add-take="onAddTake"
      @set-primary="onSetPrimary"
      @remove-take="onRemoveTake"
    />

    <ConfirmDialog
      :open="removing.open"
      title="删除镜头"
      :message="`「${removingShot?.name ?? ''}」及其 ${removingShot?.takes.length ?? 0} 条候选记录会被删除；视频文件仍保留在资源里。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
