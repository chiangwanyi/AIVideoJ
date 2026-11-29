<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api, filmstripURL, resourceFileURL } from '../../lib/api'
import { formatBytes, formatTimecode, parseTimecode } from '../../lib/format'
import { kindLabel } from '../../lib/resource'
import type { EditJob, MediaInfo, Resource } from '../../lib/types'
import MConfirm from '../components/MConfirm.vue'
import MTimeline from '../components/MTimeline.vue'

/**
 * 移动端视频编辑器。和桌面同一个后端（ffmpeg 任务 + 轮询），
 * 但交互按触屏重做：播放区上移、控制键 44px、时间轴手柄加宽。
 */
const props = defineProps<{ projectId: number; resourceId: number }>()

const resource = ref<Resource | null>(null)
const info = ref<MediaInfo | null>(null)
const loading = ref(true)
const loadError = ref('')

const video = ref<HTMLVideoElement | null>(null)
const current = ref(0)
const playing = ref(false)
const strip = ref('')
const stripError = ref(false)

const inPoint = ref(0)
const outPoint = ref(0)

const duration = computed(() => info.value?.duration ?? 0)
const fps = computed(() => info.value?.fps ?? 30)
const hasAudio = computed(() => !!info.value?.hasAudio)
const rangeSec = computed(() => Math.max(0, outPoint.value - inPoint.value))

let raf = 0

function loop() {
  const v = video.value
  if (v) {
    if (Math.abs(v.currentTime - current.value) > 0.0005) current.value = v.currentTime
    if (playing.value && rangeSec.value > 0.05 && v.currentTime >= outPoint.value - 0.02) {
      v.currentTime = inPoint.value
    }
  }
  raf = requestAnimationFrame(loop)
}

async function togglePlay() {
  const v = video.value
  if (!v) return
  if (v.paused) {
    if (v.currentTime < inPoint.value - 0.01 || v.currentTime > outPoint.value - 0.01) {
      v.currentTime = inPoint.value
    }
    try {
      await v.play()
    } catch {
      // 自动播放被拦，按钮状态由 play/pause 事件修正
    }
  } else {
    v.pause()
  }
}

function seek(t: number) {
  const v = video.value
  const clamped = Math.min(duration.value, Math.max(0, t))
  if (v) v.currentTime = clamped
  current.value = clamped
}

function stepFrame(dir: number) {
  video.value?.pause()
  const next = current.value + dir / fps.value
  seek(next < 0 ? 0 : next)
}

function setIn(t: number) {
  inPoint.value = Math.min(Math.max(0, t), Math.max(0, outPoint.value - 1 / fps.value))
}

function setOut(t: number) {
  outPoint.value = Math.max(Math.min(duration.value, t), inPoint.value + 1 / fps.value)
}

function markIn() {
  setIn(current.value)
}

function markOut() {
  setOut(current.value)
}

function resetRange() {
  inPoint.value = 0
  outPoint.value = duration.value
}

/* ---------- 时间码输入 ---------- */

const inText = ref(formatTimecode(0))
const outText = ref(formatTimecode(0))
const editing = ref<'in' | 'out' | ''>('')

watch(inPoint, (v) => {
  if (editing.value !== 'in') inText.value = formatTimecode(v)
})
watch(outPoint, (v) => {
  if (editing.value !== 'out') outText.value = formatTimecode(v)
})

function commit(which: 'in' | 'out') {
  editing.value = ''
  const parsed = parseTimecode(which === 'in' ? inText.value : outText.value)
  if (parsed === null) {
    inText.value = formatTimecode(inPoint.value)
    outText.value = formatTimecode(outPoint.value)
    return
  }
  if (which === 'in') setIn(parsed)
  else setOut(parsed)
  inText.value = formatTimecode(inPoint.value)
  outText.value = formatTimecode(outPoint.value)
}

/* ---------- 加载 ---------- */

