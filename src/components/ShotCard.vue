<script setup lang="ts">
import { computed } from 'vue'
import { SHOT_TYPE_META, type Shot } from '../lib/types'

const props = defineProps<{ shot: Shot; first?: boolean; last?: boolean }>()
defineEmits<{ open: []; move: [delta: number] }>()

const primary = computed(() => props.shot.takes.find((t) => t.isPrimary) ?? null)
const badge = computed(() => {
  if (primary.value) return { text: '已出片', cls: 'border-success/35 bg-success-soft text-success' }
  if (props.shot.takes.length) return { text: '待选主版本', cls: 'border-warning/35 bg-warning-soft text-warning' }
  return { text: '待生成', cls: 'border-line bg-canvas/85 text-fg-muted' }
})

const no = computed(() => `SH${String(props.shot.position).padStart(2, '0')}`)

/** 卡片上的片长只保留一位小数：4.2s 比 00:04.200 好读 */
const duration = computed(() => {
  const d = primary.value?.durationSec || props.shot.durationSec
  if (!d || d <= 0) return ''
  if (d < 60) return `${Number(d.toFixed(1))}s`
  const m = Math.floor(d / 60)
  const s = Math.round(d % 60)
  return `${m}:${String(s).padStart(2, '0')}`
})

const dots = computed(() => props.shot.takes.slice(0, 8))
</script>

<template>
  <article
    class="group relative overflow-hidden rounded-xl border border-line bg-panel/70 transition duration-150 hover:border-line-strong hover:shadow-[0_8px_24px_-14px_rgba(0,0,0,.9)]"
    :data-shot-id="shot.id"
  >
    <button type="button" class="block w-full cursor-pointer text-left" @click="$emit('open')">
      <div class="relative aspect-video overflow-hidden bg-canvas/80">
        <video
          v-if="primary"
          :src="`${primary.url}#t=0.1`"
          preload="metadata"
          muted
          playsinline
          draggable="false"
          class="pointer-events-none size-full object-cover"
        />

        <div v-else class="grid size-full place-content-center justify-items-center gap-1.5">
          <span class="font-mono text-[11px] tracking-wide text-fg-subtle">{{ no }}</span>
          <span class="text-[11px] text-fg-subtle">还没有候选</span>
        </div>

        <span
          class="absolute left-2 top-2 rounded border px-1.5 py-px text-[10px] backdrop-blur-sm"
          :class="badge.cls"
        >
          {{ badge.text }}
        </span>

        <span
          v-if="duration"
          class="absolute bottom-2 right-2 rounded bg-black/60 px-1.5 py-px font-mono text-[10px] text-white/85"
        >
          {{ duration }}
        </span>
      </div>

      <div class="px-3 pb-2.5 pt-2">
        <div class="flex items-baseline gap-1.5">
          <span class="shrink-0 font-mono text-[10.5px] text-fg-subtle">{{ no }}</span>
          <p :title="shot.name" class="truncate text-[12.5px] text-fg">{{ shot.name }}</p>
        </div>
        <p class="mt-0.5 flex items-center gap-1.5 truncate text-[11px] text-fg-subtle">
          <span class="shrink-0 font-mono text-[10px] text-fg-muted">{{ shot.shotType }}</span>
          <span class="truncate">{{ SHOT_TYPE_META[shot.shotType]?.label ?? '' }}</span>
        </p>

        <div class="mt-2 flex items-center gap-1">
          <span
            v-for="t in dots"
            :key="t.id"
            class="size-3 rounded"
            :class="t.isPrimary ? 'bg-gradient-to-br from-violet-500 to-cyan-400' : 'border border-line-strong bg-soft'"
            :title="`候选 ${t.resourceName}`"
          />
          <span v-if="shot.takes.length > 8" class="text-[10px] text-fg-subtle">+{{ shot.takes.length - 8 }}</span>
          <span class="ml-auto text-[10px] text-fg-subtle">
            {{ shot.takes.length ? `${shot.takes.length} 候选` : '无候选' }}
          </span>
        </div>
      </div>
    </button>

    <!-- 触屏没有拖拽，给出显式的上移 / 下移；桌面端仍用拖拽，这里藏掉 -->
    <div class="flex items-center gap-1.5 border-t border-line px-2.5 py-1.5 md:hidden">
      <button
        type="button"
        :disabled="first"
        class="inline-flex h-[28px] flex-1 items-center justify-center gap-1 rounded-md border border-line text-[11.5px] text-fg-body transition active:bg-soft disabled:cursor-not-allowed disabled:text-fg-faint"
        @click="$emit('move', -1)"
      >
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M12 19V5M6 11l6-6 6 6" />
        </svg>
        上移
      </button>
      <button
        type="button"
        :disabled="last"
        class="inline-flex h-[28px] flex-1 items-center justify-center gap-1 rounded-md border border-line text-[11.5px] text-fg-body transition active:bg-soft disabled:cursor-not-allowed disabled:text-fg-faint"
        @click="$emit('move', 1)"
      >
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M12 5v14M6 13l6 6 6-6" />
        </svg>
        下移
      </button>
    </div>
  </article>
</template>
