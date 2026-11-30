<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../lib/api'
import { formatBytes } from '../lib/format'
import { kindLabel } from '../lib/resource'
import { toast } from '../lib/toast'
import type { Asset, AssetKind } from '../lib/types'

/**
 * 从素材库挑素材加进项目。
 *
 * 项目资源只有「引用」这一种来源，所以这里只做选择，不提供上传入口 ——
 * 要传文件去素材页。已经在本项目里的素材显示为不可选，避免加两次没反馈。
 */
const props = defineProps<{
  open: boolean
  /** 项目里已有的素材 ID，用来置灰 */
  linkedIds: number[]
  busy?: boolean
  error?: string
}>()

const emit = defineEmits<{
  close: []
  submit: [ids: number[]]
}>()

const items = ref<Asset[]>([])
const loading = ref(false)
const filter = ref<'all' | AssetKind>('all')
const keyword = ref('')
const selected = ref<number[]>([])

const linked = computed(() => new Set(props.linkedIds))

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return items.value.filter((a) => {
    if (filter.value !== 'all' && a.kind !== filter.value) return false
    if (!kw) return true
    const hay = `${a.name} ${typeof a.meta?.prompt === 'string' ? a.meta.prompt : ''}`.toLowerCase()
    return hay.includes(kw)
  })
})

const kinds = computed(() => {
  const seen = new Set(items.value.map((a) => a.kind))
  return (['video', 'image', 'audio', 'text'] as AssetKind[]).filter((k) => seen.has(k))
})

async function load() {
  loading.value = true
  try {
    items.value = await api.listAssets({ limit: 500 })
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    loading.value = false
  }
}

watch(
  () => props.open,
  (open) => {
    if (!open) return
    selected.value = []
    keyword.value = ''
    filter.value = 'all'
    void load()
  },
)

function toggle(a: Asset) {
  if (linked.value.has(a.id)) return
  const i = selected.value.indexOf(a.id)
  if (i >= 0) selected.value.splice(i, 1)
  else selected.value.push(a.id)
}

