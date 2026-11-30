<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../lib/api'
import { comfyTasks, refreshComfyTasks } from '../lib/comfyTasks'
import { formatRelative } from '../lib/format'
import { toast } from '../lib/toast'
import type { ComfyJob, ComfyT2IMeta } from '../lib/types'

/**
 * ComfyUI → 文生图（Qwen-Image 2.1 Turbo 8 步）。
 *
 * 任务不是这个组件的私有状态：提交后由后端 watcher 推进，前端只读全局任务列表。
 * 所以切走页面、刷新浏览器再回来，正在跑的任务和刚出的图都还在。
 * 图最终落在后端的 data/comfy/，不依赖 ComfyUI 的 /history 还活着。
 */

const meta = ref<ComfyT2IMeta | null>(null)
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

const selectedId = ref('')

const aspects = computed(() => meta.value?.aspects ?? [])
const jobs = computed(() => comfyTasks.jobs)
const runningJob = computed(() => jobs.value.find((j) => j.status === 'queued' || j.status === 'running'))
const current = computed<ComfyJob | null>(
  () => jobs.value.find((j) => j.promptId === selectedId.value) ?? runningJob.value ?? jobs.value[0] ?? null,
)
const currentImage = computed(() => current.value?.images[0] ?? null)
const running = computed(() => current.value?.status === 'queued' || current.value?.status === 'running')
const canGenerate = computed(
  () => !!meta.value?.reachable && !submitting.value && form.prompt.trim().length > 0,
)

function randomSeed(): number {
  return Math.floor(Math.random() * 2 ** 31)
}

function aspectLabel(v: string): string {
  const m = v.match(/^(\S+)\s*\((.+)\)$/)
  return m ? m[1] : v
}

