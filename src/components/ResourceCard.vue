<script setup lang="ts">
import { computed } from 'vue'
import { formatBytes, formatRelative } from '../lib/format'
import { kindLabel } from '../lib/resource'
import type { Resource } from '../lib/types'

const props = defineProps<{ resource: Resource }>()

const emit = defineEmits<{
  open: []
  remove: []
}>()

/** 音频没有封面，用一组稳定的假波形当视觉识别 —— 别让整个列表全是同款图标。 */
const bars = computed(() =>
  Array.from({ length: 30 }, (_, i) => {
    const seed = props.resource.id * 7919 + i * 104729
    return 18 + (seed % 62)
  }),
)

const extLabel = computed(() => props.resource.ext.replace('.', '').toUpperCase() || 'FILE')
</script>

<template>
  <article
    class="group overflow-hidden rounded-xl border border-white/[0.07] bg-zinc-900/70 transition duration-150 hover:border-white/15 hover:shadow-[0_8px_24px_-14px_rgba(0,0,0,.9)]"
    :data-resource-id="resource.id"
    :data-resource-kind="resource.kind"
  >
    <div class="relative aspect-video cursor-pointer bg-zinc-950/70" @click="emit('open')">
      <!-- 视频：直接让浏览器解第一帧当封面，比伪造缩略图靠谱 -->
      <video
        v-if="resource.kind === 'video'"
        :src="`${resource.url}#t=0.1`"
        preload="metadata"
        muted
        playsinline
        class="size-full object-cover"
      />

      <!-- 音频：假波形 -->
      <div
        v-else-if="resource.kind === 'audio'"
        class="flex size-full items-end justify-center gap-[3px] px-4 pb-6 pt-6"
      >
        <i
          v-for="(h, i) in bars"
          :key="i"
          class="w-[3px] rounded-full bg-gradient-to-t from-violet-500/70 to-cyan-400/60"
          :style="{ height: `${h}%` }"
        />
      </div>

      <!-- 文本：类型大字 -->
      <div v-else class="grid size-full place-items-center">
        <div class="text-center">
          <p class="font-mono text-[26px] font-semibold tracking-tight text-zinc-600">
            {{ extLabel }}
          </p>
          <svg
            class="mx-auto mt-1.5 text-zinc-700"
            width="18"
            height="18"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
          >
            <path d="M5 4h9l5 5v11H5zM14 4v5h5M8 13h8M8 16.5h5" />
          </svg>
        </div>
      </div>

      <span
        class="absolute left-2 top-2 rounded border border-white/15 bg-black/55 px-1.5 py-px text-[10px] text-zinc-300 backdrop-blur-sm"
      >
        {{ kindLabel(resource.kind) }}
      </span>

      <!-- 视频 / 音频：播放提示 -->
      <div
        v-if="resource.kind !== 'text'"
        class="pointer-events-none absolute inset-0 grid place-items-center opacity-0 transition group-hover:opacity-100"
      >
        <span class="grid size-9 place-items-center rounded-full border border-white/25 bg-black/55 backdrop-blur-sm">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" class="translate-x-px text-white">
            <path d="M8 5.5v13l11-6.5z" />
          </svg>
        </span>
      </div>

      <button
        type="button"
        class="absolute right-2 top-2 grid size-6 place-items-center rounded-md border border-white/15 bg-black/55 text-zinc-300 opacity-0 backdrop-blur-sm transition hover:bg-rose-600/85 hover:text-white focus-visible:opacity-100 group-hover:opacity-100"
        aria-label="删除资源"
        @click.stop="emit('remove')"
      >
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M5 7h14M10 7V5h4v2M8 7l.7 12h6.6L16 7M10.5 11v4.5M13.5 11v4.5" />
        </svg>
      </button>
    </div>

    <div class="px-3 pb-2.5 pt-2">
      <p :title="resource.name" class="truncate text-[12.5px] text-zinc-200">{{ resource.name }}</p>
      <div class="mt-1 flex items-center gap-1.5 text-[10.5px] text-zinc-500">
        <span class="font-mono">{{ formatBytes(resource.size) }}</span>
        <i class="h-2 w-px bg-white/10" />
        <span :title="new Date(resource.createdAt).toLocaleString('zh-CN')">
          {{ formatRelative(resource.createdAt) }}
        </span>
      </div>
    </div>
  </article>
</template>
