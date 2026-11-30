<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import ThemeToggle from '../components/ThemeToggle.vue'
import { api } from '../lib/api'
import { coverStyle } from '../lib/cover'
import { formatRelative } from '../lib/format'
import { toast } from '../lib/toast'
import type { Project, ProjectTab, Ratio } from '../lib/types'
import ProjectResources from './ProjectResources.vue'
import ProjectShots from './ProjectShots.vue'

const props = defineProps<{ id: number; tab: ProjectTab; shotId?: number }>()

const project = ref<Project | null>(null)

async function loadProject() {
  try {
    project.value = await api.getProject(props.id)
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: loadProject })
  }
}

onMounted(loadProject)

// 分镜增删会改动 shotCount / durationSec，回到概览时补一次，别让统计停在旧值
watch(
  () => props.tab,
  (tab) => {
    if (tab === 'overview') void loadProject()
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
    label: '合成导出',
    icon: 'M6 4l12 12M18 4L6 16M6 18a2 2 0 100-4 2 2 0 000 4zM18 18a2 2 0 100-4 2 2 0 000 4z',
    pending: true,
  },
]

const currentLabel = computed(() => {
  if (props.tab === 'shots' && props.shotId) return '分镜详情'
  return NAV.find((n) => n.key === props.tab)?.label ?? '概览'
})

function href(key: ProjectTab): string {
  return key === 'overview' ? `#/p/${props.id}` : `#/p/${props.id}/${key}`
}

const PENDING_DESC: Record<string, string> = {
  workflows: 'ComfyUI API JSON 导入与字段映射',
  export: '时间线排序 + ffmpeg 出片',
}
</script>

