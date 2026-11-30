<script setup lang="ts">
import { computed } from 'vue'
import ThemeToggle from './ThemeToggle.vue'
import { WORKBENCH_NAV } from '../lib/nav'
import { activeComfyJobs } from '../lib/comfyTasks'

defineProps<{ active: string }>()

/** 有出图任务在跑时，在「ComfyUI」旁边挂个计数，切换页面也不会以为任务丢了 */
const comfyRunning = computed(() => activeComfyJobs().length)
</script>

<template>
  <aside
    class="z-30 flex shrink-0 flex-col border-line bg-panel/30 max-md:sticky max-md:top-0 max-md:border-b max-md:bg-canvas/90 max-md:backdrop-blur-md md:sticky md:top-0 md:h-screen md:w-[214px] md:border-r"
  >
    <div class="flex h-[52px] shrink-0 items-center gap-2.5 px-4">
      <a href="#/" class="flex items-center gap-2.5">
        <div
          class="grid size-[26px] place-items-center rounded-lg bg-gradient-to-br from-violet-500 to-cyan-400 text-[10px] font-extrabold tracking-tighter text-zinc-950"
        >
          AI
        </div>
        <span class="text-[13px] font-semibold tracking-wide text-fg">AIVideoJ</span>
      </a>
      <!-- 窄屏没有侧边栏底部，主题开关跟到品牌行右侧 -->
      <div class="ml-auto md:hidden">
        <ThemeToggle />
      </div>
    </div>

    <nav
      class="no-scrollbar scroll-fade-x flex items-center gap-1 overflow-x-auto px-2 pb-2 md:mt-1 md:flex-1 md:flex-col md:items-stretch md:overflow-visible md:px-2.5 md:pb-0"
    >
      <p
        class="mb-1.5 hidden shrink-0 px-2 text-[10px] uppercase tracking-[0.12em] text-fg-subtle md:block"
      >
        工作台
      </p>
      <a
        v-for="item in WORKBENCH_NAV"
        :key="item.key"
        :href="item.href"
        class="group flex shrink-0 items-center gap-2 rounded-lg px-2 py-[7px] text-[12.5px] transition"
        :class="
          active === item.key
            ? 'bg-soft text-fg'
            : 'text-fg-subtle hover:bg-soft hover:text-fg-body'
        "
        :aria-current="active === item.key ? 'page' : undefined"
      >
        <svg
          width="14"
          height="14"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="shrink-0 transition"
          :class="active === item.key ? 'text-brand' : 'text-fg-subtle group-hover:text-fg-muted'"
        >
          <path :d="item.icon" />
        </svg>
        <span class="whitespace-nowrap">{{ item.label }}</span>
        <span
          v-if="item.key === 'comfyui' && comfyRunning"
          class="ml-auto flex shrink-0 items-center gap-1 rounded bg-violet-500/15 px-1.5 py-px text-[10px] text-brand"
          :title="`${comfyRunning} 个出图任务在跑`"
        >
          <span class="size-1.5 animate-pulse rounded-full bg-violet-500" />
          {{ comfyRunning }}
        </span>
        <span
          v-else-if="item.pending"
          class="ml-auto hidden rounded bg-soft-strong px-1 py-px text-[9.5px] font-normal text-fg-subtle md:inline"
        >
          待接入
        </span>
      </a>
    </nav>

    <div class="hidden items-center justify-between border-t border-line px-3 py-3 md:flex">
      <span class="text-[11px] text-fg-subtle">外观</span>
      <ThemeToggle />
    </div>
  </aside>
</template>
