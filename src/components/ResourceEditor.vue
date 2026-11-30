<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import TimecodeField from './TimecodeField.vue'
import ResourceTimeline from './ResourceTimeline.vue'
import { api, filmstripURL, resourceFileURL } from '../lib/api'
import { formatBytes, formatTimecode } from '../lib/format'
import { kindLabel } from '../lib/resource'
import type { EditJob, MediaInfo, Resource } from '../lib/types'

/**
 * 视频编辑器：时间轴 + 播放器 + 三个操作。
 *
 * 三条产出（截取 / 抽帧 / 提音频）都由后端 ffmpeg 跑，前端只提交范围并轮询进度。
 * 产物一律是**新资源**，原片不动 —— 编辑是不可逆的，留退路比省一份磁盘值钱。
 */
const props = defineProps<{
  projectId: number
  resource: Resource | null
  open: boolean
}>()

const emit = defineEmits<{
  close: []
  created: [Resource]
}>()

/* ---------- 媒体信息 ---------- */

const info = ref<MediaInfo | null>(null)
const loading = ref(false)
const loadError = ref('')

const duration = computed(() => info.value?.duration ?? 0)
const fps = computed(() => info.value?.fps ?? 30)
const hasAudio = computed(() => !!info.value?.hasAudio)

/* ---------- 播放状态 ---------- */

const video = ref<HTMLVideoElement | null>(null)
const current = ref(0)
const playing = ref(false)
const muted = ref(false)
const volume = ref(1)
const loopRange = ref(true)
const strip = ref('')
const stripError = ref(false)

const inPoint = ref(0)
const outPoint = ref(0)
const rangeSec = computed(() => Math.max(0, outPoint.value - inPoint.value))

let raf = 0

function loop() {
  const v = video.value
  if (v) {
    // 每帧都对一次时间：播放中用来驱动播放头，暂停时值不变也就不会触发重渲染。
    if (Math.abs(v.currentTime - current.value) > 0.0005) current.value = v.currentTime

    if (loopRange.value && playing.value && v.currentTime >= outPoint.value - 0.02 && rangeSec.value > 0.05) {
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
      /* 自动播放被拦或源不可播，按钮状态由 play/pause 事件修正 */
    }
  } else {
    v.pause()
  }
}

function seek(t: number) {
  const v = video.value
  if (!v) return
  const clamped = Math.min(duration.value, Math.max(0, t))
  v.currentTime = clamped
  current.value = clamped
}

function stepFrame(dir: number) {
  const v = video.value
  if (!v) return
  v.pause()
  const delta = dir / fps.value
  seek(current.value + delta < 0 ? 0 : current.value + delta)
}