<template>
  <div class="min-h-full">
    <header class="sticky top-0 z-20 border-b border-line bg-canvas/85 backdrop-blur-md">
      <div class="flex h-[52px] items-center gap-3 px-4 sm:gap-4 sm:px-5">
        <a href="#/" class="flex shrink-0 items-center gap-2.5">
          <div
            class="grid size-[26px] place-items-center rounded-lg bg-gradient-to-br from-violet-500 to-cyan-400 text-[10px] font-extrabold tracking-tighter text-zinc-950"
          >
            AI
          </div>
          <span class="hidden text-[13px] font-semibold tracking-wide text-fg sm:inline">AIVideoJ</span>
        </a>
        <!-- 窄屏只留「项目名 / 当前页」，把「项目」这一级省掉，否则面包屑会把标题挤成省略号 -->
        <nav class="flex min-w-0 items-center gap-1.5 text-[12.5px] text-fg-subtle">
          <a href="#/" class="hidden shrink-0 transition hover:text-fg-body sm:inline">项目</a>
          <span class="hidden sm:inline">/</span>
          <span class="min-w-0 max-w-[40vw] truncate text-fg sm:max-w-[240px]">{{ project?.name ?? '…' }}</span>
          <span class="shrink-0">/</span>
          <span class="shrink-0 whitespace-nowrap text-fg-muted">{{ currentLabel }}</span>
        </nav>
        <div class="ml-auto flex items-center gap-2.5">
          <a
            href="#/settings"
            class="grid size-[26px] place-items-center rounded-md border border-line bg-panel text-fg-muted transition hover:border-line-strong hover:bg-soft hover:text-fg"
            title="设置 · 大模型接入"
            aria-label="设置"
          >
            <svg
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6" />
            </svg>
          </a>
          <ThemeToggle />
        </div>
      </div>
    </header>

    <main class="px-4 pb-20 pt-4 sm:px-5 sm:pt-5 lg:px-8">
      <div v-if="project" class="flex flex-col gap-5 md:flex-row md:gap-7">
        <!-- 项目内导航。窄屏退化成横向滚动条，别把子模块藏起来 -->
        <aside class="w-full shrink-0 md:w-[152px]">
          <p class="mb-2 hidden px-2 text-[10px] uppercase tracking-[0.12em] text-fg-subtle md:block">项目内</p>
          <nav
            class="no-scrollbar scroll-fade-x -mx-4 flex gap-1 overflow-x-auto px-4 pb-1 md:mx-0 md:flex-col md:overflow-visible md:px-0 md:pb-0"
          >
            <template v-for="item in NAV" :key="item.key">
              <a
                v-if="!item.pending"
                :href="href(item.key)"
                class="flex shrink-0 items-center gap-2 rounded-lg px-2 py-[7px] text-[12.5px] transition"
                :class="
                  item.key === tab
                    ? 'bg-soft text-fg'
                    : 'text-fg-subtle hover:bg-soft hover:text-fg-body'
                "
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
                >
                  <path :d="item.icon" />
                </svg>
                {{ item.label }}
              </a>
              <!-- 待实现的子模块在窄屏不占导航行：点了只有占位页，白占横向空间 -->
              <span
                v-else
                class="flex shrink-0 cursor-not-allowed items-center gap-2 rounded-lg px-2 py-[7px] text-[12.5px] text-fg-subtle max-md:hidden"
                :title="`${PENDING_DESC[item.key]}（待实现）`"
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
                >
                  <path :d="item.icon" />
                </svg>
                {{ item.label }}
                <span class="ml-auto hidden rounded bg-soft px-1 py-px text-[9.5px] md:inline">待实现</span>
              </span>
            </template>
          </nav>

          <div class="mt-4 hidden border-t border-line pt-3 md:block">
            <p class="px-2 text-[10.5px] leading-relaxed text-fg-subtle">
              资源来自素材库
              <span class="mt-0.5 block whitespace-nowrap font-mono text-[10px] text-fg-subtle">
                data/assets/
              </span>
              <span class="mt-1 block text-[10px] leading-relaxed text-fg-faint">
                项目只存引用，删项目不动素材
              </span>
            </p>
          </div>
        </aside>

        <div class="min-w-0 flex-1">
          <!-- 资源 -->
          <ProjectResources v-if="tab === 'resources'" :project-id="id" />

          <!-- 分镜 -->
          <ProjectShots
            v-else-if="tab === 'shots'"
            :project-id="id"
            :shot-id="shotId ?? 0"
            :default-ratio="(project.defaultRatio as Ratio)"
          />

          <!-- 概览 -->
          <div v-else-if="tab === 'overview'">
            <div class="overflow-hidden rounded-xl border border-line bg-panel/50">
              <div class="h-28" :style="coverStyle(project.cover)" />
              <div class="px-4 py-3.5">
                <h1 class="truncate text-[16px] font-semibold tracking-tight text-fg">
                  {{ project.name }}
                </h1>
                <p class="mt-0.5 text-[12px] text-fg-subtle">{{ project.description || '暂无描述' }}</p>

                <div class="mt-3.5 flex flex-wrap gap-x-6 gap-y-2 text-[11.5px] text-fg-subtle">
                  <span>默认比例 <span class="text-fg-body">{{ project.defaultRatio }}</span></span>
                  <span>创建于 <span class="text-fg-body">{{ formatRelative(project.createdAt) }}</span></span>
                  <span>最近更新 <span class="text-fg-body">{{ formatRelative(project.updatedAt) }}</span></span>
                </div>
              </div>
            </div>

            <div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-2.5">
              <a
                :href="href('shots')"
                class="rounded-lg border border-violet-500/25 bg-violet-500/[0.07] px-3 py-2.5 transition hover:border-violet-500/45 hover:bg-violet-500/[0.11]"
              >
                <p class="text-[12px] text-fg">
                  分镜
                  <span v-if="project.shotCount" class="ml-1 font-mono text-[11px] text-fg-muted">
                    {{ project.shotCount }}
                  </span>
                </p>
                <p class="mt-0.5 text-[11px] text-fg-subtle">编排片段与候选版本，顺序即成片顺序</p>
              </a>
              <a
                :href="href('resources')"
                class="rounded-lg border border-line bg-canvas/60 px-3 py-2.5 transition hover:border-line-strong hover:bg-panel/60"
              >
                <p class="text-[12px] text-fg">资源</p>
                <p class="mt-0.5 text-[11px] text-fg-subtle">从素材库引用视频 / 图片 / 音频 / 文本，供工作流使用</p>
              </a>
              <div
                v-for="item in NAV.filter((n) => n.pending)"
                :key="item.key"
                class="rounded-lg border border-line bg-canvas/60 px-3 py-2.5"
              >
                <p class="text-[12px] text-fg-body">
                  {{ item.label }}
                  <span class="ml-1 rounded bg-soft px-1 py-px text-[10px] text-fg-subtle">待实现</span>
                </p>
                <p class="mt-0.5 text-[11px] text-fg-subtle">{{ PENDING_DESC[item.key] }}</p>
              </div>
            </div>
          </div>

          <!-- 其余子模块：占位 -->
          <div v-else class="rounded-xl border border-line bg-panel/40 px-5 py-10">
            <p class="text-[13px] text-fg-body">{{ currentLabel }}还没做</p>
            <p class="mt-1.5 text-[11.5px] text-fg-subtle">
              {{ tab === 'workflows' ? PENDING_DESC.workflows : PENDING_DESC.export }}
            </p>
            <a
              :href="href('resources')"
              class="mt-4 inline-flex h-[30px] items-center rounded-lg border border-line bg-raised/60 px-3.5 text-[12.5px] text-fg transition hover:bg-raised"
            >
              先去管资源
            </a>
          </div>
        </div>
      </div>

      <div v-else class="h-32 animate-pulse rounded-xl border border-line bg-panel/50" />
    </main>
  </div>
</template>
