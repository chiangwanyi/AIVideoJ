<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { formatBytes, formatRelative } from '../lib/format'
import { kindLabel } from '../lib/resource'
import { toast } from '../lib/toast'
import type { Asset } from '../lib/types'

const props = defineProps<{
  open: boolean
  asset: Asset | null
}>()

const emit = defineEmits<{ close: [] }>()

const text = ref('')
const textLoading = ref(false)
const textError = ref('')

const panelWidth = computed(() => {
  if (props.asset?.kind === 'video') return 'w-[min(920px,94vw)]'
  if (props.asset?.kind === 'image') return 'w-[min(1000px,94vw)]'
  if (props.asset?.kind === 'audio') return 'w-[min(480px,92vw)]'
  return 'w-[min(760px,92vw)]'
})

/** 元信息：ComfyUI 的生成参数 / 剪辑的入出点。空对象当作没有，不显示空块。 */
const metaRows = computed(() => {
  const m = props.asset?.meta ?? {}
  const rows: { key: string; label: string; value: string }[] = []
  const push = (key: string, label: string, value: unknown) => {
    if (value === undefined || value === null || value === '') return
    if (typeof value === 'boolean') {
      rows.push({ key, label, value: value ? '是' : '否' })
      return
    }
    rows.push({ key, label, value: String(value) })
  }

  push('workflow', '工作流', m.workflow)
  push('seed', '种子', m.seed)
  if (m.width && m.height) push('size', '尺寸', `${m.width}×${m.height}`)
  push('aspectRatio', '画幅', m.aspectRatio)
  push('megapixels', '像素总量', m.megapixels ? `${m.megapixels} MP` : '')
  push('enhancePrompt', '提示词优化', m.enhancePrompt)
  push('elapsedMs', '耗时', m.elapsedMs ? `${(Number(m.elapsedMs) / 1000).toFixed(1)}s` : '')
  push('operation', '操作', m.operation)
  if (m.start !== undefined || m.end !== undefined) {
    push('range', '入出点', `${fmtSec(Number(m.start ?? 0))} → ${fmtSec(Number(m.end ?? 0))}`)
  }
  if (m.time !== undefined) push('time', '取帧时间', fmtSec(Number(m.time)))
  push('fromName', '源素材', m.fromName)
  push('promptId', 'promptId', m.promptId)
  return rows
})

const prompt = computed(() => (typeof props.asset?.meta?.prompt === 'string' ? props.asset.meta.prompt : ''))
const negativePrompt = computed(() =>
  typeof props.asset?.meta?.negativePrompt === 'string' ? props.asset.meta.negativePrompt : '',
)
const hasMeta = computed(() => metaRows.value.length > 0 || !!prompt.value || !!negativePrompt.value)