function nudgeRange(which: 'in' | 'out', delta: number) {
  if (which === 'in') setIn(inPoint.value + delta)
  else setOut(outPoint.value + delta)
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

function toggleMute() {
  const v = video.value
  muted.value = !muted.value
  if (v) v.muted = muted.value
}

function onVolume() {
  const v = video.value
  if (!v) return
  v.volume = volume.value
  muted.value = volume.value === 0
  v.muted = muted.value
}

/* ---------- 加载 ---------- */

function reset() {
  info.value = null
  loadError.value = ''
  current.value = 0
  playing.value = false
  inPoint.value = 0
  outPoint.value = 0
  strip.value = ''
  stripError.value = false
  job.value = null
  opError.value = ''
  result.value = null
  name.value = ''
}

async function load() {
  const r = props.resource
  if (!props.open || !r) return
  reset()
  loading.value = true
  try {
    const m = await api.getResourceMedia(props.projectId, r.id)
    info.value = m
    inPoint.value = 0
    outPoint.value = m.duration
    loadStrip(r.id)
  } catch (e) {
    loadError.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

/**
 * 胶片条单独拉一次，用 Image 预加载探活：
 * 直接塞给 background-image 的话，失败时时间轴永远显示「生成中」，看不出是挂了还是慢。
 */
function loadStrip(id: number) {
  const url = filmstripURL(props.projectId, id, 24, 160)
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

/* ---------- 操作 ---------- */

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
        if (j.resource) emit('created', j.resource)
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
  const r = props.resource
  if (!r || busy.value) return
  opError.value = ''
  result.value = null

  const trimmedName = name.value.trim()
  const payload = trimmedName ? { name: trimmedName } : {}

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

function close() {
  if (busy.value) return // 任务还在跑就关窗，进度和产物都会失联，不如等这几秒
  emit('close')
}

/* ---------- 键盘 ---------- */

function onKey(e: KeyboardEvent) {
  if (!props.open) return
  const el = e.target as HTMLElement | null
  if (el && /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName)) return

  if (e.key === 'Escape') {
    e.preventDefault()
    close()
    return
  }
  if (e.key === ' ') {
    e.preventDefault()
    void togglePlay()
    return
  }
  if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
    e.preventDefault()
    const dir = e.key === 'ArrowLeft' ? -1 : 1
    if (e.shiftKey) seek(current.value + dir)
    else stepFrame(dir)
    return
  }
  if (e.key === 'i' || e.key === 'I') {
    e.preventDefault()
    markIn()
    return
  }
  if (e.key === 'o' || e.key === 'O') {
    e.preventDefault()
    markOut()
  }
}

onMounted(() => {
  document.addEventListener('keydown', onKey)
  raf = requestAnimationFrame(loop)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKey)
  cancelAnimationFrame(raf)
  stopPoll()
  video.value?.pause()
})

watch(() => props.open, (open) => {
  if (!open) {
    video.value?.pause()
    stopPoll()
  }
})

// 放在最后注册：immediate 会同步执行 load → reset，而 reset 用到上面声明的 ref。
watch(() => [props.open, props.resource?.id], load, { immediate: true })

const tabs: { key: 'clip' | 'frame' | 'audio'; label: string }[] = [
  { key: 'clip', label: '截取片段' },
  { key: 'frame', label: '抽取帧' },
  { key: 'audio', label: '提音频' },
]

const resolutionText = computed(() => (info.value ? `${info.value.width}×${info.value.height}` : '—'))
const codecText = computed(() =>
  info.value ? [info.value.videoCodec, info.value.audioCodec].filter(Boolean).join(' / ') : '—',
)
const placeholderName = computed(() => {
  const base = props.resource?.name.replace(/\.[^.]+$/, '') ?? '视频'
  if (tab.value === 'frame') return `${base} · 帧 ${formatTimecode(current.value)}`
  const tag = tab.value === 'audio' ? '音频' : '片段'
  return `${base} · ${tag} ${formatTimecode(inPoint.value)}-${formatTimecode(outPoint.value, false)}`
})
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="open && resource" class="fixed inset-0 z-40 flex flex-col bg-canvas" role="dialog" aria-modal="true">
        <!-- 顶栏 -->
        <header class="flex h-[52px] shrink-0 items-center gap-3 border-b border-line px-3 sm:px-4">
          <button
            type="button"
            class="inline-flex h-[28px] items-center gap-1.5 rounded-lg border border-line bg-panel px-2.5 text-[12px] text-fg-body transition hover:bg-raised disabled:opacity-40"
            :disabled="busy"
            :title="busy ? '任务进行中，先等它跑完' : '返回资源列表（Esc）'"
            @click="close"
          >
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <path d="M15 5l-7 7 7 7" />
            </svg>
            退出
          </button>

          <span class="rounded border border-violet-500/40 bg-violet-500/10 px-1.5 py-px text-[10px] text-brand">编辑器</span>
          <p :title="resource.name" class="min-w-0 truncate text-[12.5px] text-fg">{{ resource.name }}</p>
          <span class="shrink-0 rounded border border-line bg-soft px-1.5 py-px text-[10px] text-fg-subtle">
            {{ kindLabel(resource.kind) }}
          </span>

          <div class="ml-auto hidden items-center gap-3 font-mono text-[10.5px] text-fg-subtle sm:flex">
            <span>{{ resolutionText }}</span>
            <i class="h-2.5 w-px bg-soft-strong" />
            <span>{{ info ? info.fps.toFixed(2) : '—' }} fps</span>
            <i class="h-2.5 w-px bg-soft-strong" />
            <span>{{ codecText }}</span>
            <i class="h-2.5 w-px bg-soft-strong" />
            <span>{{ formatBytes(resource.size) }}</span>
          </div>
        </header>

        <div class="flex min-h-0 flex-1 max-sm:flex-col max-sm:overflow-y-auto">
          <!-- 播放区 -->
          <div class="flex min-w-0 flex-1 flex-col max-sm:flex-none">
            <div class="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-black p-4 max-sm:h-[34vh] max-sm:flex-none max-sm:p-0">
              <video
                ref="video"
                :src="resource.url"
                :muted="muted"
                preload="auto"
                playsinline
                class="block size-full bg-black object-contain"
                @play="playing = true"
                @pause="playing = false"
                @click="togglePlay"
              />

              <div
                v-if="loading"
                class="absolute inset-0 grid place-items-center bg-canvas/70 text-[12px] text-fg-muted"
              >
                正在读取媒体信息…
              </div>

              <div
                v-else-if="loadError"
                class="absolute inset-0 grid place-items-center bg-canvas/85 px-8"
              >
                <div class="max-w-[420px] text-center">
                  <p class="text-[13px] text-fg">这个视频打不开编辑器</p>
                  <p class="mt-2 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-left text-[11.5px] leading-relaxed text-danger">
                    {{ loadError }}
                  </p>
                  <p class="mt-2 text-[11px] leading-relaxed text-fg-subtle">
                    编辑功能依赖服务端的 ffmpeg / ffprobe。装好后重启服务即可，或用
                    <span class="font-mono text-fg-muted">AIVIDEOJ_FFMPEG</span> /
                    <span class="font-mono text-fg-muted">AIVIDEOJ_FFPROBE</span> 指定二进制路径。
                  </p>
                  <button
                    type="button"
                    class="mt-3 inline-flex h-[28px] items-center rounded-lg border border-line bg-raised/70 px-3 text-[12px] text-fg transition hover:bg-raised"
                    @click="load"
                  >
                    重试
                  </button>
                </div>
              </div>
            </div>

            <!-- 传输控制 -->
            <div class="flex shrink-0 flex-wrap items-center gap-2 border-t border-line px-4 py-2">
              <button
                type="button"
                class="grid size-[30px] place-items-center rounded-lg bg-violet-600 text-white transition hover:bg-violet-500"
                :title="playing ? '暂停（空格）' : '播放（空格）'"
                @click="togglePlay"
              >
                <svg v-if="playing" width="13" height="13" viewBox="0 0 24 24" fill="currentColor">
                  <path d="M7 5h4v14H7zM13 5h4v14h-4z" />
                </svg>
                <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="currentColor">
                  <path d="M8 5.5v13l11-6.5z" />
                </svg>
              </button>

              <button
                type="button"
                class="grid size-[26px] place-items-center rounded-md text-fg-muted transition hover:bg-soft hover:text-fg"
                title="上一帧（←）"
                @click="stepFrame(-1)"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M8 6v12M18 6l-7 6 7 6z" />
                </svg>
              </button>
              <button
                type="button"
                class="grid size-[26px] place-items-center rounded-md text-fg-muted transition hover:bg-soft hover:text-fg"
                title="下一帧（→）"
                @click="stepFrame(1)"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M16 6v12M6 6l7 6-7 6z" />
                </svg>
              </button>

              <div class="ml-1 flex items-baseline gap-1.5 font-mono">
                <span class="text-[13px] text-fg">{{ formatTimecode(current) }}</span>
                <span class="text-[11px] text-fg-subtle">/ {{ formatTimecode(duration) }}</span>
              </div>

              <div class="mx-1 h-4 w-px bg-soft-strong" />

              <button
                type="button"
                class="inline-flex h-[26px] items-center gap-1 rounded-md border border-line px-2 text-[11.5px] text-fg-body transition hover:bg-soft"
                title="把当前帧设为入点（I）"
                @click="markIn"
              >
                设入点
                <kbd class="rounded bg-soft-strong px-1 font-mono text-[9.5px] text-fg-muted">I</kbd>
              </button>
              <button
                type="button"
                class="inline-flex h-[26px] items-center gap-1 rounded-md border border-line px-2 text-[11.5px] text-fg-body transition hover:bg-soft"
                title="把当前帧设为出点（O）"
                @click="markOut"
              >
                设出点
                <kbd class="rounded bg-soft-strong px-1 font-mono text-[9.5px] text-fg-muted">O</kbd>
              </button>
              <button
                type="button"
                class="inline-flex h-[26px] items-center rounded-md px-2 text-[11.5px] text-fg-subtle transition hover:bg-soft hover:text-fg-body"
                title="范围恢复为整段"
                @click="resetRange"
              >
                重置范围
              </button>

              <div class="mx-1 h-4 w-px bg-soft-strong" />

              <span class="font-mono text-[11px] text-fg-subtle">
                范围 <span class="text-brand">{{ rangeSec.toFixed(2) }}s</span>
              </span>

              <label class="ml-2 inline-flex cursor-pointer items-center gap-1.5 text-[11.5px] text-fg-muted" title="播放到出点后跳回入点">
                <input v-model="loopRange" type="checkbox" class="accent-violet-500" />
                循环范围
              </label>

              <div class="ml-auto flex items-center gap-1.5">
                <button
                  type="button"
                  class="grid size-[26px] place-items-center rounded-md text-fg-muted transition hover:bg-soft hover:text-fg"
                  :title="muted ? '取消静音' : '静音'"
                  @click="toggleMute"
                >
                  <svg v-if="muted || volume === 0" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M5 9v6h3l4 3V6L8 9H5zM16 9l4 6M20 9l-4 6" />
                  </svg>
                  <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M5 9v6h3l4 3V6L8 9H5zM16 9.5a4 4 0 010 5" />
                  </svg>
                </button>
                <input v-model.number="volume" type="range" min="0" max="1" step="0.02" class="h-1 w-[72px] accent-violet-500" @input="onVolume" />
              </div>
            </div>

            <!-- 时间轴 -->
            <div class="shrink-0 border-t border-line px-4 pb-3 pt-1">
              <ResourceTimeline
                :duration="duration"
                :fps="fps"
                :current="current"
                :in-point="inPoint"
                :out-point="outPoint"
                :filmstrip="strip"
                :has-audio="hasAudio"
                :disabled="loading || !!loadError"
                @seek="seek"
                @set-in="setIn"
                @set-out="setOut"
              />
              <p class="mt-1.5 flex items-center gap-3 text-[10.5px] text-fg-subtle">
                <span>拖尺标/轨道定位，拖紫色手柄改入出点</span>
                <span v-if="stripError" class="text-warning/80">胶片条生成失败，不影响编辑</span>
              </p>
            </div>
          </div>

          <!-- 操作面板 -->
          <aside class="flex w-[358px] shrink-0 flex-col border-l border-line bg-canvas/70 max-sm:w-full max-sm:border-l-0 max-sm:border-t">
            <div class="flex shrink-0 gap-0.5 border-b border-line p-2">
              <button
                v-for="t in tabs"
                :key="t.key"
                type="button"
                class="h-[26px] flex-1 rounded-md text-[11.5px] transition"
                :class="tab === t.key ? 'bg-raised text-fg' : 'text-fg-subtle hover:text-fg-body'"
                @click="tab = t.key"
              >
                {{ t.label }}
              </button>
            </div>

            <div class="min-h-0 flex-1 overflow-y-auto p-3.5 max-sm:flex-none max-sm:overflow-visible">
              <!-- 范围类操作共用入出点 -->
              <template v-if="tab !== 'frame'">
                <div class="rounded-lg border border-line bg-panel/50 p-3">
                  <div class="grid grid-cols-2 gap-2">
                    <label class="block">
                      <span class="mb-1 block text-[10.5px] text-fg-subtle">入点</span>
                      <TimecodeField
                        :model-value="inPoint"
                        :max="duration"
                        :disabled="busy"
                        @update:model-value="setIn"
                      />
                    </label>
                    <label class="block">
                      <span class="mb-1 block text-[10.5px] text-fg-subtle">出点</span>
                      <TimecodeField
                        :model-value="outPoint"
                        :max="duration"
                        :disabled="busy"
                        @update:model-value="setOut"
                      />
                    </label>
                  </div>

                  <div class="mt-2 flex items-center justify-between text-[10.5px] text-fg-subtle">
                    <span>时长 <span class="font-mono text-fg-body">{{ rangeSec.toFixed(3) }}s</span></span>
                    <span class="flex gap-1">
                      <button
                        type="button"
                        class="rounded px-1.5 py-px transition hover:bg-soft hover:text-fg-body"
                        title="入点退一帧"
                        @click="nudgeRange('in', -1 / fps)"
                      >入 −1f</button>
                      <button
                        type="button"
                        class="rounded px-1.5 py-px transition hover:bg-soft hover:text-fg-body"
                        title="入点进一帧"
                        @click="nudgeRange('in', 1 / fps)"
                      >入 +1f</button>
                      <button
                        type="button"
                        class="rounded px-1.5 py-px transition hover:bg-soft hover:text-fg-body"
                        title="出点退一帧"
                        @click="nudgeRange('out', -1 / fps)"
                      >出 −1f</button>
                      <button
                        type="button"
                        class="rounded px-1.5 py-px transition hover:bg-soft hover:text-fg-body"
                        title="出点进一帧"
                        @click="nudgeRange('out', 1 / fps)"
                      >出 +1f</button>
                    </span>
                  </div>
                </div>
              </template>

              <!-- 抽帧时的当前时间 -->
              <div v-else class="rounded-lg border border-line bg-panel/50 p-3">
                <div class="flex items-baseline justify-between">
                  <span class="text-[10.5px] text-fg-subtle">当前帧</span>
                  <span class="font-mono text-[15px] text-fg">{{ formatTimecode(current) }}</span>
                </div>
                <p class="mt-1.5 text-[10.5px] leading-relaxed text-fg-subtle">
                  播放头停在哪就抽哪一帧，先用 ← → 逐帧找构图
                </p>
              </div>

              <label class="mt-3 block">
                <span class="mb-1 block text-[10.5px] text-fg-subtle">输出名称（留空自动命名）</span>
                <input
                  v-model="name"
                  type="text"
                  :disabled="busy"
                  :placeholder="placeholderName"
                  class="w-full rounded-md border border-line bg-panel px-2 py-[6px] text-[12px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 disabled:bg-raised disabled:text-fg-subtle"
                />
              </label>

              <button
                type="button"
                class="mt-3 inline-flex h-[32px] w-full items-center justify-center gap-1.5 rounded-lg bg-violet-600 text-[12.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
                :disabled="busy || !!loadError || (tab === 'audio' && !hasAudio)"
                @click="run(tab)"
              >
                <template v-if="busy">处理中…</template>
                <template v-else-if="tab === 'clip'">生成片段（mp4）</template>
                <template v-else-if="tab === 'frame'">抽取当前帧（jpg）</template>
                <template v-else>提取音频（m4a）</template>
              </button>

              <p v-if="tab === 'audio' && !hasAudio" class="mt-2 rounded-md border border-amber-500/25 bg-amber-500/[0.07] px-2.5 py-1.5 text-[11px] text-warning/90">
                这个视频没有音频轨，提取不出东西
              </p>

              <p v-if="opError" class="mt-2 rounded-md border border-rose-500/30 bg-rose-500/[0.08] px-2.5 py-1.5 text-[11px] leading-relaxed text-danger">
                {{ opError }}
              </p>

              <!-- 进度 -->
              <div v-if="job && busy" class="mt-3 rounded-lg border border-line bg-panel/70 px-3 py-2">
                <div class="flex items-center justify-between text-[11px] text-fg-muted">
                  <span>
                    {{ job.status === 'queued' ? '排队中…' : job.kind === 'frame' ? '正在抽帧…' : '正在转码…' }}
                  </span>
                  <span v-if="job.status === 'running'" class="font-mono">{{ percent }}%</span>
                </div>
                <div class="mt-1.5 h-1 overflow-hidden rounded-full bg-soft-strong">
                  <div
                    class="h-full rounded-full bg-gradient-to-r from-violet-500 to-cyan-400 transition-[width] duration-200"
                    :class="job.status === 'queued' ? 'animate-pulse' : ''"
                    :style="{ width: job.status === 'queued' ? '18%' : `${Math.max(percent, 4)}%` }"
                  />
                </div>
              </div>

              <!-- 产物 -->
              <div v-if="job?.status === 'failed'" class="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.07] px-3 py-2">
                <p class="text-[11.5px] text-danger">处理失败</p>
                <p class="mt-1 break-words text-[11px] leading-relaxed text-danger/80">{{ job.error }}</p>
              </div>

              <div v-if="result" class="mt-3 rounded-lg border border-emerald-500/30 bg-emerald-500/[0.06] px-3 py-2.5">
                <div class="flex items-center gap-1.5 text-[11.5px] text-success">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M4 12.5l5 5L20 6.5" />
                  </svg>
                  已生成新资源
                </div>
                <p class="mt-1.5 break-all text-[12px] text-fg">{{ result.name }}</p>
                <div class="mt-1 flex items-center gap-2 text-[10.5px] text-fg-subtle">
                  <span class="font-mono">{{ formatBytes(result.size) }}</span>
                  <span>{{ kindLabel(result.kind) }}</span>
                </div>
                <div class="mt-2 flex gap-1.5">
                  <a
                    :href="resourceFileURL(projectId, result.id, true)"
                    class="inline-flex h-[26px] items-center rounded-md border border-line bg-raised/70 px-2 text-[11.5px] text-fg transition hover:bg-raised"
                  >
                    下载
                  </a>
                  <button
                    type="button"
                    class="inline-flex h-[26px] items-center rounded-md px-2 text-[11.5px] text-fg-muted transition hover:bg-soft hover:text-fg"
                    @click="result = null; job = null"
                  >
                    知道了
                  </button>
                </div>
              </div>

              <p class="mt-3 border-t border-line pt-2.5 text-[10.5px] leading-relaxed text-fg-subtle">
                产出是
                <span class="text-fg-muted">新资源</span>，原片不动。片段与原音频会重编码为
                mp4(H.264/AAC)、m4a(AAC)，保证浏览器能直接播；抽帧为 jpg。
              </p>
            </div>
          </aside>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.14s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
