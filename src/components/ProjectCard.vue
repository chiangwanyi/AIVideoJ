<script setup lang="ts">
import { coverStyle } from '../lib/cover'
import { formatDuration, formatRelative } from '../lib/format'
import type { Project } from '../lib/types'

defineProps<{ project: Project }>()

const emit = defineEmits<{
  open: []
  menu: [event: MouseEvent]
}>()
</script>

<template>
  <article
    class="group cursor-pointer overflow-hidden rounded-xl border border-line bg-panel/70 transition duration-150 hover:-translate-y-px hover:border-line-strong hover:shadow-[0_8px_24px_-12px_rgba(0,0,0,.9)]"
    @click="emit('open')"
  >
    <div class="relative h-[132px]" :style="coverStyle(project.cover)">
      <div class="absolute inset-0 bg-gradient-to-b from-transparent from-40% to-canvas/95" />

      <div class="absolute bottom-2.5 left-3 flex items-center gap-1.5">
        <span
          class="rounded border border-white/15 bg-black/55 px-1.5 py-px text-[10.5px] text-white/90 backdrop-blur-sm"
        >
          {{ project.defaultRatio }}
        </span>
        <span
          v-if="project.shotCount > 0"
          class="rounded border border-white/15 bg-black/55 px-1.5 py-px text-[10.5px] text-white/90 backdrop-blur-sm"
        >
          {{ project.shotCount }} 分镜
        </span>
      </div>

      <button
        type="button"
        class="hover-only absolute right-2 top-2 grid size-6 place-items-center rounded-md border border-white/15 bg-black/50 text-white/70 opacity-0 backdrop-blur-sm transition hover:bg-black/75 hover:text-white focus-visible:opacity-100 group-hover:opacity-100"
        aria-label="更多操作"
        @click.stop="emit('menu', $event)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
          <circle cx="5" cy="12" r="1.6" />
          <circle cx="12" cy="12" r="1.6" />
          <circle cx="19" cy="12" r="1.6" />
        </svg>
      </button>
    </div>

    <div class="px-3.5 pb-3.5 pt-3">
      <h3 class="truncate text-[13.5px] font-medium text-fg">{{ project.name }}</h3>
      <p class="mt-0.5 truncate text-[11.5px] text-fg-subtle">
        {{ project.description || '暂无描述' }}
      </p>

      <div
        class="mt-2.5 flex items-center gap-2 border-t border-line pt-2.5 text-[11px] text-fg-subtle"
      >
        <span>{{ project.shotCount > 0 ? `${project.shotCount} 个分镜` : '暂无分镜' }}</span>
        <template v-if="project.durationSec > 0">
          <i class="h-2.5 w-px bg-soft-strong" />
          <span>{{ formatDuration(project.durationSec) }}</span>
        </template>
        <span class="ml-auto" :title="new Date(project.updatedAt).toLocaleString('zh-CN')">
          {{ formatRelative(project.updatedAt) }}
        </span>
      </div>
    </div>
  </article>
</template>
