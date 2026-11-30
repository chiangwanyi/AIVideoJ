<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import AssetCard from '../components/AssetCard.vue'
import AssetPreview from '../components/AssetPreview.vue'
import AssetTextDialog from '../components/AssetTextDialog.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import WorkbenchNav from '../components/WorkbenchNav.vue'
import { api, uploadAssets } from '../lib/api'
import { formatBytes } from '../lib/format'
import { ACCEPT_ATTR, ASSET_EXT, ASSET_KINDS, kindLabel } from '../lib/resource'
import { toast } from '../lib/toast'
import type { Asset, AssetKind } from '../lib/types'

/**
 * 素材库：全局的，不属于任何项目。
 *
 * 这里有两条进料口：本地上传，以及 ComfyUI 产物「保存到素材」（带提示词 / 种子 / 参数）。
 * 项目那边只做引用 —— 所以在项目里删资源不会动这里的文件。
 */

const items = ref<Asset[]>([])
const loading = ref(true)
const filter = ref<'all' | AssetKind>('all')
const keyword = ref('')
const dragging = ref(false)
const input = ref<HTMLInputElement | null>(null)

const uploading = reactive({ active: false, percent: 0, total: 0 })

const tabs = computed(() => [
  { key: 'all' as const, label: '全部', count: items.value.length },
  ...ASSET_KINDS.map((k) => ({
    key: k.key,
    label: k.label,
    count: items.value.filter((a) => a.kind === k.key).length,
  })),
])

const totalSize = computed(() => items.value.reduce((sum, a) => sum + a.size, 0))
const refTotal = computed(() => items.value.reduce((sum, a) => sum + a.refCount, 0))

const extHint = computed(() =>
  ASSET_KINDS.map((k) => `${k.label} ${ASSET_EXT[k.key].join(' / ')}`).join(' · '),
)

async function load() {
  loading.value = true
  try {
    items.value = await api.listAssets({ kind: filter.value, q: keyword.value })
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: load })
  } finally {
    loading.value = false
  }
}

onMounted(load)

// 搜索防抖：一边打字一边请求，几百条素材也扛不住这么打
let timer: ReturnType<typeof setTimeout> | undefined
watch([filter, keyword], () => {
  clearTimeout(timer)
  timer = setTimeout(() => void load(), 220)
})

/* ---------- 上传 ---------- */

function pick() {
  input.value?.click()
}

async function addFiles(files: File[]) {
  if (!files.length) return
  uploading.active = true
  uploading.percent = 0
  uploading.total = files.length
  try {
    const res = await uploadAssets(files, (p) => (uploading.percent = p))
    const saved = res.items ?? []
    const problems = res.errors ?? []
    // 受当前筛选影响：上传的东西如果不在筛选里，拉一次全量更省心
    if (filter.value !== 'all' || keyword.value) await load()
    else items.value = [...saved, ...items.value]
    if (saved.length) toast(`已存入 ${saved.length} 个素材`, 'success')
    if (problems.length) toast(problems.join('；'), 'error')
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    uploading.active = false
  }
}

function onPick(e: Event) {
  const el = e.target as HTMLInputElement
  if (el.files?.length) void addFiles(Array.from(el.files))
  el.value = ''
}

function onDragOver(e: DragEvent) {
  e.preventDefault()
  dragging.value = true
}

function onDragLeave(e: DragEvent) {
  const el = e.currentTarget as HTMLElement
  if (!el.contains(e.relatedTarget as Node)) dragging.value = false
}

function onDrop(e: DragEvent) {
  dragging.value = false
  const files = e.dataTransfer?.files
  if (files?.length) void addFiles(Array.from(files))
}

/* ---------- 新建文本 ---------- */

const composer = reactive({ open: false, busy: false, error: '' })

async function submitText(payload: { name: string; content: string }) {
  composer.busy = true
  composer.error = ''
  try {
    const created = await api.createTextAsset(payload.name, payload.content)
    if (filter.value !== 'all' && filter.value !== 'text') filter.value = 'all'
    else items.value = [created, ...items.value]
    composer.open = false
    toast('已存进素材库', 'success')
  } catch (e) {
    composer.error = e instanceof Error ? e.message : String(e)
  } finally {
    composer.busy = false
  }
}

/* ---------- 预览 ---------- */

