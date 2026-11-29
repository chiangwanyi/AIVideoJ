<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { formatTimecode } from '../../lib/format'

/**
 * 移动端时间轴：逻辑与桌面端一致（像素↔时间、吸附到帧），
 * 但手柄热区放大到 22px，否则手指根本捏不住 11px 的细线。
 */
const props = defineProps<{
  duration: number
  fps: number
  current: number
  inPoint: number
  outPoint: number
  filmstrip: string
  hasAudio: boolean
  disabled?: boolean
}>()

const emit = defineEmits<{
  seek: [number]
  'set-in': [number]
  'set-out': [number]
}>()

const root = ref<HTMLElement | null>(null)
const track = ref<HTMLElement | null>(null)
const width = ref(320)

let ro: ResizeObserver | null = null

onMounted(() => {
  if (!root.value) return
  ro = new ResizeObserver((entries) => {
    width.value = Math.max(120, entries[0].contentRect.width)
  })
  ro.observe(root.value)
})

onUnmounted(() => {
  ro?.disconnect()
  endDrag()
})

const pct = (t: number) =>
  props.duration > 0 ? Math.min(100, Math.max(0, (t / props.duration) * 100)) : 0

/** 至少留一帧，否则入点=出点能提交出 0 帧的片段 */
const minGap = computed(() => (props.fps > 0 ? 1 / props.fps : 0.04))

function snap(t: number): number {
  const fps = props.fps > 0 ? props.fps : 30
  return Math.round(t * fps) / fps
}

function timeAt(clientX: number): number {
  const el = track.value
  if (!el || props.duration <= 0) return 0
  const rect = el.getBoundingClientRect()
  const ratio = (clientX - rect.left) / Math.max(1, rect.width)
  return Math.min(props.duration, Math.max(0, ratio * props.duration))
}

type DragKind = 'scrub' | 'in' | 'out'
let dragKind: DragKind | null = null

function beginDrag(kind: DragKind, e: PointerEvent) {
  if (props.disabled || props.duration <= 0) return
  e.preventDefault()
  dragKind = kind
  move(e)
  window.addEventListener('pointermove', move)
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
}

function move(e: PointerEvent) {
  if (!dragKind) return
  const t = snap(timeAt(e.clientX))
  if (dragKind === 'scrub') {
    emit('seek', t)
    return
  }
  if (dragKind === 'in') {
    emit('set-in', Math.min(t, props.outPoint - minGap.value))
    return
  }
  emit('set-out', Math.max(t, props.inPoint + minGap.value))
}

function endDrag() {
  dragKind = null
  window.removeEventListener('pointermove', move)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
}

/* 刻度：小屏只放得下 5~6 个标签 */
const tickStep = computed(() => {
  const duration = props.duration || 1
  const ideal = duration / Math.max(2, Math.floor(width.value / 68))
  const candidates = [0.04, 0.1, 0.2, 0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1200, 1800, 3600]
  return candidates.find((s) => s >= ideal) ?? 3600
})

const ticks = computed(() => {
  const step = tickStep.value
  const out: { sec: number; label: string }[] = []
  for (let t = 0; t <= props.duration + 1e-6; t += step) {
    out.push({ sec: t, label: formatTimecode(t, step < 1) })
    if (out.length > 24) break
  }
  return out
})

const filmstripStyle = computed(() => ({
  backgroundImage: props.filmstrip ? `url("${props.filmstrip}")` : undefined,
  backgroundSize: '100% 100%',
  backgroundRepeat: 'no-repeat',
}))

const rangeText = computed(() => Math.max(0, props.outPoint - props.inPoint).toFixed(2))

/** 末尾刻度的标签往左挂，否则 100% 那一格会把页面撑出横向滚动条 */
function labelClass(sec: number) {
  return sec + 0.001 >= props.duration ? 'right-[3px] left-auto' : 'left-[3px]'
}
</script>

