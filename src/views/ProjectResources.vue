<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import AssetCard from '../components/AssetCard.vue'
import AssetPickerDialog from '../components/AssetPickerDialog.vue'
import AssetPreview from '../components/AssetPreview.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ResourceEditor from '../components/ResourceEditor.vue'
import { api } from '../lib/api'
import { loadCapabilities } from '../lib/caps'
import { formatBytes } from '../lib/format'
import { ASSET_EXT, ASSET_KINDS, kindLabel } from '../lib/resource'
import { toast } from '../lib/toast'
import type { Asset, AssetKind } from '../lib/types'

/**
 * 项目 → 资源。
 *
 * 这里不再有上传和新建文本：项目资源只来自素材库的引用。
 * 删除也只是解除引用 —— 素材本体在素材页，删它会连带影响所有引用它的项目，
 * 那条路不在项目里走，免得在一个片子里手滑删掉全局素材。
 */
const props = defineProps<{ projectId: number }>()

const items = ref<Asset[]>([])
const loading = ref(true)
const filter = ref<'all' | AssetKind>('all')

const tabs = computed(() => [
  { key: 'all' as const, label: '全部', count: items.value.length },
  ...ASSET_KINDS.map((k) => ({
    key: k.key,
    label: k.label,
    count: items.value.filter((a) => a.kind === k.key).length,
  })),
])

const filtered = computed(() =>
  filter.value === 'all' ? items.value : items.value.filter((a) => a.kind === filter.value),
)

const totalSize = computed(() => items.value.reduce((sum, a) => sum + a.size, 0))
const kindsText = computed(() => ASSET_KINDS.map((k) => k.label).join(' / '))
const extHint = computed(() =>
  ASSET_KINDS.map((k) => `${k.label} ${ASSET_EXT[k.key].join(' / ')}`).join(' · '),
)

async function load() {
  loading.value = true
  try {
    items.value = await api.listResources(props.projectId)
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: load })
  } finally {
    loading.value = false
  }
}

onMounted(load)

/** 没有 ffmpeg 的部署不显示编辑按钮，别让用户点进去吃 503 */
const editable = ref(false)
onMounted(() => {
  void loadCapabilities().then((c) => {
    editable.value = c.editing
  })
})

/* ---------- 从素材库添加 ---------- */

const picker = reactive({ open: false, busy: false, error: '' })

async function submitPick(ids: number[]) {
  picker.busy = true
  picker.error = ''
  try {
    items.value = await api.linkResources(props.projectId, ids)
    picker.open = false
    toast(`已加入 ${ids.length} 个素材`, 'success')
  } catch (e) {
    picker.error = e instanceof Error ? e.message : String(e)
  } finally {
    picker.busy = false
  }
}

/* ---------- 预览 ---------- */

const preview = reactive({ open: false, asset: null as Asset | null })

function openPreview(a: Asset) {
  preview.asset = a
  preview.open = true
}

/* ---------- 编辑器（视频时间轴） ---------- */

const editor = reactive({ open: false, asset: null as Asset | null })

function openEditor(a: Asset) {
  editor.asset = a
  editor.open = true
}

/** 编辑器产出的新素材已经自动引用进项目，直接插到列表头 */
function onEdited(a: Asset) {
  if (items.value.some((x) => x.id === a.id)) return
  items.value = [a, ...items.value]
  if (filter.value !== 'all' && filter.value !== a.kind) filter.value = 'all'
  toast(`已生成「${a.name}」`, 'success')
}

/** 关掉编辑器补一次全量拉取：任务可能在后台跑完，列表不能停在旧状态 */
function onEditorClose() {
  editor.open = false
  void load()
}

/* ---------- 解除引用 ---------- */

const removing = reactive({
  open: false,
  asset: null as Asset | null,
  busy: false,
  error: '',
})

function askRemove(a: Asset) {
  Object.assign(removing, { open: true, asset: a, busy: false, error: '' })
}

async function confirmRemove() {
  if (!removing.asset) return
  removing.busy = true
  removing.error = ''
  try {
    await api.unlinkResource(props.projectId, removing.asset.id)
    items.value = items.value.filter((a) => a.id !== removing.asset!.id)
    if (preview.asset?.id === removing.asset.id) preview.open = false
    removing.open = false
  } catch (e) {
    removing.error = e instanceof Error ? e.message : String(e)
  } finally {
    removing.busy = false
  }
}
</script>

