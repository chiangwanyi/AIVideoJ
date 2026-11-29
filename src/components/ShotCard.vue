<script setup lang="ts">
import { computed } from 'vue'
import type { Shot } from '../lib/types'

const props = defineProps<{ shot: Shot }>()
defineEmits<{ open: [] }>()

const primary = computed(() => props.shot.takes.find((t) => t.isPrimary) ?? null)
const badge = computed(() => {
  if (primary.value) return { text: '已出片', cls: 'border-emerald-400/35 bg-emerald-950/70 text-emerald-300' }
  if (props.shot.takes.length) return { text: '待选主版本', cls: 'border-amber-400/35 bg-amber-950/70 text-amber-300' }
  return { text: '待生成', cls: 'border-white/12 bg-black/55 text-zinc-400' }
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
    class="group relative overflow-hidden rounded-xl border border-white/[0.07] bg-zinc-900/70 transition duration-150 hover:border-white/20 hover:shadow-[0_8px_24px_-14px_rgba(0,0,0,.9)]"
    :data-shot-id="shot.id"
  >
    <button type="button" class="block w-full cursor-pointer text-left" @click="$emit('open')">
      <div class="relative aspect-video overflow-hidden bg-zinc-950/80">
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
          <span class="font-mono text-[11px] tracking-wide text-zinc-600">{{ no }}</span>
          <span class="text-[11px] text-zinc-500">还没有候选</span>
        </div>

        <span
          class="absolute left-2 top-2 rounded border px-1.5 py-px text-[10px] backdrop-blur-sm"
          :class="badge.cls"
        >
          {{ badge.text }}
        </span>

        <span
          v-if="duration"
          class="absolute bottom-2 right-2 rounded bg-black/60 px-1.5 py-px font-mono text-[10px] text-zinc-200"
        >
          {{ duration }}
        </span>
      </div>

      <div class="px-3 pb-2.5 pt-2">
        <div class="flex items-baseline gap-1.5">
          <span class="shrink-0 font-mono text-[10.5px] text-zinc-500">{{ no }}</span>
          <p :title="shot.name" class="truncate text-[12.5px] text-zinc-200">{{ shot.name }}</p>
        </div>
        <p :title="shot.prompt" class="mt-0.5 truncate text-[11px] text-zinc-500">
          {{ shot.prompt || '未填写提示词' }}
        </p>

        <div class="mt-2 flex items-center gap-1">
          <span
            v-for="t in dots"
            :key="t.id"
            class="size-3 rounded"
            :class="t.isPrimary ? 'bg-gradient-to-br from-violet-500 to-cyan-400' : 'border border-white/15 bg-white/[0.06]'"
            :title="`候选 ${t.resourceName}`"
          />
          <span v-if="shot.takes.length > 8" class="text-[10px] text-zinc-600">+{{ shot.takes.length - 8 }}</span>
          <span class="ml-auto text-[10px] text-zinc-600">
            {{ shot.takes.length ? `${shot.takes.length} 候选` : '无候选' }}
          </span>
        </div>
      </div>
    </button>
  </article>
</template>