function loadStrip(id: number) {
  const url = filmstripURL(props.projectId, id, 16, 120)
  const probe = new Image()
  probe.onload = () => {
    strip.value = url
    stripError.value = false
  }
  probe.onerror = () => {
    stripError.value = true
  }
  probe.src = url
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const list = await api.listResources(props.projectId)
    const found = list.find((r) => r.id === props.resourceId) ?? null
    if (!found) throw new Error('这个资源不存在或已被删除')
    if (found.kind !== 'video') throw new Error('只有视频资源能进编辑器')
    resource.value = found

    const m = await api.getResourceMedia(props.projectId, found.id)
    info.value = m
    inPoint.value = 0
    outPoint.value = m.duration
    inText.value = formatTimecode(0)
    outText.value = formatTimecode(m.duration)
    loadStrip(found.id)
  } catch (e) {
    loadError.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  raf = requestAnimationFrame(loop)
  void load()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(raf)
  stopPoll()
  video.value?.pause()
})

/* ---------- 三个操作 ---------- */

const tab = ref<'clip' | 'frame' | 'audio'>('clip')
const name = ref('')
const job = ref<EditJob | null>(null)
const result = ref<Resource | null>(null)
const opError = ref('')

const busy = computed(() => job.value?.status === 'queued' || job.value?.status === 'running')
const percent = computed(() => Math.round((job.value?.progress ?? 0) * 100))

let pollTimer: number | undefined

function stopPoll() {
  if (pollTimer !== undefined) {
    window.clearTimeout(pollTimer)
    pollTimer = undefined
  }
}

function pollJob(id: string) {
  stopPoll()
  pollTimer = window.setTimeout(async () => {
    try {
      const j = await api.getJob(id)
      job.value = j
      if (j.status === 'done') {
        result.value = j.resource ?? null
        return
      }
      if (j.status === 'failed') return
      pollJob(id)
    } catch (e) {
      opError.value = e instanceof Error ? e.message : String(e)
      job.value = null
    }
  }, 350)
}

async function run(kind: 'clip' | 'frame' | 'audio') {
  const r = resource.value
  if (!r || busy.value) return
  opError.value = ''
  result.value = null

  const trimmed = name.value.trim()
  const payload = trimmed ? { name: trimmed } : {}

  try {
    if (kind === 'frame') {
      job.value = await api.extractFrame(props.projectId, r.id, {
        time: Math.min(current.value, Math.max(0, duration.value - 0.001)),
        ...payload,
      })
    } else if (kind === 'audio') {
      job.value = await api.extractAudio(props.projectId, r.id, {
        start: inPoint.value,
        end: outPoint.value,
        ...payload,
      })
    } else {
      job.value = await api.clipResource(props.projectId, r.id, {
        start: inPoint.value,
        end: outPoint.value,
        ...payload,
      })
    }
    pollJob(job.value.id)
  } catch (e) {
    opError.value = e instanceof Error ? e.message : String(e)
    job.value = null
  }
}

/* ---------- 退出 ---------- */

const leaving = reactive({ open: false })

function backHref() {
  return `#/m/p/${props.projectId}/resources`
}

function requestExit() {
  if (busy.value) {
    leaving.open = true
    return
  }
  video.value?.pause()
  location.hash = backHref()
}

/** 确认放弃：停掉轮询再走，别让已经跑完的任务把结果吐到卸载后的组件上 */
function forceExit() {
  leaving.open = false
  stopPoll()
  video.value?.pause()
  location.hash = backHref()
}

const tabs: { key: 'clip' | 'frame' | 'audio'; label: string }[] = [
  { key: 'clip', label: '截取片段' },
  { key: 'frame', label: '抽取帧' },
  { key: 'audio', label: '提音频' },
]

const resolutionText = computed(() => (info.value ? `${info.value.width}×${info.value.height}` : '—'))

const placeholderName = computed(() => {
  const base = resource.value?.name.replace(/\.[^.]+$/, '') ?? '视频'
  if (tab.value === 'frame') return `${base} · 帧 ${formatTimecode(current.value)}`
  const tag = tab.value === 'audio' ? '音频' : '片段'
  return `${base} · ${tag} ${formatTimecode(inPoint.value)}-${formatTimecode(outPoint.value, false)}`
})
</script>