function submit() {
  if (!selected.value.length) return
  emit('submit', [...selected.value])
}
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="open" class="fixed inset-0 z-40 bg-canvas/75 backdrop-blur-[2px]" @click="emit('close')" />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open"
        class="fixed left-1/2 top-1/2 z-50 flex max-h-[86vh] w-[min(920px,95vw)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-line bg-panel shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)] max-sm:top-[5vh] max-sm:max-h-[90dvh] max-sm:translate-y-0"
        role="dialog"
        aria-modal="true"
        @keydown.esc="emit('close')"
      >
        <div class="flex items-center gap-2 border-b border-line px-4 py-3">
          <h2 class="text-[13px] font-medium text-fg">从素材库添加</h2>
          <p class="hidden text-[11px] text-fg-subtle sm:block">只建引用，文件还在素材库</p>
          <button
            type="button"
            class="ml-auto grid size-6 place-items-center rounded-md text-fg-subtle transition hover:bg-soft hover:text-fg"
            aria-label="关闭"
            @click="emit('close')"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2">
          <button
            type="button"
            class="h-[26px] rounded-md px-2.5 text-[11.5px] transition"
            :class="filter === 'all' ? 'bg-raised text-fg shadow-sm' : 'text-fg-subtle hover:text-fg-body'"
            @click="filter = 'all'"
          >
            全部
          </button>
          <button
            v-for="k in kinds"
            :key="k"
            type="button"
            class="h-[26px] rounded-md px-2.5 text-[11.5px] transition"
            :class="filter === k ? 'bg-raised text-fg shadow-sm' : 'text-fg-subtle hover:text-fg-body'"
            @click="filter = k"
          >
            {{ kindLabel(k) }}
          </button>

          <input
            v-model="keyword"
            type="search"
            placeholder="搜名称或提示词"
            class="ml-auto h-[26px] w-[180px] rounded-md border border-line bg-canvas px-2 text-[11.5px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/50 max-sm:w-full"
          />
        </div>

        <div class="min-h-[200px] flex-1 overflow-y-auto px-4 py-3">
          <div v-if="loading" class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-2.5">
            <div v-for="i in 8" :key="i" class="aspect-square animate-pulse rounded-lg border border-line bg-canvas/50" />
          </div>

          <div
            v-else-if="filtered.length"
            class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-2.5"
          >
            <button
              v-for="a in filtered"
              :key="a.id"
              type="button"
              class="group relative overflow-hidden rounded-lg border text-left transition"
              :class="[
                linked.has(a.id)
                  ? 'cursor-not-allowed border-line opacity-45'
                  : selected.includes(a.id)
                    ? 'border-violet-500 ring-2 ring-violet-500/25'
                    : 'border-line hover:border-line-strong',
              ]"
              :disabled="linked.has(a.id) || busy"
              :title="linked.has(a.id) ? '已经在项目里了' : a.name"
              @click="toggle(a)"
            >
              <div class="relative aspect-video bg-canvas/60">
                <video
                  v-if="a.kind === 'video'"
                  :src="`${a.url}#t=0.1`"
                  preload="metadata"
                  muted
                  playsinline
                  class="size-full object-cover"
                />
                <img
                  v-else-if="a.kind === 'image'"
                  :src="a.url"
                  :alt="a.name"
                  loading="lazy"
                  class="size-full object-cover"
                />
                <div v-else-if="a.kind === 'audio'" class="grid size-full place-items-center text-fg-subtle">
                  <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round">
                    <path d="M4 12v3M8 8v9M12 5v14M16 9v7M20 11v3" />
                  </svg>
                </div>
                <div v-else class="grid size-full place-items-center">
                  <span class="font-mono text-[16px] text-fg-subtle">
                    {{ a.ext.replace('.', '').toUpperCase() }}
                  </span>
                </div>

                <span class="absolute left-1.5 top-1.5 rounded bg-black/55 px-1 py-px text-[9.5px] text-white/85">
                  {{ kindLabel(a.kind) }}
                </span>

                <span
                  v-if="linked.has(a.id)"
                  class="absolute right-1.5 top-1.5 rounded bg-black/60 px-1 py-px text-[9.5px] text-white/80"
                >
                  已加入
                </span>
                <span
                  v-else-if="selected.includes(a.id)"
                  class="absolute right-1.5 top-1.5 grid size-4 place-items-center rounded bg-violet-600 text-white"
                >
                  <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M5 13l4 4L19 7" />
                  </svg>
                </span>
              </div>
              <div class="px-2 py-1.5">
                <p class="truncate text-[11.5px] text-fg-body">{{ a.name }}</p>
                <p class="mt-0.5 font-mono text-[10px] text-fg-subtle">{{ formatBytes(a.size) }}</p>
              </div>
            </button>
          </div>

          <div v-else class="grid place-items-center gap-1.5 py-14 text-center">
            <p class="text-[12.5px] text-fg-body">素材库里没有可用的素材</p>
            <p class="text-[11.5px] text-fg-subtle">先去左侧「素材」上传文件，或把 ComfyUI 出图存进素材</p>
          </div>
        </div>

        <div class="flex items-center gap-2 border-t border-line px-4 py-3">
          <p v-if="error" class="min-w-0 flex-1 truncate text-[11.5px] text-danger">{{ error }}</p>
          <p v-else class="flex-1 text-[11.5px] text-fg-subtle">
            已选 <span class="font-mono text-fg-body">{{ selected.length }}</span> 个
          </p>
          <button
            type="button"
            class="h-[30px] rounded-lg border border-line bg-raised/60 px-3 text-[12.5px] text-fg transition hover:bg-raised"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            type="button"
            :disabled="busy || !selected.length"
            class="h-[30px] rounded-lg bg-violet-600 px-3.5 text-[12.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
            @click="submit"
          >
            {{ busy ? '加入中…' : '加入项目' }}
          </button>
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
