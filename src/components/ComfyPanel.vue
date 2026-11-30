<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api } from '../lib/api'
import { toast } from '../lib/toast'
import type { ComfyConfig, ComfyEnv, ComfyStats, ComfyStatus } from '../lib/types'

/**
 * ComfyUI 分区：接管 Windows 上那个 ComfyUI 进程，并监控 Windows 的内存 / 显存。
 *
 * 后端在 WSL，ComfyUI 在 Windows，中间靠 WSL interop 打通。
 * 后端不是 WSL（或 interop 被关）时 env.supported=false，这里只显示原因，不显示按钮。
 */

const env = ref<ComfyEnv | null>(null)
const status = ref<ComfyStatus | null>(null)
const stats = ref<ComfyStats | null>(null)
const busy = ref<'' | 'start' | 'stop' | 'restart' | 'save'>('')
const error = ref('')

const form = reactive<ComfyConfig>({ pythonExe: '', dir: '', mainPy: 'main.py', args: '', port: 8188 })
const dirty = ref(false)

const supported = computed(() => env.value?.supported ?? false)
const running = computed(() => status.value?.running ?? false)
const configured = computed(() => !!(form.pythonExe.trim() && form.dir.trim()))

/* ---------- 加载 ---------- */

async function loadConfig() {
  try {
    const res = await api.getComfyConfig()
    env.value = res.env
    Object.assign(form, res.config)
    dirty.value = false
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

async function refresh() {
  try {
    const [st, sp] = await Promise.all([api.comfyStatus(), api.comfyStats()])
    status.value = st
    stats.value = sp
    if (!env.value) env.value = { supported: st.supported, reason: st.reason }
  } catch {
    // 轮询失败不弹 toast（后端重启时会连着失败几十次），保留上一次数据
  }
}

/* ---------- 控制 ---------- */

async function act(kind: 'start' | 'stop' | 'restart') {
  if (busy.value) return
  busy.value = kind
  error.value = ''
  try {
    const run =
      kind === 'start' ? api.comfyStart() : kind === 'stop' ? api.comfyStop() : api.comfyRestart()
    const res = await run
    status.value = res.status
    toast(kind === 'stop' ? 'ComfyUI 已停止' : 'ComfyUI 已启动', 'success')
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = ''
    await refresh()
  }
}

async function save() {
  busy.value = 'save'
  error.value = ''
  try {
    const res = await api.saveComfyConfig({
      pythonExe: form.pythonExe.trim(),
      dir: form.dir.trim(),
      mainPy: form.mainPy.trim() || 'main.py',
      args: form.args.trim(),
      port: Number(form.port) || 8188,
    })
    Object.assign(form, res.config)
    env.value = res.env
    dirty.value = false
    toast('配置已保存', 'success')
    await refresh()
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = ''
  }
}

function touch() {
  dirty.value = true
}

/* ---------- 轮询 ---------- */

let timer: number | undefined

function startPolling() {
  stopPolling()
  timer = window.setInterval(() => {
    if (!document.hidden && supported.value) refresh()
  }, 3000)
}

function stopPolling() {
  if (timer !== undefined) {
    window.clearInterval(timer)
    timer = undefined
  }
}

onMounted(async () => {
  await loadConfig()
  await refresh()
  startPolling()
})

onBeforeUnmount(stopPolling)

/* ---------- 展示辅助 ---------- */

function fmtSize(mb: number): string {
  if (!mb) return '0 MB'
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`
  return `${Math.round(mb)} MB`
}

function level(p: number): string {
  if (p >= 90) return 'bg-rose-500'
  if (p >= 75) return 'bg-amber-400'
  return 'bg-emerald-500'
}

function levelText(p: number): string {
  if (p >= 90) return 'text-danger'
  if (p >= 75) return 'text-warning'
  return 'text-success'
}

const memory = computed(() => stats.value?.memory ?? null)
const gpus = computed(() => stats.value?.gpus ?? [])
</script>

<template>
  <div class="space-y-3">
    <!-- 环境不支持：只说明原因，不给按钮 -->
    <section
      v-if="env && !env.supported"
      class="rounded-xl border border-line bg-panel/40 px-4 py-3.5"
    >
      <p class="flex items-baseline gap-2 text-[13px] font-medium text-fg">
        <span class="shrink-0 rounded bg-amber-500/15 px-1.5 py-px text-[10px] font-normal text-warning">
          不可用
        </span>
        当前后端不能控制 Windows 进程
      </p>
      <p class="mt-1.5 text-[11.5px] leading-relaxed text-fg-subtle">{{ env.reason }}</p>
      <p class="mt-1.5 text-[11px] leading-relaxed text-fg-faint">
        这个模块要求后端跑在 WSL（而不是纯 Linux 容器），且 wsl.conf 里没有关掉 interop。
      </p>
    </section>

    <template v-else>
      <!-- 进程状态 + 控制 -->
      <section class="rounded-xl border border-line bg-panel/40 p-4">
        <div class="flex flex-wrap items-start gap-x-3 gap-y-2">
          <div class="min-w-0 flex-1">
            <p class="flex items-center gap-2 text-[13px] font-medium text-fg">
              <span
                class="size-2 shrink-0 rounded-full"
                :class="running ? 'bg-emerald-500' : 'bg-fg-faint'"
              />
              <span>{{ running ? '运行中' : '已停止' }}</span>
              <span class="font-mono text-[11px] font-normal text-fg-subtle">:{{ status?.port ?? form.port }}</span>
            </p>
            <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11.5px] text-fg-subtle">
              <template v-if="running">
                <span>PID <span class="font-mono text-fg-muted">{{ status?.pid }}</span></span>
                <span v-if="status?.process" class="text-fg-faint">·</span>
                <span v-if="status?.process" class="font-mono text-[11px]">{{ status.process }}</span>
              </template>
              <span v-else-if="!configured" class="text-warning">先在下面填解释器路径和 ComfyUI 目录</span>
              <span v-else>端口 {{ status?.port }} 上没有监听</span>
            </p>
          </div>

          <div class="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              :disabled="!!busy || running || !configured"
              class="h-[27px] rounded-lg bg-violet-600 px-2.5 text-[11.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-soft disabled:text-fg-subtle"
              @click="act('start')"
            >
              {{ busy === 'start' ? '启动中…' : '启动' }}
            </button>
            <button
              type="button"
              :disabled="!!busy || !configured"
              class="h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:cursor-not-allowed disabled:text-fg-subtle"
              @click="act('restart')"
            >
              {{ busy === 'restart' ? '重启中…' : '重启' }}
            </button>
            <button
              type="button"
              :disabled="!!busy || !running"
              class="h-[27px] rounded-lg border border-rose-500/25 bg-canvas px-2.5 text-[11.5px] text-danger transition hover:border-rose-500/50 disabled:cursor-not-allowed disabled:border-line disabled:text-fg-subtle"
              @click="act('stop')"
            >
              {{ busy === 'stop' ? '停止中…' : '停止' }}
            </button>
          </div>
        </div>

        <p
          v-if="error || status?.lastError"
          class="mt-2.5 rounded-lg border border-rose-500/30 bg-rose-500/[0.07] px-2.5 py-2 text-[11.5px] leading-relaxed text-danger"
        >
          {{ error || status?.lastError }}
        </p>

        <p class="mt-2 text-[10.5px] leading-relaxed text-fg-faint">
          启动会等到端口真正在监听才返回（冷启动最长 180s）。停止走
          <code class="font-mono">taskkill /T /F</code>，连同子进程一起收掉。
        </p>
      </section>

      <!-- 资源监控 -->
      <section class="rounded-xl border border-line bg-panel/40 p-4">
        <div class="flex items-baseline justify-between">
          <p class="text-[12.5px] font-medium text-fg">Windows 资源占用</p>
          <p class="text-[10.5px] text-fg-faint">每 3 秒刷新 · 数据取自 Windows 侧</p>
        </div>

        <!-- 内存 -->
        <div class="mt-3">
          <div class="flex items-baseline justify-between text-[11.5px]">
            <span class="text-fg-body">物理内存</span>
            <span v-if="memory" class="font-mono text-fg-subtle">
              <span :class="levelText(memory.percent)">{{ fmtSize(memory.usedMB) }}</span>
              / {{ fmtSize(memory.totalMB) }}
              <span class="ml-1.5 text-fg-muted">{{ memory.percent }}%</span>
            </span>
            <span v-else class="text-fg-faint">{{ stats?.memoryError || '读取中…' }}</span>
          </div>
          <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-soft">
            <div
              class="h-full rounded-full transition-all duration-500"
              :class="level(memory?.percent ?? 0)"
              :style="{ width: `${Math.min(memory?.percent ?? 0, 100)}%` }"
            />
          </div>
        </div>

        <!-- 显存：一张卡一条 -->
        <div v-if="gpus.length" class="mt-4 space-y-3">
          <div v-for="g in gpus" :key="g.index">
            <div class="flex items-baseline justify-between text-[11.5px]">
              <span class="truncate text-fg-body">{{ g.name }}</span>
              <span class="shrink-0 font-mono text-fg-subtle">
                <span :class="levelText(g.percent)">{{ fmtSize(g.usedMB) }}</span>
                / {{ fmtSize(g.totalMB) }}
                <span class="ml-1.5 text-fg-muted">{{ g.percent }}%</span>
              </span>
            </div>
            <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-soft">
              <div
                class="h-full rounded-full transition-all duration-500"
                :class="level(g.percent)"
                :style="{ width: `${Math.min(g.percent, 100)}%` }"
              />
            </div>
            <p class="mt-1 flex items-center gap-2 text-[10.5px] text-fg-faint">
              <span>GPU 利用率 {{ g.utilPercent }}%</span>
              <span>·</span>
              <span>温度 {{ g.tempC }}°C</span>
              <span>·</span>
              <span>空闲 {{ fmtSize(g.freeMB) }}</span>
            </p>
          </div>
        </div>
        <p v-else-if="stats?.gpuError" class="mt-3 text-[11px] text-fg-faint">
          显存读取失败：{{ stats.gpuError }}
        </p>
      </section>

      <!-- 启动配置 -->
      <section class="rounded-xl border border-line bg-panel/40 p-4">
        <div class="flex items-baseline justify-between">
          <p class="text-[12.5px] font-medium text-fg">启动配置</p>
          <p class="text-[10.5px] text-fg-faint">路径填 Windows 侧绝对路径</p>
        </div>

        <div class="mt-3 grid gap-3 lg:grid-cols-2">
          <label class="block">
            <span class="text-[11.5px] text-fg-body">Python 解释器</span>
            <input
              v-model="form.pythonExe"
              class="mt-1 h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
              placeholder="D:\ComfyUI\python_embeded\python.exe"
              spellcheck="false"
              @input="touch"
            />
            <span class="mt-1 block text-[10.5px] text-fg-faint">
              便携版会自动加 <code class="font-mono">-s</code>（不加载用户 site-packages）
            </span>
          </label>

          <label class="block">
            <span class="text-[11.5px] text-fg-body">ComfyUI 目录</span>
            <input
              v-model="form.dir"
              class="mt-1 h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
              placeholder="D:\ComfyUI"
              spellcheck="false"
              @input="touch"
            />
            <span class="mt-1 block text-[10.5px] text-fg-faint">进程的工作目录，入口文件相对它解析</span>
          </label>

          <label class="block">
            <span class="text-[11.5px] text-fg-body">入口文件</span>
            <input
              v-model="form.mainPy"
              class="mt-1 h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
              placeholder="main.py"
              spellcheck="false"
              @input="touch"
            />
          </label>

          <label class="block">
            <span class="text-[11.5px] text-fg-body">端口</span>
            <input
              v-model.number="form.port"
              type="number"
              min="1"
              max="65535"
              class="mt-1 h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
              @input="touch"
            />
          </label>

          <label class="block lg:col-span-2">
            <span class="text-[11.5px] text-fg-body">附加参数</span>
            <input
              v-model="form.args"
              class="mt-1 h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
              placeholder="--listen 0.0.0.0 --port 8188"
              spellcheck="false"
              @input="touch"
            />
            <span class="mt-1 block text-[10.5px] leading-relaxed text-fg-faint">
              按空格切分，不支持带空格的引号参数。ComfyUI 默认只监听 127.0.0.1，
              以后要从 WSL 直连 <code class="font-mono">/prompt</code> 就得加 <code class="font-mono">--listen 0.0.0.0</code>。
            </span>
          </label>
        </div>

        <div class="mt-3 flex items-center gap-2">
          <button
            type="button"
            :disabled="busy === 'save' || !dirty"
            class="h-[29px] rounded-lg bg-violet-600 px-3 text-[12px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-soft disabled:text-fg-subtle"
            @click="save"
          >
            {{ busy === 'save' ? '保存中…' : '保存配置' }}
          </button>
          <span v-if="dirty" class="text-[10.5px] text-warning">有未保存的改动</span>
        </div>
      </section>

      <!-- 启动日志 -->
      <details
        v-if="status?.logTail"
        class="rounded-xl border border-line bg-panel/40 px-4 py-3"
      >
        <summary class="cursor-pointer text-[12px] text-fg-body">最近启动输出</summary>
        <pre
          class="mt-2 max-h-[260px] overflow-auto whitespace-pre-wrap break-words rounded-lg border border-line bg-canvas/70 px-3 py-2 font-mono text-[10.5px] leading-relaxed text-fg-muted"
        >{{ status.logTail }}</pre>
      </details>
    </template>
  </div>
</template>