function fmtSec(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '00:00.000'
  const total = Math.round(sec * 1000)
  const m = Math.floor(total / 60000)
  const s = Math.floor((total % 60000) / 1000)
  const ms = total % 1000
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}.${String(ms).padStart(3, '0')}`
}

async function copy(text: string, label: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast(`已复制${label}`, 'success')
  } catch {
    toast('复制失败，浏览器不给剪贴板权限', 'error')
  }
}

watch(
  () => [props.open, props.asset?.id] as const,
  async ([open, id]) => {
    text.value = ''
    textError.value = ''
    if (!open || !id || props.asset?.kind !== 'text') return

    textLoading.value = true
    try {
      const res = await fetch(props.asset.url)
      if (!res.ok) throw new Error(`读取失败 ${res.status}`)
      text.value = await res.text()
    } catch (e) {
      textError.value = e instanceof Error ? e.message : String(e)
    } finally {
      textLoading.value = false
    }
  },
)

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.open) emit('close')
}

onMounted(() => document.addEventListener('keydown', onKey))
onUnmounted(() => document.removeEventListener('keydown', onKey))
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div
        v-if="open && asset"
        class="fixed inset-0 z-40 bg-canvas/80 backdrop-blur-[2px]"
        @click="emit('close')"
      />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open && asset"
        class="fixed left-1/2 top-1/2 z-50 max-h-[92vh] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-xl border border-line bg-panel shadow-[0_30px_90px_-20px_rgba(0,0,0,.95)]"
        :class="panelWidth"
        role="dialog"
        aria-modal="true"
      >
        <div class="flex items-center gap-2 border-b border-line px-4 py-2.5">
          <span class="rounded border border-line bg-soft px-1.5 py-px text-[10px] text-fg-muted">
            {{ kindLabel(asset.kind) }}
          </span>
          <p :title="asset.name" class="min-w-0 truncate text-[12.5px] text-fg">
            {{ asset.name }}
          </p>
          <span class="shrink-0 font-mono text-[10.5px] text-fg-subtle">{{ formatBytes(asset.size) }}</span>

          <div class="ml-auto flex items-center gap-1">
            <a
              :href="`${asset.url}?download=1`"
              class="grid size-6 place-items-center rounded-md text-fg-subtle transition hover:bg-soft hover:text-fg"
              title="下载到本地"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 4v10m0 0l3.5-3.5M12 14l-3.5-3.5M5 18h14" />
              </svg>
            </a>
            <button
              type="button"
              class="grid size-6 place-items-center rounded-md text-fg-subtle transition hover:bg-soft hover:text-fg"
              aria-label="关闭"
              @click="emit('close')"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
                <path d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
          </div>
        </div>

        <div class="bg-black/40">
          <video
            v-if="asset.kind === 'video'"
            :key="asset.url"
            :src="asset.url"
            controls
            autoplay
            playsinline
            class="max-h-[68vh] w-full bg-black"
          />

          <!-- 图片：contain 保留原比例，别把 9:16 的图裁成 16:9 -->
          <img
            v-else-if="asset.kind === 'image'"
            :key="asset.url"
            :src="asset.url"
            :alt="asset.name"
            class="max-h-[68vh] w-full bg-black object-contain"
          />

          <div v-else-if="asset.kind === 'audio'" class="px-5 py-6">
            <div class="mb-4 flex items-end justify-center gap-[3px]">
              <i
                v-for="i in 40"
                :key="i"
                class="w-[3px] rounded-full bg-gradient-to-t from-violet-500/70 to-cyan-400/60"
                :style="{ height: `${16 + ((asset.id * 131 + i * 37) % 46)}px` }"
              />
            </div>
            <audio :key="asset.url" :src="asset.url" controls autoplay class="w-full" />
          </div>

          <div v-else class="px-4 py-3">
            <p v-if="textLoading" class="py-6 text-center text-[12px] text-fg-subtle">读取中…</p>
            <p
              v-else-if="textError"
              class="rounded-md border border-rose-500/30 bg-rose-500/10 px-2.5 py-1.5 text-[11.5px] text-danger"
            >
              {{ textError }}
            </p>
            <pre
              v-else
              class="max-h-[58vh] overflow-auto whitespace-pre-wrap break-words rounded-lg border border-line bg-canvas/70 p-3 font-mono text-[11.5px] leading-relaxed text-fg-body"
            >{{ text }}</pre>
          </div>
        </div>

        <!-- 元信息：生成参数、剪辑来源都在这里，一眼能看出这张图怎么来的 -->
        <div v-if="hasMeta" class="border-t border-line px-4 py-3">
          <div class="flex items-center justify-between">
            <p class="text-[11.5px] font-medium text-fg-body">元信息</p>
            <p class="text-[10.5px] text-fg-faint">
              创建于 {{ formatRelative(asset.createdAt) }}
            </p>
          </div>

          <div v-if="metaRows.length" class="mt-2 flex flex-wrap gap-x-4 gap-y-1.5">
            <span v-for="row in metaRows" :key="row.key" class="text-[11px] text-fg-subtle">
              {{ row.label }}
              <span class="ml-1 font-mono text-fg-body">{{ row.value }}</span>
            </span>
          </div>

          <div v-if="prompt" class="mt-2.5">
            <div class="flex items-baseline justify-between">
              <p class="text-[11px] text-fg-subtle">提示词</p>
              <button
                type="button"
                class="text-[10.5px] text-fg-faint transition hover:text-fg-body"
                @click="copy(prompt, '提示词')"
              >
                复制
              </button>
            </div>
            <p class="mt-1 whitespace-pre-wrap break-words rounded-lg border border-line bg-canvas/60 px-2.5 py-2 text-[11.5px] leading-relaxed text-fg-body">
              {{ prompt }}
            </p>
          </div>

          <div v-if="negativePrompt" class="mt-2">
            <div class="flex items-baseline justify-between">
              <p class="text-[11px] text-fg-subtle">负向提示词</p>
              <button
                type="button"
                class="text-[10.5px] text-fg-faint transition hover:text-fg-body"
                @click="copy(negativePrompt, '负向提示词')"
              >
                复制
              </button>
            </div>
            <p class="mt-1 whitespace-pre-wrap break-words rounded-lg border border-line bg-canvas/60 px-2.5 py-2 text-[11.5px] leading-relaxed text-fg-body">
              {{ negativePrompt }}
            </p>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.12s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
