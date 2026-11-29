<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { formatTimecode } from '../lib/format'

/**
 * 时间轴：尺标 + 胶片条 + 入出点 + 播放头。
 *
 * 只负责「像素 ↔ 时间」的换算和拖拽，不碰播放器 —— 播放状态由编辑器持有，
 * 这里通过 props 接收 current、通过事件抛出 seek / set-in / set-out。
 * 拆开的好处：编辑器的播放逻辑改了不会把时间轴拖下水，反之亦然。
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
const width = ref(720)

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

/* ---------- 像素 ↔ 时间 ---------- */

const pct = (t: number) => (props.duration > 0 ? Math.min(100, Math.max(0, (t / props.duration) * 100)) : 0)

/** 至少留一帧，否则「入点 = 出点」能提交出 0 帧的片段。 */
const minGap = computed(() => (props.fps > 0 ? 1 / props.fps : 0.04))

/** 拖拽统一吸附到帧边界：时间轴上的手抖不该变成半帧偏移。 */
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

/* ---------- 拖拽 ---------- */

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

/* ---------- 尺标 ---------- */

const tickStep = computed(() => {
  const duration = props.duration || 1
  // 目标是每隔 ~80px 一个刻度，超过 14 个标签就太挤了
  const ideal = duration / Math.max(2, Math.floor(width.value / 80))
  const candidates = [0.04, 0.1, 0.2, 0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1200, 1800, 3600]
  return candidates.find((s) => s >= ideal) ?? 3600
})

const ticks = computed(() => {
  const step = tickStep.value
  const out: { sec: number; label: string }[] = []
  for (let t = 0; t <= props.duration + 1e-6; t += step) {
    out.push({ sec: t, label: formatTimecode(t, step < 1) })
    if (out.length > 64) break
  }
  return out
})

const filmstripStyle = computed(() => ({
  backgroundImage: props.filmstrip ? `url("${props.filmstrip}")` : undefined,
  backgroundSize: '100% 100%',
  backgroundRepeat: 'no-repeat',
}))
</script>

<template>
  <div ref="root" class="select-none" :class="disabled ? 'pointer-events-none opacity-60' : ''">
    <!-- 尺标：点哪跳哪 -->
    <div
      class="relative h-[18px] cursor-ew-resize"
      @pointerdown="beginDrag('scrub', $event)"
    >
      <div
        v-for="t in ticks"
        :key="t.sec"
        class="absolute top-0 h-full"
        :style="{ left: `${pct(t.sec)}%` }"
      >
        <i class="block h-[5px] w-px bg-white/25" />
        <span class="absolute left-[3px] top-[3px] whitespace-nowrap font-mono text-[9.5px] leading-none text-zinc-500">
          {{ t.label }}
        </span>
      </div>
    </div>

    <!-- 轨道。ref 必须挂在这个 div 上：timeAt() 靠它的 rect 换算像素 → 时间，
         挂错了整条时间轴的拖拽会全部落到 0。 -->
    <div ref="track" class="relative" @pointerdown="beginDrag('scrub', $event)">
      <!-- V1 胶片条 -->
      <div
        class="relative h-[58px] overflow-hidden rounded-md border border-white/10 bg-zinc-900 bg-[length:100%_100%]"
        :style="filmstripStyle"
      >
        <span class="absolute left-1.5 top-1 rounded bg-black/60 px-1 font-mono text-[9px] text-zinc-400">V1</span>
        <span
          v-if="!filmstrip"
          class="absolute inset-0 grid place-items-center text-[11px] text-zinc-600"
        >
          胶片条生成中…
        </span>
      </div>

      <!-- A1 音轨 -->
      <div class="relative mt-1 h-[20px] overflow-hidden rounded-md border border-white/10 bg-zinc-900/70">
        <div
          v-if="hasAudio"
          class="absolute inset-x-0 top-1/2 h-[6px] -translate-y-1/2 opacity-70"
          style="
            background-image: repeating-linear-gradient(
              90deg,
              rgba(34, 211, 238, 0.55) 0 2px,
              rgba(34, 211, 238, 0.12) 2px 5px
            );
          "
        />
        <span class="absolute left-1.5 top-0.5 rounded bg-black/60 px-1 font-mono text-[9px] text-zinc-400">A1</span>
        <span v-if="!hasAudio" class="absolute left-8 top-0.5 text-[10px] text-zinc-600">无音轨</span>
      </div>

      <!-- 范围外的压暗遮罩 -->
      <div
        class="pointer-events-none absolute inset-y-0 left-0 bg-zinc-950/65"
        :style="{ width: `${pct(inPoint)}%` }"
      />
      <div
        class="pointer-events-none absolute inset-y-0 right-0 bg-zinc-950/65"
        :style="{ width: `${100 - pct(outPoint)}%` }"
      />

      <!-- 选中范围 -->
      <div
        class="pointer-events-none absolute inset-y-0 border-x border-violet-400 bg-violet-500/[0.10]"
        :style="{ left: `${pct(inPoint)}%`, width: `${pct(outPoint) - pct(inPoint)}%` }"
      />

      <!-- 入点手柄 -->
      <div
        class="group absolute inset-y-0 z-10 w-[11px] -translate-x-1/2 cursor-col-resize"
        :style="{ left: `${pct(inPoint)}%` }"
        title="拖动调整入点"
        @pointerdown.stop="beginDrag('in', $event)"
      >
        <div class="absolute inset-y-0 left-1/2 w-[3px] -translate-x-1/2 rounded bg-violet-400" />
        <div
          class="absolute left-1/2 top-1/2 h-4 w-[11px] -translate-x-1/2 -translate-y-1/2 rounded-sm border border-violet-300/70 bg-violet-500"
        />
      </div>

      <!-- 出点手柄 -->
      <div
        class="group absolute inset-y-0 z-10 w-[11px] -translate-x-1/2 cursor-col-resize"
        :style="{ left: `${pct(outPoint)}%` }"
        title="拖动调整出点"
        @pointerdown.stop="beginDrag('out', $event)"
      >
        <div class="absolute inset-y-0 left-1/2 w-[3px] -translate-x-1/2 rounded bg-violet-400" />
        <div
          class="absolute left-1/2 top-1/2 h-4 w-[11px] -translate-x-1/2 -translate-y-1/2 rounded-sm border border-violet-300/70 bg-violet-500"
        />
      </div>

      <!-- 播放头 -->
      <div
        class="pointer-events-none absolute -top-[18px] bottom-0 z-20 w-px bg-cyan-300"
        :style="{ left: `${pct(current)}%` }"
      >
        <span
          class="absolute -top-[4px] left-1/2 size-[7px] -translate-x-1/2 rotate-45 rounded-[1px] bg-cyan-300"
        />
      </div>
    </div>
  </div>
</template>