<template>
  <div>
    <div class="flex flex-wrap items-start gap-x-3 gap-y-2.5">
      <div class="min-w-0 flex-1 max-sm:basis-full">
        <h2 class="text-[15px] font-semibold tracking-tight text-fg">资源</h2>
        <p class="mt-0.5 text-[11.5px] text-fg-subtle">
          从素材库引用，{{ kindsText }}
          <template v-if="items.length">
            · <span class="font-mono">{{ items.length }}</span> 个，
            <span class="font-mono">{{ formatBytes(totalSize) }}</span>
          </template>
        </p>
      </div>
      <div
        class="ml-auto flex shrink-0 gap-2 max-sm:ml-0 max-sm:w-full max-sm:[&>*]:flex-1 max-sm:[&>*]:justify-center"
      >
        <a
          href="#/assets"
          class="inline-flex h-[30px] items-center gap-1.5 rounded-lg border border-line bg-raised/60 px-3 text-[12.5px] text-fg transition hover:bg-raised"
        >
          去素材库
        </a>
        <button
          type="button"
          class="inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
          @click="picker.open = true"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round">
            <path d="M12 5v14M5 12h14" />
          </svg>
          从素材库添加
        </button>
      </div>
    </div>

    <!-- 筛选 -->
    <div v-if="items.length" class="mt-5 flex w-fit gap-0.5 rounded-lg border border-line bg-panel p-0.5">
      <button
        v-for="t in tabs"
        :key="t.key"
        type="button"
        class="flex h-6 items-center gap-1.5 rounded-md px-2.5 text-[11.5px] transition"
        :class="filter === t.key ? 'bg-raised text-fg shadow-sm' : 'text-fg-subtle hover:text-fg-body'"
        @click="filter = t.key"
      >
        {{ t.label }}
        <span v-if="t.count" class="font-mono text-[10px]" :class="filter === t.key ? 'text-fg-muted' : 'text-fg-subtle'">
          {{ t.count }}
        </span>
      </button>
    </div>

    <!-- 列表 -->
    <div v-if="loading" class="mt-3 grid grid-cols-[repeat(auto-fill,minmax(216px,1fr))] gap-3">
      <div
        v-for="i in 4"
        :key="i"
        class="aspect-[16/12] animate-pulse rounded-xl border border-line bg-panel/50"
      />
    </div>

    <div
      v-else-if="filtered.length"
      class="mt-3 grid grid-cols-[repeat(auto-fill,minmax(216px,1fr))] gap-3"
    >
      <AssetCard
        v-for="a in filtered"
        :key="a.id"
        :asset="a"
        :editable="editable"
        action-label="从本项目移出"
        @open="openPreview(a)"
        @edit="openEditor(a)"
        @remove="askRemove(a)"
      />
    </div>

    <div
      v-else
      class="mt-3 grid place-items-center gap-2 rounded-xl border border-dashed border-line px-6 py-14 text-center"
    >
      <div class="grid size-10 place-items-center rounded-xl border border-line text-fg-subtle">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
          <path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z" />
        </svg>
      </div>
      <p class="text-[12.5px] text-fg-body">
        {{ filter === 'all' ? '还没有引用素材' : `还没有引用${kindLabel(filter)}素材` }}
      </p>
      <p class="text-[11.5px] text-fg-subtle">
        点右上角「从素材库添加」把已有素材引进来；素材库在左侧导航里
      </p>
      <p class="mt-1 max-w-[420px] text-[10.5px] leading-relaxed text-fg-faint">
        {{ extHint }}
      </p>
    </div>

    <AssetPickerDialog
      :open="picker.open"
      :linked-ids="items.map((a) => a.id)"
      :busy="picker.busy"
      :error="picker.error"
      @close="picker.open = false"
      @submit="submitPick"
    />

    <AssetPreview :open="preview.open" :asset="preview.asset" @close="preview.open = false" />

    <ResourceEditor
      :open="editor.open"
      :project-id="projectId"
      :asset="editor.asset"
      @close="onEditorClose"
      @created="onEdited"
    />

    <ConfirmDialog
      :open="removing.open"
      title="移出项目"
      :message="`「${removing.asset?.name ?? ''}」只是从本项目移出，素材库里还留着，别的项目也不受影响。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="移出"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