<template>
  <div ref="root" class="select-none" :class="disabled ? 'pointer-events-none opacity-60' : ''">
    <div class="mb-1 flex items-baseline justify-between px-0.5 font-mono text-[10.5px] text-fg-subtle">
      <span>{{ formatTimecode(current) }}</span>
      <span>范围 {{ rangeText }}s</span>
      <span>{{ formatTimecode(duration, false) }}</span>
    </div>

    <!-- 尺标：点哪跳哪 -->
    <div class="relative h-4" @pointerdown="beginDrag('scrub', $event)">
      <div v-for="t in ticks" :key="t.sec" class="absolute top-0 h-full" :style="{ left: `${pct(t.sec)}%` }">
        <i class="block h-1.5 w-px bg-line-strong" />
        <span
          class="absolute top-[2px] whitespace-nowrap font-mono text-[9px] leading-none text-fg-faint"
          :class="labelClass(t.sec)"
        >
          {{ t.label }}
        </span>
      </div>
    </div>

    <!-- 轨道。ref 必须挂这里，命中区跟着它算像素→时间 -->
    <div ref="track" class="relative mt-1 pb-1" @pointerdown="beginDrag('scrub', $event)">
      <div class="relative h-[62px] overflow-hidden rounded-lg border border-line bg-panel" :style="filmstripStyle">
        <span class="absolute left-1.5 top-1 rounded bg-black/60 px-1 font-mono text-[9px] text-white/75">V1</span>
        <span v-if="!filmstrip" class="absolute inset-0 grid place-items-center text-[11px] text-fg-subtle">
          胶片条生成中…
        </span>
      </div>

      <div class="relative mt-1 h-6 overflow-hidden rounded-lg border border-line bg-panel/70">
        <div
          v-if="hasAudio"
          class="absolute inset-x-0 top-1/2 h-1.5 -translate-y-1/2 opacity-70"
          style="background-image: repeating-linear-gradient(90deg, rgba(34,211,238,.55) 0 2px, rgba(34,211,238,.12) 2px 5px)"
        />
        <span class="absolute left-1.5 top-1 rounded bg-black/60 px-1 font-mono text-[9px] text-white/75">A1</span>
        <span v-if="!hasAudio" class="absolute left-9 top-1 text-[10px] text-fg-subtle">无音轨</span>
      </div>

      <!-- 范围外压暗 -->
      <div class="pointer-events-none absolute inset-y-0 left-0 bg-canvas/65" :style="{ width: `${pct(inPoint)}%` }" />
      <div class="pointer-events-none absolute inset-y-0 right-0 bg-canvas/65" :style="{ width: `${100 - pct(outPoint)}%` }" />
      <div
        class="pointer-events-none absolute inset-y-0 border-x border-violet-400 bg-violet-500/[0.10]"
        :style="{ left: `${pct(inPoint)}%`, width: `${pct(outPoint) - pct(inPoint)}%` }"
      />

      <!-- 入点手柄 -->
      <div
        class="absolute inset-y-0 z-10 flex w-[22px] -translate-x-1/2 items-center justify-center"
        :style="{ left: `${pct(inPoint)}%` }"
        title="拖动调整入点"
        @pointerdown.stop="beginDrag('in', $event)"
      >
        <i class="absolute inset-y-0 left-1/2 w-[3px] -translate-x-1/2 rounded bg-violet-400" />
        <i class="relative h-6 w-[14px] rounded-sm border border-violet-300/70 bg-violet-500 shadow" />
      </div>

      <!-- 出点手柄 -->
      <div
        class="absolute inset-y-0 z-10 flex w-[22px] -translate-x-1/2 items-center justify-center"
        :style="{ left: `${pct(outPoint)}%` }"
        title="拖动调整出点"
        @pointerdown.stop="beginDrag('out', $event)"
      >
        <i class="absolute inset-y-0 left-1/2 w-[3px] -translate-x-1/2 rounded bg-violet-400" />
        <i class="relative h-6 w-[14px] rounded-sm border border-violet-300/70 bg-violet-500 shadow" />
      </div>

      <!-- 播放头 -->
      <div
        class="pointer-events-none absolute -top-4 bottom-0 z-20 w-px bg-cyan-300"
        :style="{ left: `${pct(current)}%` }"
      >
        <span class="absolute -top-1 left-1/2 size-2 -translate-x-1/2 rotate-45 rounded-[1px] bg-cyan-300" />
      </div>
    </div>
  </div>
</template>
