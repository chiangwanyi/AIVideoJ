<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../lib/api'
import { formatDuration } from '../../lib/format'
import { RATIOS, SHOT_TYPES, SHOT_TYPE_META, type CreateShotInput, type Ratio, type Shot, type ShotType } from '../../lib/types'
import MSheet from '../components/MSheet.vue'
import MShotDetail from './MShotDetail.vue'

const props = defineProps<{ projectId: number; shotId: number; defaultRatio: Ratio }>()

const shots = ref<Shot[]>([])
const loading = ref(true)
const error = ref('')
const notice = ref('')
const sorting = ref(false)
const moving = ref(false)

async function load() {
  loading.value = true
  error.value = ''
  try {
    shots.value = await api.listShots(props.projectId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)

// 从详情页返回时补一次：详情里改了候选/提示词，列表缓存就过期了
watch(
  () => props.shotId,
  (id) => {
    if (!id) void load()
  },
)

const stats = computed(() => {
  const ready = shots.value.filter((s) => s.takes.some((t) => t.isPrimary)).length
  const duration = shots.value.reduce((sum, s) => {
    const primary = s.takes.find((t) => t.isPrimary)
    return sum + (primary?.durationSec || s.durationSec || 0)
  }, 0)
  return { count: shots.value.length, ready, duration }
})

/* ---------- 新建 ---------- */

const form = reactive({
  open: false,
  name: '',
  shotType: 'T2VA' as ShotType,
  ratio: '16:9' as Ratio,
  duration: '',
  note: '',
  busy: false,
  error: '',
})

function openCreate() {
  Object.assign(form, {
    open: true,
    name: '',
    shotType: 'T2VA',
    ratio: props.defaultRatio,
    duration: '',
    note: '',
    busy: false,
    error: '',
  })
}

async function submitShot() {
  const name = form.name.trim()
  if (!name) {
    form.error = '分镜名称不能为空'
    return
  }
  if (name.length > 80) {
    form.error = '分镜名称不能超过 80 字'
    return
  }
  let sec = 0
  if (form.duration.trim()) {
    const v = Number(form.duration)
    if (!Number.isFinite(v) || v < 0 || v > 600) {
      form.error = '计划时长只接受 0 ~ 600 秒'
      return
    }
    sec = v
  }

  form.busy = true
  form.error = ''
  const payload: CreateShotInput = {
    name,
    shotType: form.shotType,
    ratio: form.ratio,
    durationSec: sec,
    note: form.note.trim(),
  }
  try {
    const created = await api.createShot(props.projectId, payload)
    shots.value = [...shots.value, created]
    form.open = false
    notice.value = `已创建「${created.name}」，进详情页把它挂成候选`
  } catch (e) {
    form.error = e instanceof Error ? e.message : String(e)
  } finally {
    form.busy = false
  }
}

/* ---------- 排序：手机上不搞拖拽，改上下移 ---------- */

async function move(index: number, dir: -1 | 1) {
  const to = index + dir
  if (to < 0 || to >= shots.value.length || moving.value) return
  const arr = [...shots.value]
  const [item] = arr.splice(index, 1)
  arr.splice(to, 0, item)
  shots.value = arr
  moving.value = true
  try {
    shots.value = await api.reorderShots(
      props.projectId,
      arr.map((s) => s.id),
    )
    notice.value = '分镜顺序已保存'
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
    await load()
  } finally {
    moving.value = false
  }
}

function openDetail(s: Shot) {
  location.hash = `#/m/p/${props.projectId}/shots/${s.id}`
}

const no = (pos: number) => `SH${String(pos).padStart(2, '0')}`

function shotDuration(s: Shot) {
  const d = s.takes.find((t) => t.isPrimary)?.durationSec || s.durationSec
  return d > 0 ? `${Number(d.toFixed(1))}s` : ''
}
</script>

<template>
  <MShotDetail
    v-if="shotId"
    :key="shotId"
    :project-id="projectId"
    :shot-id="shotId"
    :default-ratio="defaultRatio"
  />

  <div v-else class="flex flex-col gap-3">
    <div class="flex items-start gap-2">
      <div class="min-w-0 flex-1">
        <h2 class="text-[16px] font-semibold tracking-tight text-fg">分镜</h2>
        <p class="mt-0.5 text-[11.5px] leading-relaxed text-fg-subtle">
          <template v-if="stats.count">
            {{ stats.count }} 个 · 已出片 {{ stats.ready }} 个
            <template v-if="stats.duration > 0">· {{ formatDuration(Math.round(stats.duration)) }}</template>
          </template>
          <template v-else>一个分镜就是成片里的一个片段，顺序即成片顺序</template>
        </p>
      </div>
      <button
        v-if="shots.length > 1"
        type="button"
        class="h-9 shrink-0 rounded-full border px-3 text-[12.5px] active:bg-raised"
        :class="sorting ? 'border-violet-500/50 bg-violet-500/15 text-fg' : 'border-line bg-raised/60 text-fg'"
        @click="sorting = !sorting"
      >
        {{ sorting ? '完成' : '排序' }}
      </button>
      <button
        type="button"
        class="h-9 shrink-0 rounded-full bg-violet-600 px-3.5 text-[12.5px] font-medium text-white active:bg-violet-500"
        @click="openCreate"
      >
        新分镜
      </button>
    </div>

    <p v-if="error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2.5 text-[12px] text-danger">
      {{ error }}
      <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
    </p>
    <p v-else-if="notice" class="rounded-xl border border-emerald-500/25 bg-emerald-500/[0.06] px-3 py-2.5 text-[12px] text-success">
      {{ notice }}
    </p>

    <div v-if="loading" class="flex flex-col gap-2.5">
      <div v-for="i in 4" :key="i" class="h-[84px] animate-pulse rounded-2xl border border-line bg-panel/50" />
    </div>

    <div v-else-if="shots.length" class="flex flex-col gap-2.5">
      <div
        v-for="(s, i) in shots"
        :key="s.id"
        class="flex items-center gap-3 rounded-2xl border border-line bg-panel/60 p-2"
      >
        <div class="relative size-[74px] shrink-0 overflow-hidden rounded-xl bg-canvas/80" @click="openDetail(s)">
          <video
            v-if="s.takes.find((t) => t.isPrimary)"
            :src="`${s.takes.find((t) => t.isPrimary)!.url}#t=0.1`"
            preload="metadata"
            muted
            playsinline
            class="pointer-events-none size-full object-cover"
          />
          <div v-else class="grid size-full place-content-center justify-items-center gap-1">
            <span class="font-mono text-[10px] text-fg-subtle">{{ no(s.position) }}</span>
            <span class="text-[9.5px] text-fg-faint">无候选</span>
          </div>
          <span
            v-if="shotDuration(s)"
            class="absolute bottom-1 right-1 rounded bg-black/65 px-1 font-mono text-[9px] text-white/85"
          >
            {{ shotDuration(s) }}
          </span>
        </div>

        <div class="min-w-0 flex-1" @click="openDetail(s)">
          <div class="flex items-center gap-1.5">
            <span class="font-mono text-[10.5px] text-fg-subtle">{{ no(s.position) }}</span>
            <p class="truncate text-[13.5px] text-fg">{{ s.name }}</p>
          </div>
          <p class="mt-1 flex items-center gap-1.5 text-[11px] text-fg-subtle">
            <span class="rounded bg-soft px-1 py-px font-mono text-[10px] text-fg-muted">{{ s.shotType }}</span>
            <span class="truncate">{{ SHOT_TYPE_META[s.shotType]?.label ?? '' }}</span>
            <span class="text-fg-faint">·</span>
            <span>{{ s.takes.length ? `${s.takes.length} 候选` : '无候选' }}</span>
          </p>
          <p class="mt-1 flex items-center gap-1">
            <span
              class="size-2.5 rounded-sm"
              :class="
                s.takes.some((t) => t.isPrimary)
                  ? 'bg-gradient-to-br from-violet-500 to-cyan-400'
                  : s.takes.length
                    ? 'bg-amber-500/70'
                    : 'border border-line-strong bg-soft'
              "
            />
            <span class="text-[10.5px] text-fg-subtle">
              {{ s.takes.some((t) => t.isPrimary) ? '已出片' : s.takes.length ? '待选主版本' : '待生成' }}
            </span>
          </p>
        </div>

        <div v-if="sorting" class="flex shrink-0 flex-col">
          <button
            type="button"
            class="grid size-9 place-items-center rounded-lg text-fg-muted active:bg-soft disabled:opacity-25"
            :disabled="i === 0"
            aria-label="上移"
            @click="move(i, -1)"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <path d="M6 14l6-6 6 6" />
            </svg>
          </button>
          <button
            type="button"
            class="grid size-9 place-items-center rounded-lg text-fg-muted active:bg-soft disabled:opacity-25"
            :disabled="i === shots.length - 1"
            aria-label="下移"
            @click="move(i, 1)"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <path d="M6 10l6 6 6-6" />
            </svg>
          </button>
        </div>
        <svg
          v-else
          class="mr-1 shrink-0 text-fg-faint"
          width="15"
          height="15"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.9"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M9 5l7 7-7 7" />
        </svg>
      </div>
    </div>

    <div v-else class="grid place-items-center gap-2 rounded-2xl border border-dashed border-line px-5 py-14 text-center">
      <p class="text-[13.5px] text-fg-body">这个项目还没有分镜</p>
      <p class="text-[12px] leading-relaxed text-fg-subtle">先建分镜，再把视频资源挂成候选</p>
      <button
        type="button"
        class="mt-1 h-10 rounded-xl bg-violet-600 px-4 text-[13.5px] font-medium text-white active:bg-violet-500"
        @click="openCreate"
      >
        新建第一个分镜
      </button>
    </div>

    <p v-if="shots.length && sorting" class="text-[11.5px] leading-relaxed text-fg-subtle">
      用 ↑ ↓ 调整顺序，顺序即合成顺序，改完立即保存。
    </p>

    <!-- 新建分镜 -->
    <MSheet :open="form.open" title="新建分镜" desc="类型决定生成时走哪套模板、需要哪些输入素材" @close="form.open = false">
      <div class="flex flex-col gap-4">
        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">名称 <i class="text-brand">*</i></span>
          <input
            v-model="form.name"
            maxlength="80"
            placeholder="例如：雨夜港口横移"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>

        <div>
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">分镜类型</span>
          <div class="flex gap-1 rounded-xl border border-line bg-canvas p-1">
            <button
              v-for="t in SHOT_TYPES"
              :key="t"
              type="button"
              class="h-9 flex-1 rounded-lg text-[12px] transition"
              :class="form.shotType === t ? 'bg-raised text-fg' : 'text-fg-subtle'"
              @click="form.shotType = t"
            >
              {{ t }}
            </button>
          </div>
          <p class="mt-1.5 text-[11px] leading-relaxed text-fg-subtle">{{ SHOT_TYPE_META[form.shotType].hint }}</p>
        </div>

        <div>
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">画面比例</span>
          <div class="flex gap-1 rounded-xl border border-line bg-canvas p-1">
            <button
              v-for="r in RATIOS"
              :key="r"
              type="button"
              class="h-9 flex-1 rounded-lg text-[12.5px] transition"
              :class="form.ratio === r ? 'bg-raised text-fg' : 'text-fg-subtle'"
              @click="form.ratio = r"
            >
              {{ r }}
            </button>
          </div>
        </div>

        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">计划时长（秒）</span>
          <input
            v-model="form.duration"
            type="number"
            inputmode="decimal"
            min="0"
            max="600"
            step="0.1"
            placeholder="留空表示不限"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>

        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">备注</span>
          <textarea
            v-model="form.note"
            rows="3"
            maxlength="500"
            placeholder="剪辑意图、转场、参考片等（可选）"
            class="w-full resize-y rounded-xl border border-line bg-canvas px-3 py-2.5 text-[16px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>

        <p v-if="form.error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-danger">
          {{ form.error }}
        </p>
      </div>

      <template #footer>
        <div class="flex gap-2">
          <button
            type="button"
            class="h-11 flex-1 rounded-xl border border-line bg-raised/60 text-[14.5px] text-fg active:bg-raised"
            @click="form.open = false"
          >
            取消
          </button>
          <button
            type="button"
            :disabled="form.busy"
            class="h-11 flex-1 rounded-xl bg-violet-600 text-[14.5px] font-medium text-white active:bg-violet-500 disabled:bg-raised disabled:text-fg-subtle"
            @click="submitShot"
          >
            {{ form.busy ? '保存中…' : '创建分镜' }}
          </button>
        </div>
      </template>
    </MSheet>
  </div>
</template>
