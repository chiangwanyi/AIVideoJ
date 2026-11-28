<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../lib/api'
import { coverStyle } from '../lib/cover'
import type { Project } from '../lib/types'

const props = defineProps<{ id: number }>()

const project = ref<Project | null>(null)
const error = ref('')

onMounted(async () => {
  try {
    project.value = await api.getProject(props.id)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
})

const pending = [
  { title: '镜头', desc: '生成、抽卡、候选版本管理' },
  { title: '素材库', desc: '图片 / 视频 / 音频，被工作流引用' },
  { title: '工作流', desc: 'ComfyUI API JSON 导入与字段映射' },
  { title: '合成导出', desc: '时间线排序 + ffmpeg 出片' },
]
</script>

<template>
  <div class="min-h-full">
    <header class="sticky top-0 z-20 border-b border-white/[0.06] bg-zinc-950/85 backdrop-blur-md">
      <div class="flex h-[52px] items-center gap-4 px-5">
        <a href="#/" class="flex items-center gap-2.5">
          <div
            class="grid size-[26px] place-items-center rounded-lg bg-gradient-to-br from-violet-500 to-cyan-400 text-[10px] font-extrabold tracking-tighter text-zinc-950"
          >
            AI
          </div>
          <span class="text-[13px] font-semibold tracking-wide text-zinc-100">AIVideoJ</span>
        </a>
        <nav class="flex items-center gap-1.5 text-[12.5px] text-zinc-600">
          <a href="#/" class="transition hover:text-zinc-300">项目</a>
          <span>/</span>
          <span class="text-zinc-200">{{ project?.name ?? '…' }}</span>
        </nav>
      </div>
    </header>

    <main class="mx-auto max-w-[1180px] px-6 pb-20 pt-5">
      <p v-if="error" class="rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-rose-300">
        {{ error }}
      </p>

      <template v-else-if="project">
        <div class="flex items-start gap-4">
          <div class="h-16 w-28 shrink-0 rounded-lg border border-white/10" :style="coverStyle(project.cover)" />
          <div class="min-w-0">
            <h1 class="truncate text-[17px] font-semibold tracking-tight text-zinc-100">
              {{ project.name }}
            </h1>
            <p class="mt-0.5 text-[12px] text-zinc-500">
              {{ project.description || '暂无描述' }} · 默认 {{ project.defaultRatio }}
            </p>
          </div>
        </div>

        <div class="mt-6 rounded-xl border border-white/[0.07] bg-zinc-900/40 px-5 py-8">
          <p class="text-[13px] text-zinc-300">项目已建好，项目内的功能还没实现</p>
          <p class="mt-1.5 text-[11.5px] leading-relaxed text-zinc-500">
            本轮只落地了首页的项目模块（SQLite 存储 + 增删改查）。下面四块按原型顺序后续逐个实现。
          </p>

          <div class="mt-5 grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-2.5">
            <div
              v-for="item in pending"
              :key="item.title"
              class="rounded-lg border border-white/[0.06] bg-zinc-950/60 px-3 py-2.5"
            >
              <p class="text-[12px] text-zinc-300">
                {{ item.title }}
                <span class="ml-1 rounded bg-white/[0.06] px-1 py-px text-[10px] text-zinc-500">待实现</span>
              </p>
              <p class="mt-0.5 text-[11px] text-zinc-600">{{ item.desc }}</p>
            </div>
          </div>

          <a
            href="#/"
            class="mt-6 inline-flex h-[30px] items-center rounded-lg border border-white/10 bg-zinc-800/60 px-3.5 text-[12.5px] text-zinc-200 transition hover:bg-zinc-800"
          >
            返回项目列表
          </a>
        </div>
      </template>

      <div v-else class="h-32 animate-pulse rounded-xl border border-white/[0.06] bg-zinc-900/50" />
    </main>
  </div>
</template>
