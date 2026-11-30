<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api } from '../lib/api'
import { formatRelative } from '../lib/format'
import { toast } from '../lib/toast'
import type { ComfyImage, ComfyT2IMeta, ComfyT2IState } from '../lib/types'

/**
 * ComfyUI → 文生图（Qwen-Image 2.1 Turbo 8 步）。
 *
 * 工作流里最贵的部分（UNET / CLIP / VAE）由 ComfyUI 常驻，这里只负责：
 * 传提示词和参数 → 排队 → 轮询排队位置 → 把成品和本地产出记录展示出来。
 * 图最终落在后端的 data/comfy/，不依赖 ComfyUI 的 /history 还活着。
 */

const meta = ref<ComfyT2IMeta | null>(null)
const history = ref<ComfyImage[]>([])
const loading = ref(true)
const submitting = ref(false)

const form = reactive({
  prompt: '',
  negativePrompt: '',
  aspectRatio: '3:4 (Portrait Standard)',
  megapixels: 1,
  seed: randomSeed(),
  enhancePrompt: true,
})

const activeId = ref(0)
const job = reactive({
  promptId: '',
  state: 'unknown' as ComfyT2IState,
  position: 0,
  elapsedMs: 0,
  error: '',
})
const result = ref<ComfyImage | null>(null)

const running = computed(() => job.state === 'queued' || job.state === 'running')
const aspects = computed(() => meta.value?.aspects ?? [])
const current = computed<ComfyImage | null>(
  () => result.value ?? history.value.find((h) => h.id === activeId.value) ?? history.value[0] ?? null,
)
const canGenerate = computed(
  () => !!meta.value?.reachable && !submitting.value && !running.value && form.prompt.trim().length > 0,
)

function randomSeed(): number {
  return Math.floor(Math.random() * 2 ** 31)
}

function aspectLabel(v: string): string {
  const m = v.match(/^(\S+)\s*\((.+)\)$/)
  return m ? m[1] : v
}

async function loadMeta() {
  try {
    meta.value = await api.comfyT2IMeta()
    if (meta.value.defaults.aspectRatio && !aspects.value.includes(form.aspectRatio)) {
      form.aspectRatio = meta.value.defaults.aspectRatio
    }
  } catch (e) {
    meta.value = {
      reachable: false,
      reason: e instanceof Error ? e.message : String(e),
      aspects: [],
      defaults: { aspectRatio: form.aspectRatio, megapixels: 1 },
    }
  }
}

async function loadHistory() {
  try {
    const res = await api.listComfyImages(40)
    history.value = res.items
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  }
}

async function generate() {
  if (!canGenerate.value) return
  submitting.value = true
  job.error = ''
  try {
    const res = await api.comfyT2IGenerate({
      prompt: form.prompt.trim(),
      negativePrompt: form.negativePrompt.trim(),
      aspectRatio: form.aspectRatio,
      megapixels: Number(form.megapixels) || 1,
      seed: Number(form.seed) || 0,
      enhancePrompt: form.enhancePrompt,
    })
    job.promptId = res.promptId
    job.state = 'queued'
    job.position = 0
    job.elapsedMs = 0
    result.value = null
    startPolling()
  } catch (e) {
    job.state = 'failed'
    job.error = e instanceof Error ? e.message : String(e)
  } finally {
    submitting.value = false
  }
}

/* ---------- 轮询：任务只跑一次，拿到结果就停 ---------- */

let timer: number | undefined

function startPolling() {
  stopPolling()
  timer = window.setInterval(poll, 2000)
  void poll()
}

function stopPolling() {
  if (timer !== undefined) {
    window.clearInterval(timer)
    timer = undefined
  }
}

async function poll() {
  if (!job.promptId) return
  try {
    const st = await api.comfyT2IStatus(job.promptId)
    job.state = st.state
    job.position = st.position ?? 0
    job.elapsedMs = st.elapsedMs
    job.error = st.error ?? ''
    if (st.state === 'done') {
      stopPolling()
      result.value = st.images[0] ?? null
      await loadHistory()
      if (result.value) activeId.value = result.value.id
      toast('出图完成', 'success')
    } else if (st.state === 'failed' || st.state === 'unknown') {
      stopPolling()
      if (st.state === 'unknown' && !job.error) {
        job.error = 'ComfyUI 里查不到这个任务了（多半是它被重启过）'
      }
    }
  } catch (e) {
    // 轮询失败不打断：后端重启/ComfyUI 忙碌都会连着失败几次
    job.error = e instanceof Error ? e.message : String(e)
  }
}

function pick(img: ComfyImage) {
  activeId.value = img.id
  result.value = null
}

function reuse(img: ComfyImage) {
  form.prompt = img.prompt
  form.negativePrompt = img.negativePrompt
  form.aspectRatio = img.aspectRatio
  form.megapixels = img.megapixels
  form.seed = img.seed
  form.enhancePrompt = img.enhancePrompt
}

