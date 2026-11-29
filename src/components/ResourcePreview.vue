<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { formatBytes } from '../lib/format'
import { kindLabel } from '../lib/resource'
import type { Resource } from '../lib/types'

const props = defineProps<{
  open: boolean
  resource: Resource | null
}>()

const emit = defineEmits<{ close: [] }>()

const text = ref('')
const textLoading = ref(false)
const textError = ref('')

const panelWidth = computed(() => {
  if (props.resource?.kind === 'video') return 'w-[min(920px,94vw)]'
  if (props.resource?.kind === 'image') return 'w-[min(1000px,94vw)]'
  if (props.resource?.kind === 'audio') return 'w-[min(480px,92vw)]'
  return 'w-[min(720px,92vw)]'
})

watch(
  () => [props.open, props.resource?.id] as const,
  async ([open, id]) => {
    text.value = ''
    textError.value = ''
    if (!open || !id || props.resource?.kind !== 'text') return

    textLoading.value = true
    try {
      const res = await fetch(props.resource.url)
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
        v-if="open && resource"
        class="fixed inset-0 z-40 bg-canvas/80 backdrop-blur-[2px]"
        @click="emit('close')"
      />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open && resource"
        class="fixed left-1/2 top-1/2 z-50 -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-xl border border-line bg-panel shadow-[0_30px_90px_-20px_rgba(0,0,0,.95)]"
        :class="panelWidth"
        role="dialog"
        aria-modal="true"
      >
        <div class="flex items-center gap-2 border-b border-line px-4 py-2.5">
          <span class="rounded border border-line bg-soft px-1.5 py-px text-[10px] text-fg-muted">
            {{ kindLabel(resource.kind) }}
          </span>
          <p :title="resource.name" class="min-w-0 truncate text-[12.5px] text-fg">
            {{ resource.name }}
          </p>
          <span class="shrink-0 font-mono text-[10.5px] text-fg-subtle">{{ formatBytes(resource.size) }}</span>

          <div class="ml-auto flex items-center gap-1">
            <a
              :href="`${resource.url}?download=1`"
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
            v-if="resource.kind === 'video'"
            :key="resource.url"
            :src="resource.url"
            controls
            autoplay
            playsinline
            class="max-h-[72vh] w-full bg-black"
          />

          <!-- 图片：contain 保留原比例，别把 9:16 的图裁成 16:9 -->
          <img
            v-else-if="resource.kind === 'image'"
            :key="resource.url"
            :src="resource.url"
            :alt="resource.name"
            class="max-h-[74vh] w-full bg-black object-contain"
          />

          <div v-else-if="resource.kind === 'audio'" class="px-5 py-6">
            <div class="mb-4 flex items-end justify-center gap-[3px]">
              <i
                v-for="i in 40"
                :key="i"
                class="w-[3px] rounded-full bg-gradient-to-t from-violet-500/70 to-cyan-400/60"
                :style="{ height: `${16 + ((resource.id * 131 + i * 37) % 46)}px` }"
              />
            </div>
            <audio :key="resource.url" :src="resource.url" controls autoplay class="w-full" />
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
              class="max-h-[62vh] overflow-auto whitespace-pre-wrap break-words rounded-lg border border-line bg-canvas/70 p-3 font-mono text-[11.5px] leading-relaxed text-fg-body"
            >{{ text }}</pre>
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
