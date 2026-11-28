<script setup lang="ts">
import { onMounted, ref } from 'vue'

type TaskStatus = 'queued' | 'running' | 'done' | 'failed'

interface VideoTask {
  id: string
  prompt: string
  status: TaskStatus
  ratio: string
  duration: number
  createdAt: string
}

const tasks = ref<VideoTask[]>([])
const prompt = ref('')
const submitting = ref(false)
const error = ref('')
const apiOnline = ref(false)

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init)
  if (!res.ok) {
    throw new Error(`请求失败 ${res.status}: ${await res.text()}`)
  }
  return (await res.json()) as T
}

async function loadTasks() {
  try {
    tasks.value = await request<VideoTask[]>('/api/videos')
    apiOnline.value = true
  } catch (e) {
    apiOnline.value = false
    error.value = e instanceof Error ? e.message : String(e)
  }
}

async function createTask() {
  const text = prompt.value.trim()
  if (!text || submitting.value) return
  submitting.value = true
  error.value = ''
  try {
    const task = await request<VideoTask>('/api/videos', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ prompt: text }),
    })
    tasks.value.unshift(task)
    prompt.value = ''
    apiOnline.value = true
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    submitting.value = false
  }
}

const statusMeta: Record<TaskStatus, { label: string; className: string }> = {
  queued: { label: '排队中', className: 'bg-slate-500/15 text-slate-300 border-slate-400/25' },
  running: { label: '生成中', className: 'bg-violet-500/15 text-violet-300 border-violet-400/30' },
  done: { label: '已完成', className: 'bg-emerald-500/15 text-emerald-300 border-emerald-400/30' },
  failed: { label: '失败', className: 'bg-rose-500/15 text-rose-300 border-rose-400/30' },
}

function formatTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('zh-CN', { hour12: false })
}

onMounted(loadTasks)
</script>

<template>
  <div class="min-h-full bg-slate-950">
    <header class="sticky top-0 z-10 border-b border-white/5 bg-slate-950/80 backdrop-blur">
      <div class="mx-auto flex max-w-5xl items-center justify-between px-6 py-4">
        <div class="flex items-center gap-3">
          <div
            class="grid size-9 place-items-center rounded-xl bg-gradient-to-br from-violet-500 to-cyan-400 text-xs font-bold text-slate-950"
          >
            AI
          </div>
          <div>
            <p class="text-sm font-semibold tracking-wide text-slate-100">AIVideoJ</p>
            <p class="text-xs text-slate-500">AI 视频生成工作台</p>
          </div>
        </div>
        <span
          class="flex items-center gap-2 rounded-full border px-3 py-1 text-xs"
          :class="
            apiOnline
              ? 'border-emerald-400/30 bg-emerald-400/10 text-emerald-300'
              : 'border-rose-400/30 bg-rose-400/10 text-rose-300'
          "
        >
          <span
            class="size-1.5 rounded-full"
            :class="apiOnline ? 'bg-emerald-400' : 'bg-rose-400'"
          />
          {{ apiOnline ? '服务在线' : '服务离线' }}
        </span>
      </div>
    </header>

    <main class="mx-auto max-w-5xl px-6 py-10">
      <h1 class="text-2xl font-semibold text-slate-100">把一句话变成一个镜头</h1>
      <p class="mt-2 text-sm text-slate-400">
        描述你想要的画面，提交生成任务。当前后端为本地示例实现，返回模拟任务数据。
      </p>

      <form
        class="mt-6 rounded-2xl border border-white/10 bg-white/[0.03] p-4 focus-within:border-violet-400/40"
        @submit.prevent="createTask"
      >
        <textarea
          v-model="prompt"
          rows="3"
          maxlength="500"
          placeholder="例：黄昏的海边公路，一辆老式敞篷车缓缓驶过，镜头低角度跟随…"
          class="w-full resize-none bg-transparent text-sm leading-relaxed text-slate-100 outline-none placeholder:text-slate-600"
        />
        <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-2 text-xs text-slate-500">
            <span class="rounded-md border border-white/10 px-2 py-1">16:9</span>
            <span class="rounded-md border border-white/10 px-2 py-1">5s</span>
            <span class="hidden sm:inline">{{ prompt.length }}/500</span>
          </div>
          <button
            type="submit"
            :disabled="submitting || !prompt.trim()"
            class="rounded-lg bg-violet-500 px-4 py-2 text-sm font-medium text-white transition hover:bg-violet-400 disabled:cursor-not-allowed disabled:opacity-40"
          >
            {{ submitting ? '提交中…' : '生成视频' }}
          </button>
        </div>
      </form>

      <p v-if="error" class="mt-3 rounded-lg border border-rose-400/30 bg-rose-500/10 px-3 py-2 text-sm text-rose-300">
        {{ error }}
        <button class="ml-2 underline underline-offset-2" type="button" @click="loadTasks">重试</button>
      </p>

      <section class="mt-8">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-medium text-slate-300">任务列表</h2>
          <span class="text-xs text-slate-500">共 {{ tasks.length }} 条</span>
        </div>

        <div v-if="tasks.length" class="mt-4 grid gap-4 sm:grid-cols-2">
          <article
            v-for="task in tasks"
            :key="task.id"
            class="rounded-xl border border-white/10 bg-white/[0.03] p-4 transition hover:border-white/20"
          >
            <div class="flex items-start justify-between gap-3">
              <p class="line-clamp-2 text-sm leading-relaxed text-slate-200">{{ task.prompt }}</p>
              <span
                class="shrink-0 rounded-full border px-2 py-0.5 text-xs"
                :class="statusMeta[task.status].className"
              >
                {{ statusMeta[task.status].label }}
              </span>
            </div>
            <div class="mt-4 flex items-center justify-between text-xs text-slate-500">
              <span>{{ task.ratio }} · {{ task.duration }}s</span>
              <span>{{ formatTime(task.createdAt) }}</span>
            </div>
          </article>
        </div>

        <p
          v-else
          class="mt-4 rounded-xl border border-dashed border-white/10 px-4 py-12 text-center text-sm text-slate-500"
        >
          还没有任务。写好描述后点「生成视频」试试。
        </p>
      </section>
    </main>
  </div>
</template>