function reroll() {
  form.seed = randomSeed()
}

function elapsedText(ms: number): string {
  const s = Math.round(ms / 1000)
  return s < 60 ? `${s}s` : `${Math.floor(s / 60)}m${String(s % 60).padStart(2, '0')}s`
}

onMounted(async () => {
  loading.value = true
  await Promise.all([loadMeta(), loadHistory()])
  loading.value = false
})

onBeforeUnmount(stopPolling)
</script>

<template>
  <div class="space-y-3">
    <!-- ComfyUI 没连上：只说明原因，不给生成按钮 -->
    <section
      v-if="meta && !meta.reachable"
      class="rounded-xl border border-line bg-panel/40 px-4 py-3.5"
    >
      <p class="flex items-baseline gap-2 text-[13px] font-medium text-fg">
        <span class="shrink-0 rounded bg-amber-500/15 px-1.5 py-px text-[10px] font-normal text-warning">
          未连接
        </span>
        ComfyUI 没在跑，或后端找不到它
      </p>
      <p class="mt-1.5 text-[11.5px] leading-relaxed text-fg-subtle">{{ meta.reason }}</p>
      <p class="mt-1.5 text-[11px] leading-relaxed text-fg-faint">
        先去「进程」页启动 ComfyUI；模型和节点都齐了再回来生成。
      </p>
      <button
        type="button"
        class="mt-2.5 h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg"
        @click="loadMeta"
      >
        重新检测
      </button>
    </section>

    <div class="grid gap-3 xl:grid-cols-[minmax(0,360px)_minmax(0,1fr)]">
      <!-- 左：参数 -->
      <section class="rounded-xl border border-line bg-panel/40 p-4">
        <div class="flex items-baseline justify-between">
          <p class="text-[12.5px] font-medium text-fg">生成参数</p>
          <p class="text-[10.5px] text-fg-faint">Qwen-Image 2.1 Turbo · 8 步</p>
        </div>

        <label class="mt-3 block">
          <span class="text-[11.5px] text-fg-body">提示词</span>
          <textarea
            v-model="form.prompt"
            rows="5"
            placeholder="画面描述。开启提示词优化后写中文就行，模型会改写成英文长段落。"
            class="mt-1 w-full resize-y rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12px] leading-relaxed text-fg outline-none transition focus:border-violet-500/50"
            @keydown.ctrl.enter.prevent="generate"
            @keydown.meta.enter.prevent="generate"
          />
          <span class="mt-1 block text-[10.5px] text-fg-faint">Ctrl / ⌘ + Enter 直接生成</span>
        </label>

        <label class="mt-3 block">
          <span class="text-[11.5px] text-fg-body">负向提示词<span class="ml-1 text-fg-faint">（可空）</span></span>
          <textarea
            v-model="form.negativePrompt"
            rows="2"
            placeholder="不想出现的东西"
            class="mt-1 w-full resize-y rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12px] leading-relaxed text-fg outline-none transition focus:border-violet-500/50"
          />
        </label>

        <div class="mt-3 grid grid-cols-2 gap-3">
          <label class="block">
            <span class="text-[11.5px] text-fg-body">画幅</span>
            <select
              v-model="form.aspectRatio"
              class="mt-1 h-[30px] w-full rounded-lg border border-line bg-canvas px-2 text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
            >
              <option v-for="a in aspects" :key="a" :value="a">{{ aspectLabel(a) }}</option>
            </select>
          </label>

          <label class="block">
            <span class="text-[11.5px] text-fg-body">像素总量</span>
            <div class="mt-1 flex items-center gap-1.5">
              <input
                v-model.number="form.megapixels"
                type="number"
                min="0.1"
                max="16"
                step="0.1"
                class="h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
              />
              <span class="shrink-0 text-[11px] text-fg-subtle">MP</span>
            </div>
          </label>
        </div>
        <p class="mt-1 text-[10.5px] text-fg-faint">
          实际尺寸由 ComfyUI 按画幅和像素总量算，取 32 的倍数。
        </p>

        <label class="mt-3 block">
          <span class="text-[11.5px] text-fg-body">种子</span>
          <div class="mt-1 flex items-center gap-1.5">
            <input
              v-model.number="form.seed"
              type="number"
              min="0"
              class="h-[30px] w-full rounded-lg border border-line bg-canvas px-2.5 font-mono text-[11.5px] text-fg outline-none transition focus:border-violet-500/50"
            />
            <button
              type="button"
              class="h-[30px] shrink-0 rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg"
              @click="reroll"
            >
              换一个
            </button>
          </div>
        </label>

        <label class="mt-3 flex items-start gap-2">
          <input v-model="form.enhancePrompt" type="checkbox" class="mt-[3px] size-3.5 accent-violet-600" />
          <span class="text-[11.5px] leading-relaxed text-fg-body">
            提示词优化
            <span class="block text-[10.5px] text-fg-faint">
              先用本地 Qwen3.5 把描述改写成英文长段落再出图；关掉则严格按原文。
            </span>
          </span>
        </label>

        <button
          type="button"
          :disabled="!canGenerate"
          class="mt-3.5 h-[31px] w-full rounded-lg bg-violet-600 text-[12.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-soft disabled:text-fg-subtle"
          @click="generate"
        >
          {{ submitting ? '提交中…' : running ? '生成中…' : '生成' }}
        </button>
      </section>

      <!-- 右：结果 -->
      <section class="min-w-0 rounded-xl border border-line bg-panel/40 p-4">
        <div class="flex items-baseline justify-between gap-3">
          <p class="text-[12.5px] font-medium text-fg">输出</p>
          <p class="truncate text-[10.5px] text-fg-faint">
            <template v-if="current">
              {{ current.width }}×{{ current.height }} · seed
              <span class="font-mono">{{ current.seed }}</span> · {{ formatRelative(current.createdAt) }}
            </template>
          </p>
        </div>

        <!-- 运行中 -->
        <div v-if="running" class="mt-3 rounded-xl border border-line bg-canvas/60 px-4 py-10 text-center">
          <p class="text-[12.5px] text-fg-body">
            {{ job.state === 'queued' ? `排队中，前面还有 ${job.position} 个任务` : '正在生成…' }}
          </p>
          <p class="mt-1 font-mono text-[11px] text-fg-subtle">{{ elapsedText(job.elapsedMs) }}</p>
          <p class="mt-2 text-[10.5px] text-fg-faint">8 步 Turbo，单张通常 30–60 秒，首次加载模型更久</p>
        </div>

        <div
          v-else-if="job.state === 'failed'"
          class="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.07] px-3 py-2.5 text-[11.5px] leading-relaxed text-danger"
        >
          {{ job.error || '生成失败' }}
        </div>

        <div v-else-if="loading && !current" class="mt-3 h-64 animate-pulse rounded-xl border border-line bg-canvas/50" />

        <template v-else-if="current">
          <a
            :href="`/api/comfy/images/${current.id}/file`"
            target="_blank"
            rel="noreferrer"
            class="mt-3 block overflow-hidden rounded-xl border border-line bg-canvas/60"
          >
            <img
              :key="current.id"
              :src="`/api/comfy/images/${current.id}/file`"
              :alt="current.prompt"
              class="mx-auto max-h-[62vh] w-auto max-w-full object-contain"
            />
          </a>
          <div class="mt-2.5 flex flex-wrap items-start gap-x-3 gap-y-1.5">
            <p class="min-w-0 flex-1 text-[11.5px] leading-relaxed text-fg-subtle">{{ current.prompt }}</p>
            <div class="flex shrink-0 items-center gap-1.5">
              <span
                class="rounded bg-raised px-1.5 py-px text-[10px] text-fg-subtle"
                :title="current.aspectRatio"
              >
                {{ aspectLabel(current.aspectRatio) }}
              </span>
              <span v-if="current.enhancePrompt" class="rounded bg-violet-500/12 px-1.5 py-px text-[10px] text-brand">
                优化过
              </span>
              <button
                type="button"
                class="h-[26px] rounded-md border border-line bg-canvas px-2 text-[11px] text-fg-body transition hover:border-line-strong hover:text-fg"
                @click="reuse(current)"
              >
                用这组参数
              </button>
            </div>
          </div>
          <p v-if="current.enhancePrompt" class="mt-1 text-[10.5px] text-fg-faint">
            开了提示词优化，模型实际用的是改写后的英文段落，这里显示的是你输入的原话。
          </p>
        </template>

        <div v-else class="mt-3 rounded-xl border border-dashed border-line bg-canvas/30 px-5 py-14 text-center">
          <p class="text-[13px] text-fg-body">还没有出图</p>
          <p class="mt-1 text-[11.5px] text-fg-subtle">左边写好描述，点「生成」。</p>
        </div>

        <!-- 历史 -->
        <div v-if="history.length" class="mt-4 border-t border-line pt-3">
          <div class="flex items-baseline justify-between">
            <p class="text-[11.5px] text-fg-body">历史出图</p>
            <p class="text-[10.5px] text-fg-faint">存在 data/comfy/，删库前一直都在</p>
          </div>
          <div class="mt-2 grid grid-cols-3 gap-2 sm:grid-cols-4 lg:grid-cols-5">
            <button
              v-for="img in history"
              :key="img.id"
              type="button"
              class="group relative aspect-square overflow-hidden rounded-lg border transition"
              :class="img.id === current?.id ? 'border-violet-500/60' : 'border-line hover:border-line-strong'"
              :title="img.prompt"
              @click="pick(img)"
            >
              <img
                :src="`/api/comfy/images/${img.id}/file`"
                :alt="img.prompt"
                loading="lazy"
                class="size-full object-cover transition group-hover:scale-[1.03]"
              />
            </button>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>
