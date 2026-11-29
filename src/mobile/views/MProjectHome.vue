<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../../lib/api'
import { coverStyle } from '../../lib/cover'
import { formatDuration, formatRelative } from '../../lib/format'
import { theme, toggleTheme } from '../../lib/theme'
import type { Project, ProjectTab, Ratio } from '../../lib/types'
import MResources from './MResources.vue'
import MShots from './MShots.vue'

const props = defineProps<{ id: number; tab: ProjectTab; shotId: number }>()

const project = ref<Project | null>(null)
const error = ref('')

const isDark = computed(() => theme.value === 'dark')

async function load() {
  try {
    project.value = await api.getProject(props.id)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

onMounted(load)

// 分镜增删会改 shotCount / durationSec，回到概览补一次，别让统计停在旧值
watch(
  () => props.tab,
  (t) => {
    if (t === 'overview') void load()
  },
)

const NAV: { key: ProjectTab; label: string; icon: string; pending?: boolean }[] = [
  { key: 'overview', label: '概览', icon: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z' },
  {
    key: 'resources',
    label: '资源',
    icon: 'M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z',
  },
  {
    key: 'shots',
    label: '分镜',
    icon: 'M4 5h16v14H4zM8 5v14M16 5v14M4 9h4M4 15h4M16 9h4M16 15h4',
  },
  {
    key: 'workflows',
    label: '工作流',
    icon: 'M12 3l8 4.5-8 4.5-8-4.5L12 3zM4 12l8 4.5 8-4.5M4 16.5L12 21l8-4.5',
    pending: true,
  },
  {
    key: 'export',
    label: '导出',
    icon: 'M6 4l12 12M18 4L6 16M6 18a2 2 0 100-4 2 2 0 000 4zM18 18a2 2 0 100-4 2 2 0 000 4z',
    pending: true,
  },
]

const currentLabel = computed(() => {
  if (props.tab === 'shots' && props.shotId) return '分镜详情'
  return NAV.find((n) => n.key === props.tab)?.label ?? '概览'
})

function href(key: ProjectTab): string {
  return key === 'overview' ? `#/m/p/${props.id}` : `#/m/p/${props.id}/${key}`
}

const PENDING_DESC: Record<string, string> = {
  workflows: 'ComfyUI API JSON 导入与字段映射',
  export: '时间线排序 + ffmpeg 出片',
}

const defaultRatio = computed<Ratio>(() => (project.value?.defaultRatio as Ratio) ?? '16:9')
</script>

<template>
  <div class="min-h-full">
    <header class="sticky top-0 z-20 border-b border-line bg-canvas/90 pt-[env(safe-area-inset-top)] backdrop-blur-md">
      <div class="flex h-12 items-center gap-1 px-2">
        <a href="#/m" class="grid size-9 place-items-center rounded-full text-fg-body active:bg-soft" aria-label="返回项目列表">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
            <path d="M15 5l-7 7 7 7" />
          </svg>
        </a>
        <div class="min-w-0 flex-1">
          <p class="truncate text-[14px] font-medium leading-tight text-fg">{{ project?.name ?? '…' }}</p>
          <p class="truncate text-[10.5px] leading-tight text-fg-subtle">{{ currentLabel }}</p>
        </div>
        <button
          type="button"
          class="grid size-9 place-items-center rounded-full text-fg-muted active:bg-soft"
          :aria-label="isDark ? '切换到浅色主题' : '切换到深色主题'"
          @click="toggleTheme"
        >
          <svg
            v-if="isDark"
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
          </svg>
          <svg
            v-else
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path d="M20 14.5A8.5 8.5 0 019.5 4a8.5 8.5 0 1010.5 10.5z" />
          </svg>
        </button>
      </div>
    </header>

    <main class="px-4 pb-[calc(env(safe-area-inset-bottom)+76px)] pt-3">
      <p v-if="error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2.5 text-[12.5px] text-danger">
        {{ error }}
        <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
      </p>

      <template v-else-if="project">
        <!-- 概览 -->
        <div v-if="tab === 'overview'" class="flex flex-col gap-3">
          <div class="overflow-hidden rounded-2xl border border-line bg-panel/60">
            <div class="h-[104px]" :style="coverStyle(project.cover)" />
            <div class="px-3.5 pb-3.5 pt-3">
              <h1 class="text-[17px] font-semibold tracking-tight text-fg">{{ project.name }}</h1>
              <p class="mt-1 text-[12.5px] leading-relaxed text-fg-subtle">{{ project.description || '暂无描述' }}</p>

              <div class="mt-3 grid grid-cols-2 gap-2">
                <div class="rounded-xl border border-line bg-canvas/50 px-2.5 py-2">
                  <p class="text-[10.5px] text-fg-subtle">分镜</p>
                  <p class="mt-0.5 font-mono text-[15px] text-fg">{{ project.shotCount }}</p>
                </div>
                <div class="rounded-xl border border-line bg-canvas/50 px-2.5 py-2">
                  <p class="text-[10.5px] text-fg-subtle">成片时长</p>
                  <p class="mt-0.5 font-mono text-[15px] text-fg">
                    {{ project.durationSec > 0 ? formatDuration(Math.round(project.durationSec)) : '—' }}
                  </p>
                </div>
                <div class="rounded-xl border border-line bg-canvas/50 px-2.5 py-2">
                  <p class="text-[10.5px] text-fg-subtle">默认比例</p>
                  <p class="mt-0.5 font-mono text-[15px] text-fg">{{ project.defaultRatio }}</p>
                </div>
                <div class="rounded-xl border border-line bg-canvas/50 px-2.5 py-2">
                  <p class="text-[10.5px] text-fg-subtle">最近更新</p>
                  <p class="mt-0.5 text-[13px] text-fg">{{ formatRelative(project.updatedAt) }}</p>
                </div>
              </div>
            </div>
          </div>

          <a
            :href="href('shots')"
            class="flex items-center gap-3 rounded-2xl border border-violet-500/25 bg-violet-500/[0.07] px-3.5 py-3 active:bg-violet-500/[0.12]"
          >
            <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-violet-500/15 text-brand">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path d="M4 5h16v14H4zM8 5v14M16 5v14M4 9h4M4 15h4M16 9h4M16 15h4" />
              </svg>
            </span>
            <span class="min-w-0 flex-1">
              <span class="block text-[14px] text-fg">分镜</span>
              <span class="mt-0.5 block text-[11.5px] text-fg-subtle">编排片段与候选版本，顺序即成片顺序</span>
            </span>
            <svg class="shrink-0 text-fg-faint" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 5l7 7-7 7" />
            </svg>
          </a>

          <a
            :href="href('resources')"
            class="flex items-center gap-3 rounded-2xl border border-line bg-panel/60 px-3.5 py-3 active:bg-raised/60"
          >
            <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-soft text-fg-muted">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z" />
              </svg>
            </span>
            <span class="min-w-0 flex-1">
              <span class="block text-[14px] text-fg">资源</span>
              <span class="mt-0.5 block text-[11.5px] text-fg-subtle">上传视频 / 图片 / 音频 / 文本，可剪辑与抽帧</span>
            </span>
            <svg class="shrink-0 text-fg-faint" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 5l7 7-7 7" />
            </svg>
          </a>

          <div
            v-for="item in NAV.filter((n) => n.pending)"
            :key="item.key"
            class="flex items-center gap-3 rounded-2xl border border-line bg-panel/40 px-3.5 py-3"
          >
            <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-soft text-fg-subtle">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path :d="item.icon" />
              </svg>
            </span>
            <span class="min-w-0 flex-1">
              <span class="flex items-center gap-1.5 text-[14px] text-fg-body">
                {{ item.label }}
                <i class="rounded bg-soft px-1 py-px text-[9.5px] not-italic text-fg-subtle">待实现</i>
              </span>
              <span class="mt-0.5 block text-[11.5px] text-fg-subtle">{{ PENDING_DESC[item.key] }}</span>
            </span>
          </div>
        </div>

        <!-- 资源 -->
        <MResources v-else-if="tab === 'resources'" :project-id="id" />

        <!-- 分镜 -->
        <MShots
          v-else-if="tab === 'shots'"
          :project-id="id"
          :shot-id="shotId"
          :default-ratio="defaultRatio"
        />

        <!-- 工作流 / 导出：占位 -->
        <div v-else class="rounded-2xl border border-line bg-panel/40 px-4 py-10 text-center">
          <p class="text-[14px] text-fg-body">{{ currentLabel }}还没做</p>
          <p class="mt-1.5 text-[12px] leading-relaxed text-fg-subtle">
            {{ tab === 'workflows' ? PENDING_DESC.workflows : PENDING_DESC.export }}
          </p>
          <a
            :href="href('resources')"
            class="mt-4 inline-flex h-10 items-center rounded-xl border border-line bg-raised/60 px-4 text-[13.5px] text-fg active:bg-raised"
          >
            先去管资源
          </a>
        </div>
      </template>

      <div v-else class="h-40 animate-pulse rounded-2xl border border-line bg-panel/50" />
    </main>

    <!-- 底部导航 -->
    <nav class="fixed inset-x-0 bottom-0 z-20 border-t border-line bg-canvas/95 backdrop-blur-md">
      <div class="flex pb-[env(safe-area-inset-bottom)]">
        <a
          v-for="item in NAV"
          :key="item.key"
          :href="href(item.key)"
          class="flex flex-1 flex-col items-center gap-0.5 pb-1.5 pt-2"
          :class="item.key === tab ? 'text-brand' : 'text-fg-subtle'"
        >
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
            <path :d="item.icon" />
          </svg>
          <span class="text-[10px] leading-none">{{ item.label }}</span>
        </a>
      </div>
    </nav>
  </div>
</template>