<template>
  <div class="flex min-h-full flex-col">
    <header class="sticky top-0 z-20 border-b border-line bg-canvas/95 pt-[env(safe-area-inset-top)] backdrop-blur-md">
      <div class="flex h-12 items-center gap-2 px-2">
        <button
          type="button"
          class="flex h-10 shrink-0 items-center gap-1 rounded-full px-2 text-[13px] text-fg-body active:bg-soft"
          @click="requestExit"
        >
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
            <path d="M15 5l-7 7 7 7" />
          </svg>
          退出
        </button>
        <div class="min-w-0 flex-1">
          <p class="truncate text-[13px] text-fg">{{ resource?.name ?? '编辑器' }}</p>
          <p class="truncate text-[10px] text-fg-subtle">
            <template v-if="info">{{ resolutionText }} · {{ info.fps.toFixed(2) }}fps · {{ formatBytes(resource?.size ?? 0) }}</template>
            <template v-else-if="resource">{{ kindLabel(resource.kind) }}</template>
          </p>
        </div>
      </div>
    </header>

    <div v-if="loading" class="grid flex-1 place-items-center px-6 py-20 text-[13px] text-fg-muted">
      正在读取媒体信息…
    </div>

    <div v-else-if="loadError" class="px-4 py-10 text-center">
      <p class="text-[14px] text-fg">这个视频打不开编辑器</p>
      <p class="mt-2 rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2.5 text-left text-[12px] leading-relaxed text-danger">
        {{ loadError }}
      </p>
      <p class="mt-2 text-[11.5px] leading-relaxed text-fg-subtle">
        编辑依赖服务端 ffmpeg / ffprobe；可用
        <span class="font-mono text-fg-muted">AIVIDEOJ_FFMPEG</span> /
        <span class="font-mono text-fg-muted">AIVIDEOJ_FFPROBE</span> 指定二进制路径。
      </p>
      <div class="mt-4 flex justify-center gap-2">
        <a :href="backHref()" class="flex h-10 items-center rounded-xl border border-line px-4 text-[13px] text-fg active:bg-soft">
          返回资源
        </a>
        <button type="button" class="h-10 rounded-xl bg-violet-600 px-4 text-[13px] text-white active:bg-violet-500" @click="load">
          重试
        </button>
      </div>
    </div>

    <template v-else-if="resource">
      <!-- 播放区 -->
      <div class="relative bg-black" @click="togglePlay">
        <video
          ref="video"
          :src="resource.url"
          preload="auto"
          playsinline
          class="mx-auto block max-h-[38vh] w-full bg-black object-contain"
          @play="playing = true"
          @pause="playing = false"
        />
        <div
          v-if="!playing"
          class="pointer-events-none absolute inset-0 grid place-items-center"
        >
          <span class="grid size-14 place-items-center rounded-full border border-white/25 bg-black/45 backdrop-blur-sm">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" class="translate-x-0.5 text-white">
              <path d="M8 5.5v13l11-6.5z" />
            </svg>
          </span>
        </div>
      </div>

      <!-- 传输控制 -->
      <div class="flex items-center gap-1.5 border-b border-line px-3 py-2">
        <button
          type="button"
          class="grid size-10 shrink-0 place-items-center rounded-xl bg-violet-600 text-white active:bg-violet-500"
          :aria-label="playing ? '暂停' : '播放'"
          @click="togglePlay"
        >
          <svg v-if="playing" width="15" height="15" viewBox="0 0 24 24" fill="currentColor">
            <path d="M7 5h4v14H7zM13 5h4v14h-4z" />
          </svg>
          <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="currentColor">
            <path d="M8 5.5v13l11-6.5z" />
          </svg>
        </button>

        <button
          type="button"
          class="grid size-10 shrink-0 place-items-center rounded-xl text-fg-muted active:bg-soft"
          aria-label="上一帧"
          @click="stepFrame(-1)"
        >
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
            <path d="M8 6v12M18 6l-7 6 7 6z" />
          </svg>
        </button>
        <button
          type="button"
          class="grid size-10 shrink-0 place-items-center rounded-xl text-fg-muted active:bg-soft"
          aria-label="下一帧"
          @click="stepFrame(1)"
        >
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
            <path d="M16 6v12M6 6l7 6-7 6z" />
          </svg>
        </button>

        <div class="ml-auto flex items-baseline gap-1 font-mono">
          <span class="text-[14px] text-fg">{{ formatTimecode(current) }}</span>
          <span class="text-[11px] text-fg-subtle">/ {{ formatTimecode(duration, false) }}</span>
        </div>
      </div>

      <div class="flex gap-1.5 px-3 py-2">
        <button
          type="button"
          class="h-9 flex-1 rounded-lg border border-line bg-raised/50 text-[12.5px] text-fg-body active:bg-raised"
          @click="markIn"
        >
          设入点
        </button>
        <button
          type="button"
          class="h-9 flex-1 rounded-lg border border-line bg-raised/50 text-[12.5px] text-fg-body active:bg-raised"
          @click="markOut"
        >
          设出点
        </button>
        <button
          type="button"
          class="h-9 flex-1 rounded-lg text-[12.5px] text-fg-subtle active:bg-soft"
          @click="resetRange"
        >
          重置范围
        </button>
      </div>

      <!-- 时间轴 -->
      <div class="border-b border-line px-3 pb-3">
        <MTimeline
          :duration="duration"
          :fps="fps"
          :current="current"
          :in-point="inPoint"
          :out-point="outPoint"
          :filmstrip="strip"
          :has-audio="hasAudio"
          @seek="seek"
          @set-in="setIn"
          @set-out="setOut"
        />
        <p class="mt-1 text-[10.5px] text-fg-subtle">
          拖尺标定位，拖紫色手柄改入出点<span v-if="stripError" class="ml-2 text-warning/80">胶片条生成失败，不影响编辑</span>
        </p>
      </div>

      <!-- 操作面板 -->
      <div class="flex flex-1 flex-col gap-3 px-3 pb-[calc(env(safe-area-inset-bottom)+20px)] pt-3">
        <div class="grid grid-cols-[1fr_auto_1fr] items-end gap-2">
          <label class="block">
            <span class="mb-1 block text-[11px] text-fg-subtle">入点</span>
            <input
              v-model="inText"
              type="text"
              inputmode="decimal"
              spellcheck="false"
              :disabled="busy"
              class="h-11 w-full rounded-xl border border-line bg-panel px-2.5 font-mono text-[15px] text-fg outline-none focus:border-violet-500/60 disabled:text-fg-subtle"
              @focus="editing = 'in'"
              @blur="commit('in')"
              @keydown.enter.prevent="commit('in')"
            />
          </label>

          <div class="flex flex-col items-center gap-1 pb-0.5">
            <p class="font-mono text-[12px] text-brand">{{ rangeSec.toFixed(2) }}s</p>
            <div class="flex gap-1">
              <button type="button" class="rounded px-1 text-[10.5px] text-fg-subtle active:bg-soft" @click="setIn(inPoint - 1 / fps)">入−1f</button>
              <button type="button" class="rounded px-1 text-[10.5px] text-fg-subtle active:bg-soft" @click="setIn(inPoint + 1 / fps)">入+1f</button>
            </div>
            <div class="flex gap-1">
              <button type="button" class="rounded px-1 text-[10.5px] text-fg-subtle active:bg-soft" @click="setOut(outPoint - 1 / fps)">出−1f</button>
              <button type="button" class="rounded px-1 text-[10.5px] text-fg-subtle active:bg-soft" @click="setOut(outPoint + 1 / fps)">出+1f</button>
            </div>
          </div>

          <label class="block">
            <span class="mb-1 block text-[11px] text-fg-subtle">出点</span>
            <input
              v-model="outText"
              type="text"
              inputmode="decimal"
              spellcheck="false"
              :disabled="busy"
              class="h-11 w-full rounded-xl border border-line bg-panel px-2.5 font-mono text-[15px] text-fg outline-none focus:border-violet-500/60 disabled:text-fg-subtle"
              @focus="editing = 'out'"
              @blur="commit('out')"
              @keydown.enter.prevent="commit('out')"
            />
          </label>
        </div>


        <div class="flex gap-1 rounded-xl border border-line bg-panel p-1">
          <button
            v-for="t in tabs"
            :key="t.key"
            type="button"
            class="h-9 flex-1 rounded-lg text-[12.5px] transition"
            :class="tab === t.key ? 'bg-raised text-fg' : 'text-fg-subtle'"
            @click="tab = t.key"
          >
            {{ t.label }}
          </button>
        </div>

        <div v-if="tab === 'frame'" class="rounded-xl border border-line bg-panel/50 px-3 py-2.5">
          <div class="flex items-baseline justify-between">
            <span class="text-[11px] text-fg-subtle">当前帧</span>
            <span class="font-mono text-[15px] text-fg">{{ formatTimecode(current) }}</span>
          </div>
          <p class="mt-1 text-[10.5px] leading-relaxed text-fg-subtle">播放头停在哪就抽哪一帧，先用逐帧按钮找构图</p>
        </div>

        <label class="block">
          <span class="mb-1 block text-[11px] text-fg-subtle">输出名称（留空自动命名）</span>
          <input
            v-model="name"
            type="text"
            :disabled="busy"
            :placeholder="placeholderName"
            class="h-11 w-full rounded-xl border border-line bg-panel px-3 text-[16px] text-fg outline-none placeholder:text-[13px] placeholder:text-fg-subtle focus:border-violet-500/60 disabled:text-fg-subtle"
          />
        </label>

        <button
          type="button"
          class="h-12 w-full rounded-xl bg-violet-600 text-[15px] font-medium text-white active:bg-violet-500 disabled:bg-raised disabled:text-fg-subtle"
          :disabled="busy || !info || (tab === 'audio' && !hasAudio)"
          @click="run(tab)"
        >
          <template v-if="busy">处理中…</template>
          <template v-else-if="tab === 'clip'">生成片段（mp4）</template>
          <template v-else-if="tab === 'frame'">抽取当前帧（jpg）</template>
          <template v-else>提取音频（m4a）</template>
        </button>

        <p v-if="tab === 'audio' && !hasAudio" class="rounded-xl border border-amber-500/25 bg-amber-500/[0.07] px-3 py-2 text-[11.5px] text-warning/90">
          这个视频没有音频轨，提取不出东西
        </p>

        <p v-if="opError" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[11.5px] leading-relaxed text-danger">
          {{ opError }}
        </p>

        <div v-if="job && busy" class="rounded-xl border border-line bg-panel/70 px-3 py-2.5">
          <div class="flex items-center justify-between text-[11.5px] text-fg-muted">
            <span>{{ job.status === 'queued' ? '排队中…' : job.kind === 'frame' ? '正在抽帧…' : '正在转码…' }}</span>
            <span v-if="job.status === 'running'" class="font-mono">{{ percent }}%</span>
          </div>
          <div class="mt-2 h-1 overflow-hidden rounded-full bg-soft-strong">
            <div
              class="h-full rounded-full bg-gradient-to-r from-violet-500 to-cyan-400 transition-[width] duration-200"
              :class="job.status === 'queued' ? 'animate-pulse' : ''"
              :style="{ width: job.status === 'queued' ? '18%' : `${Math.max(percent, 4)}%` }"
            />
          </div>
        </div>

        <div v-if="job?.status === 'failed'" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.07] px-3 py-2.5">
          <p class="text-[12px] text-danger">处理失败</p>
          <p class="mt-1 break-words text-[11.5px] leading-relaxed text-danger/80">{{ job.error }}</p>
        </div>

        <div v-if="result" class="rounded-xl border border-emerald-500/30 bg-emerald-500/[0.06] px-3 py-3">
          <p class="flex items-center gap-1.5 text-[12.5px] text-success">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M4 12.5l5 5L20 6.5" />
            </svg>
            已生成新资源
          </p>
          <p class="mt-1.5 break-all text-[13px] text-fg">{{ result.name }}</p>
          <p class="mt-1 text-[11px] text-fg-subtle">
            {{ kindLabel(result.kind) }} · {{ formatBytes(result.size) }}
          </p>
          <div class="mt-2.5 flex gap-2">
            <a
              :href="resourceFileURL(projectId, result.id, true)"
              class="flex h-10 flex-1 items-center justify-center rounded-xl border border-line bg-raised/70 text-[13px] text-fg active:bg-raised"
            >
              下载
            </a>
            <a
              :href="backHref()"
              class="flex h-10 flex-1 items-center justify-center rounded-xl bg-violet-600 text-[13px] font-medium text-white active:bg-violet-500"
            >
              回资源列表
            </a>
          </div>
        </div>

        <p class="text-[10.5px] leading-relaxed text-fg-subtle">
          产出是<span class="text-fg-muted">新资源</span>，原片不动。片段重编码为 mp4(H.264/AAC)、音频为 m4a(AAC)、抽帧为 jpg。
        </p>
      </div>
    </template>

    <MConfirm
      :open="leaving.open"
      title="任务还没跑完"
      message="现在退出，进度和产物都会失联。等这几秒跑完再退，或者直接放弃这次操作。"
      confirm-text="仍然退出"
      danger
      @close="leaving.open = false"
      @confirm="forceExit"
    />
  </div>
</template>