const preview = reactive({ open: false, asset: null as Asset | null })

function openPreview(a: Asset) {
  preview.asset = a
  preview.open = true
}

/* ---------- 删除 ---------- */

const removing = reactive({
  open: false,
  asset: null as Asset | null,
  busy: false,
  error: '',
})

function askRemove(a: Asset) {
  Object.assign(removing, { open: true, asset: a, busy: false, error: '' })
}

const removeMessage = computed(() => {
  const a = removing.asset
  if (!a) return ''
  const refs = a.refCount > 0 ? `它正被 ${a.refCount} 个项目引用，引用会一起消失。` : ''
  return `「${a.name}」会从磁盘删除，不可恢复。${refs}`
})

async function confirmRemove() {
  if (!removing.asset) return
  removing.busy = true
  removing.error = ''
  try {
    await api.deleteAsset(removing.asset.id)
    items.value = items.value.filter((a) => a.id !== removing.asset!.id)
    if (preview.asset?.id === removing.asset.id) preview.open = false
    removing.open = false
    toast('已从素材库删除', 'success')
  } catch (e) {
    removing.error = e instanceof Error ? e.message : String(e)
  } finally {
    removing.busy = false
  }
}
</script>

<template>
  <div class="flex min-h-screen flex-col md:flex-row">
    <WorkbenchNav active="assets" />

    <div class="flex min-w-0 flex-1 flex-col">
      <header class="border-b border-line bg-canvas/85 backdrop-blur-md md:sticky md:top-0 md:z-20">
        <div class="flex min-h-[52px] flex-wrap items-center gap-x-3 gap-y-2 px-5 py-2.5">
          <div class="flex items-baseline gap-2">
            <h1 class="text-[13px] font-semibold tracking-tight text-fg">素材</h1>
            <p class="hidden text-[11.5px] text-fg-subtle lg:block">
              全局媒体库：上传的文件和 ComfyUI 产物都在这儿，项目按需引用
            </p>
          </div>

          <div class="ml-auto flex flex-wrap items-center gap-2">
            <span
              v-if="items.length"
              class="hidden h-[26px] items-center gap-1.5 rounded-md border border-line bg-panel px-2.5 text-[11.5px] text-fg-muted sm:inline-flex"
            >
              <span class="font-mono">{{ items.length }}</span> 个
              <i class="h-2.5 w-px bg-soft-strong" />
              <span class="font-mono">{{ formatBytes(totalSize) }}</span>
              <template v-if="refTotal">
                <i class="h-2.5 w-px bg-soft-strong" />
                <span class="font-mono">{{ refTotal }}</span> 处引用
              </template>
            </span>

            <button
              type="button"
              class="inline-flex h-[30px] items-center gap-1.5 rounded-lg border border-line bg-raised/60 px-3 text-[12.5px] text-fg transition hover:bg-raised"
              @click="composer.open = true"
            >
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round">
                <path d="M5 4h9l5 5v11H5zM14 4v5h5M8 13h8M8 16.5h5" />
              </svg>
              新建文本
            </button>
            <button
              type="button"
              class="inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
              @click="pick"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 16V4m0 0L8 8m4-4l4 4M5 17v2h14v-2" />
              </svg>
              上传文件
            </button>
          </div>
        </div>
      </header>

      <main class="px-5 pb-20 pt-4 lg:px-8">
        <input ref="input" type="file" multiple :accept="ACCEPT_ATTR" class="hidden" @change="onPick" />

        <!-- 拖拽区 -->
        <div
          class="rounded-xl border border-dashed px-4 py-5 transition"
          :class="
            dragging
              ? 'border-violet-500/60 bg-violet-500/[0.06]'
              : 'border-line bg-soft hover:border-line-strong'
          "
          @dragover="onDragOver"
          @dragleave="onDragLeave"
          @drop="onDrop"
          @click="pick"
        >
          <div class="flex items-center gap-3">
            <span class="grid size-9 shrink-0 place-items-center rounded-lg border border-line text-fg-subtle">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 16V4m0 0L8 8m4-4l4 4M5 17v2h14v-2" />
              </svg>
            </span>
            <div class="min-w-0">
              <p class="text-[12.5px] text-fg-body">拖文件到这里，或点击选择</p>
              <p class="mt-0.5 text-[11px] text-fg-subtle">{{ extHint }}</p>
            </div>
          </div>
        </div>

        <!-- 上传进度 -->
        <div v-if="uploading.active" class="mt-3 rounded-lg border border-line bg-panel/70 px-3 py-2">
          <div class="flex items-center justify-between text-[11.5px] text-fg-muted">
            <span>正在上传 {{ uploading.total }} 个文件…</span>
            <span class="font-mono">{{ uploading.percent }}%</span>
          </div>
          <div class="mt-1.5 h-1 overflow-hidden rounded-full bg-soft-strong">
            <div
              class="h-full rounded-full bg-gradient-to-r from-violet-500 to-cyan-400 transition-[width] duration-150"
              :style="{ width: `${uploading.percent}%` }"
            />
          </div>
        </div>

        <!-- 筛选 + 搜索 -->
        <div class="mt-5 flex flex-wrap items-center gap-2">
          <div class="flex w-fit gap-0.5 rounded-lg border border-line bg-panel p-0.5">
            <button
              v-for="t in tabs"
              :key="t.key"
              type="button"
              class="flex h-6 items-center gap-1.5 rounded-md px-2.5 text-[11.5px] transition"
              :class="filter === t.key ? 'bg-raised text-fg shadow-sm' : 'text-fg-subtle hover:text-fg-body'"
              @click="filter = t.key"
            >
              {{ t.label }}
              <span
                v-if="t.count"
                class="font-mono text-[10px]"
                :class="filter === t.key ? 'text-fg-muted' : 'text-fg-subtle'"
              >
                {{ t.count }}
              </span>
            </button>
          </div>

          <label class="relative ml-auto max-sm:w-full">
            <svg
              class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-fg-subtle"
              width="13"
              height="13"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
            >
              <circle cx="11" cy="11" r="6.5" />
              <path d="M16 16l4 4" />
            </svg>
            <input
              v-model="keyword"
              type="search"
              placeholder="搜名称或提示词"
              class="h-[28px] w-[190px] rounded-lg border border-line bg-panel pl-7 pr-2.5 text-[11.5px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/50 max-sm:w-full"
            />
          </label>
        </div>

        <!-- 列表 -->
        <div v-if="loading" class="mt-3 grid grid-cols-[repeat(auto-fill,minmax(216px,1fr))] gap-3">
          <div
            v-for="i in 6"
            :key="i"
            class="aspect-[16/12] animate-pulse rounded-xl border border-line bg-panel/50"
          />
        </div>

        <div
          v-else-if="items.length"
          class="mt-3 grid grid-cols-[repeat(auto-fill,minmax(216px,1fr))] gap-3"
        >
          <AssetCard
            v-for="a in items"
            :key="a.id"
            :asset="a"
            action-label="从素材库删除"
            @open="openPreview(a)"
            @remove="askRemove(a)"
          />
        </div>

        <div
          v-else
          class="mt-3 grid place-items-center gap-2 rounded-xl border border-dashed border-line px-6 py-16 text-center"
        >
          <div class="grid size-10 place-items-center rounded-xl border border-line text-fg-subtle">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
              <path d="M4 5h7l2 2h7v12H4zM4 12l4-2 3 2 3-3 4 4" />
            </svg>
          </div>
          <p class="text-[12.5px] text-fg-body">
            {{ keyword.trim() ? '没搜到匹配的素材' : filter === 'all' ? '素材库还是空的' : `还没有${kindLabel(filter)}素材` }}
          </p>
          <p class="text-[11.5px] text-fg-subtle">
            {{ keyword.trim() ? '换个关键词，或清空搜索' : '拖文件进来，或去 ComfyUI 出图后「保存到素材」' }}
          </p>
        </div>

        <AssetPreview :open="preview.open" :asset="preview.asset" @close="preview.open = false" />

        <AssetTextDialog
          :open="composer.open"
          :busy="composer.busy"
          :error="composer.error"
          @close="composer.open = false"
          @submit="submitText"
        />

        <ConfirmDialog
          :open="removing.open"
          title="删除素材"
          :message="`${removeMessage}${removing.error ? `（${removing.error}）` : ''}`"
          confirm-text="删除"
          danger
          :busy="removing.busy"
          @close="removing.open = false"
          @confirm="confirmRemove"
        />
      </main>
    </div>
  </div>
</template>