function statusText(j: ComfyJob): string {
  if (j.status === 'queued') return j.position ? `排队 ${j.position}` : '排队中'
  if (j.status === 'running') return '生成中'
  if (j.status === 'failed') return '失败'
  return '完成'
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

async function generate() {
  if (!canGenerate.value) return
  submitting.value = true
  try {
    const job = await api.comfyT2IGenerate({
      prompt: form.prompt.trim(),
      negativePrompt: form.negativePrompt.trim(),
      aspectRatio: form.aspectRatio,
      megapixels: Number(form.megapixels) || 1,
      seed: Number(form.seed) || 0,
      enhancePrompt: form.enhancePrompt,
    })
    selectedId.value = job.promptId
    await refreshComfyTasks()
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    submitting.value = false
  }
}

function retry(j: ComfyJob) {
  reuse(j)
  void generate()
}

function pick(j: ComfyJob) {
  selectedId.value = j.promptId
}

function reuse(j: ComfyJob) {
  form.prompt = j.prompt
  form.negativePrompt = j.negativePrompt
  form.aspectRatio = j.aspectRatio
  form.megapixels = j.megapixels
  form.seed = j.seed
  form.enhancePrompt = j.enhancePrompt
}

function reroll() {
  form.seed = randomSeed()
}

/* ---------- 存进素材库 ---------- */

const savingAsset = ref(false)

async function saveToAssets() {
  const img = currentImage.value
  if (!img || savingAsset.value) return
  savingAsset.value = true
  try {
    // 元信息（提示词 / 种子 / 尺寸 / 耗时）由后端从出图记录里整份带过去
    const res = await api.saveComfyToAssets([img.id])
    if (res.items.length) toast(`已存进素材库：${res.items[0].name}`, 'success')
    if (res.errors.length) toast(res.errors.join('；'), 'error')
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    savingAsset.value = false
  }
}

function elapsedText(ms: number): string {
  const s = Math.round(ms / 1000)
  return s < 60 ? `${s}s` : `${Math.floor(s / 60)}m${String(s % 60).padStart(2, '0')}s`
}

onMounted(async () => {
  loading.value = true
  await Promise.all([loadMeta(), refreshComfyTasks()])
  // 回来先看还在跑的任务；没有就看最近一条
  if (runningJob.value) selectedId.value = runningJob.value.promptId
  loading.value = false
})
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
        先去「进程」页启动 ComfyUI；模型和节点都齐了再回来生成。已经在跑的任务不受影响。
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
          {{ submitting ? '提交中…' : '生成' }}
        </button>
        <p class="mt-2 text-[10.5px] leading-relaxed text-fg-faint">
          任务提交后由后端接管，可以放心切走；侧边栏会显示还有几个在跑。
        </p>
      </section>

      <!-- 右：当前任务 + 最近任务 -->
      <section class="min-w-0 rounded-xl border border-line bg-panel/40 p-4">
        <div class="flex items-baseline justify-between gap-3">
          <p class="flex items-center gap-1.5 text-[12.5px] font-medium text-fg">
            输出
            <span
              v-if="current"
              class="rounded px-1.5 py-px text-[10px] font-normal"
              :class="{
                'bg-violet-500/15 text-brand': running,
                'bg-rose-500/15 text-danger': current.status === 'failed',
                'bg-soft text-fg-subtle': current.status === 'done',
              }"
            >
              {{ statusText(current) }}
            </span>
          </p>
          <p class="truncate text-[10.5px] text-fg-faint">
            <template v-if="currentImage">
              {{ currentImage.width }}×{{ currentImage.height }} · seed
              <span class="font-mono">{{ currentImage.seed }}</span> ·
              {{ formatRelative(currentImage.createdAt) }}
            </template>
            <template v-else-if="current">{{ formatRelative(current.createdAt) }}</template>
          </p>
        </div>

        <!-- 排队 / 运行中 -->
        <div v-if="current && running" class="mt-3 rounded-xl border border-line bg-canvas/60 px-4 py-10 text-center">
          <p class="text-[12.5px] text-fg-body">
            {{ current.status === 'queued' ? `排队中，前面还有 ${current.position} 个任务` : '正在生成…' }}
          </p>
          <p class="mt-1 font-mono text-[11px] text-fg-subtle">{{ elapsedText(current.elapsedMs) }}</p>
          <p class="mt-2 text-[10.5px] text-fg-faint">
            可以放心切页，任务在后端继续跑，出图后会提示。
          </p>
          <p class="mx-auto mt-2 max-w-[520px] truncate text-[11px] text-fg-subtle">{{ current.prompt }}</p>
        </div>

        <!-- 失败 -->
        <div
          v-else-if="current && current.status === 'failed'"
          class="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.07] px-3 py-2.5 text-[11.5px] leading-relaxed text-danger"
        >
          {{ current.error || '生成失败' }}
          <button
            type="button"
            class="ml-2 rounded border border-rose-500/40 px-1.5 py-px text-[11px] text-danger transition hover:border-rose-500/70"
            @click="retry(current)"
          >
            用同样参数重试
          </button>
        </div>

        <div v-else-if="loading && !current" class="mt-3 h-64 animate-pulse rounded-xl border border-line bg-canvas/50" />

        <template v-else-if="current && currentImage">
          <a
            :href="`/api/comfy/images/${currentImage.id}/file`"
            target="_blank"
            rel="noreferrer"
            class="mt-3 block overflow-hidden rounded-xl border border-line bg-canvas/60"
          >
            <img
              :key="currentImage.id"
              :src="`/api/comfy/images/${currentImage.id}/file`"
              :alt="currentImage.prompt"
              class="mx-auto max-h-[62vh] w-auto max-w-full object-contain"
            />
          </a>
          <div class="mt-2.5 flex flex-wrap items-start gap-x-3 gap-y-1.5">
            <p class="min-w-0 flex-1 text-[11.5px] leading-relaxed text-fg-subtle">{{ currentImage.prompt }}</p>
            <div class="flex shrink-0 items-center gap-1.5">
              <span class="rounded bg-raised px-1.5 py-px text-[10px] text-fg-subtle" :title="currentImage.aspectRatio">
                {{ aspectLabel(currentImage.aspectRatio) }}
              </span>
              <span v-if="currentImage.enhancePrompt" class="rounded bg-violet-500/12 px-1.5 py-px text-[10px] text-brand">
                优化过
              </span>
              <button
                type="button"
                class="h-[26px] rounded-md border border-line bg-canvas px-2 text-[11px] text-fg-body transition hover:border-line-strong hover:text-fg"
                @click="reuse(current)"
              >
                用这组参数
              </button>
              <button
                type="button"
                :disabled="savingAsset"
                class="h-[26px] rounded-md bg-violet-600 px-2 text-[11px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
                title="连提示词、种子、参数一起存进素材库"
                @click="saveToAssets"
              >
                {{ savingAsset ? '保存中…' : '保存到素材' }}
              </button>
            </div>
          </div>
          <p v-if="currentImage.enhancePrompt" class="mt-1 text-[10.5px] text-fg-faint">
            开了提示词优化，模型实际用的是改写后的英文段落，这里显示的是你输入的原话。
          </p>
        </template>

        <div v-else class="mt-3 rounded-xl border border-dashed border-line bg-canvas/30 px-5 py-14 text-center">
          <p class="text-[13px] text-fg-body">还没有出图</p>
          <p class="mt-1 text-[11.5px] text-fg-subtle">左边写好描述，点「生成」。</p>
        </div>

        <!-- 最近任务：有图的、在跑的、失败的都在这里，切页回来不用重新找 -->
        <div v-if="jobs.length" class="mt-4 border-t border-line pt-3">
          <div class="flex items-baseline justify-between">
            <p class="text-[11.5px] text-fg-body">最近任务</p>
            <p class="text-[10.5px] text-fg-faint">状态存在后端，刷新也不丢</p>
          </div>
          <div class="mt-2 grid grid-cols-3 gap-2 sm:grid-cols-4 lg:grid-cols-5">
            <button
              v-for="j in jobs"
              :key="j.promptId"
              type="button"
              class="group relative aspect-square overflow-hidden rounded-lg border transition"
              :class="j.promptId === current?.promptId ? 'border-violet-500/60' : 'border-line hover:border-line-strong'"
              :title="j.prompt"
              @click="pick(j)"
            >
              <img
                v-if="j.images[0]"
                :src="`/api/comfy/images/${j.images[0].id}/file`"
                :alt="j.prompt"
                loading="lazy"
                class="size-full object-cover transition group-hover:scale-[1.03]"
              />
              <span
                v-else
                class="flex size-full flex-col items-center justify-center gap-1 bg-canvas/60 text-[10.5px] text-fg-subtle"
              >
                <span
                  class="size-1.5 rounded-full"
                  :class="j.status === 'failed' ? 'bg-rose-500' : 'animate-pulse bg-violet-500'"
                />
                {{ statusText(j) }}
              </span>
            </button>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>
