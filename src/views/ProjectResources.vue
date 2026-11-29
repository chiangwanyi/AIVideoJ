<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ResourceCard from '../components/ResourceCard.vue'
import ResourceEditor from '../components/ResourceEditor.vue'
import ResourcePreview from '../components/ResourcePreview.vue'
import ResourceTextDialog from '../components/ResourceTextDialog.vue'
import { api, uploadResources } from '../lib/api'
import { loadCapabilities } from '../lib/caps'
import { formatBytes } from '../lib/format'
import { ACCEPT_ATTR, RESOURCE_EXT, RESOURCE_KINDS } from '../lib/resource'
import type { Resource, ResourceKind } from '../lib/types'

const props = defineProps<{ projectId: number }>()

const items = ref<Resource[]>([])
const loading = ref(true)
const error = ref('')
const notice = ref('')
const filter = ref<'all' | ResourceKind>('all')
const dragging = ref(false)
const input = ref<HTMLInputElement | null>(null)

const uploading = reactive({ active: false, percent: 0, total: 0 })

const tabs = computed(() => [
  { key: 'all' as const, label: '全部', count: items.value.length },
  ...RESOURCE_KINDS.map((k) => ({
    key: k.key,
    label: k.label,
    count: items.value.filter((r) => r.kind === k.key).length,
  })),
])

const filtered = computed(() =>
  filter.value === 'all' ? items.value : items.value.filter((r) => r.kind === filter.value),
)

const totalSize = computed(() => items.value.reduce((sum, r) => sum + r.size, 0))

/** 类型说明从白名单生成，省得加了扩展名忘了改文案。 */
const kindsText = computed(() => RESOURCE_KINDS.map((k) => k.label).join(' / '))
const extHint = computed(() =>
  RESOURCE_KINDS.map((k) => `${k.label} ${RESOURCE_EXT[k.key].join(' / ')}`).join(' · '),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    items.value = await api.listResources(props.projectId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)

/** 没有 ffmpeg 的部署（APK）不显示编辑按钮，别让用户点进去吃 503 */
const editable = ref(true)
onMounted(() => {
  void loadCapabilities().then((c) => {
    editable.value = c.editing
  })
})

/* ---------- 上传 ---------- */

function pick() {
  input.value?.click()
}

async function addFiles(files: File[]) {
  if (!files.length) return
  error.value = ''
  notice.value = ''
  uploading.active = true
  uploading.percent = 0
  uploading.total = files.length
  try {
    const res = await uploadResources(props.projectId, files, (p) => (uploading.percent = p))
    items.value = [...res.items, ...items.value]
    if (res.items.length && filter.value !== 'all' && !res.items.some((r) => r.kind === filter.value)) {
      filter.value = 'all'
    }
    if (res.errors.length) notice.value = res.errors.join('；')
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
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

/* ---------- 预览 ---------- */

const preview = reactive({ open: false, resource: null as Resource | null })

function openPreview(r: Resource) {
  preview.resource = r
  preview.open = true
}

/* ---------- 编辑器（视频时间轴） ---------- */

const editor = reactive({ open: false, resource: null as Resource | null })

function openEditor(r: Resource) {
  editor.resource = r
  editor.open = true
}

/** 编辑器产出的新资源直接插到列表头，不用等用户手动刷新。 */
function onEdited(r: Resource) {
  if (items.value.some((x) => x.id === r.id)) return
  items.value = [r, ...items.value]
  if (filter.value !== 'all' && filter.value !== r.kind) filter.value = 'all'
  notice.value = `已生成「${r.name}」`
}

/** 编辑器关掉时补一次全量拉取：任务可能在后台跑完，列表不能停在旧状态。 */
function onEditorClose() {
  editor.open = false
  void load()
}

/* ---------- 删除 ---------- */

const removing = reactive({
  open: false,
  resource: null as Resource | null,
  busy: false,
  error: '',
})

function askRemove(r: Resource) {
  Object.assign(removing, { open: true, resource: r, busy: false, error: '' })
}

async function confirmRemove() {
  if (!removing.resource) return
  removing.busy = true
  removing.error = ''
  try {
    await api.deleteResource(props.projectId, removing.resource.id)
    items.value = items.value.filter((r) => r.id !== removing.resource!.id)
    if (preview.resource?.id === removing.resource.id) preview.open = false
    removing.open = false
  } catch (e) {
    removing.error = e instanceof Error ? e.message : String(e)
  } finally {
    removing.busy = false
  }
}

/* ---------- 新建文本 ---------- */

const composer = reactive({ open: false, busy: false, error: '' })

async function submitText(payload: { name: string; content: string }) {
  composer.busy = true
  composer.error = ''
  try {
    const created = await api.createTextResource(props.projectId, payload.name, payload.content)
    items.value = [created, ...items.value]
    if (filter.value !== 'all' && filter.value !== 'text') filter.value = 'all'
    composer.open = false
  } catch (e) {
    composer.error = e instanceof Error ? e.message : String(e)
  } finally {
    composer.busy = false
  }
}
</script>

<template>
  <div>
    <div class="flex items-start gap-3">
      <div class="min-w-0">
        <h2 class="text-[15px] font-semibold tracking-tight text-fg">资源</h2>
        <p class="mt-0.5 text-[11.5px] text-fg-subtle">
          {{ kindsText }}，文件落在该项目的资源目录里
          <template v-if="items.length">
            · <span class="font-mono">{{ items.length }}</span> 个，
            <span class="font-mono">{{ formatBytes(totalSize) }}</span>
          </template>
        </p>
      </div>
      <div class="ml-auto flex shrink-0 gap-2">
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

    <input
      ref="input"
      type="file"
      multiple
      :accept="ACCEPT_ATTR"
      class="hidden"
      @change="onPick"
    />

    <!-- 拖拽区 -->
    <div
      class="mt-4 rounded-xl border border-dashed px-4 py-5 transition"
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
          <p class="text-[12.5px] text-fg-body">拖拽文件到这里，或点击选择</p>
          <p class="mt-0.5 text-[11px] text-fg-subtle">
            {{ extHint }}
          </p>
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

    <p
      v-if="error"
      class="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-danger"
    >
      {{ error }}
      <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
    </p>
    <p
      v-else-if="notice"
      class="mt-3 rounded-lg border border-amber-500/30 bg-amber-500/[0.07] px-3 py-2 text-[12px] text-warning"
    >
      {{ notice }}
    </p>

    <!-- 筛选 -->
    <div class="mt-5 flex w-fit gap-0.5 rounded-lg border border-line bg-panel p-0.5">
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
      <ResourceCard
        v-for="r in filtered"
        :key="r.id"
        :resource="r"
        :editable="editable"
        @open="openPreview(r)"
        @edit="openEditor(r)"
        @remove="askRemove(r)"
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
        {{ filter === 'all' ? '还没有资源' : `还没有${tabs.find((t) => t.key === filter)?.label}资源` }}
      </p>
      <p class="text-[11.5px] text-fg-subtle">
        拖文件进来，或点右上角「上传文件」/「新建文本」
      </p>
    </div>

    <ResourcePreview
      :open="preview.open"
      :resource="preview.resource"
      @close="preview.open = false"
    />

    <ResourceEditor
      :open="editor.open"
      :project-id="projectId"
      :resource="editor.resource"
      @close="onEditorClose"
      @created="onEdited"
    />

    <ResourceTextDialog
      :open="composer.open"
      :busy="composer.busy"
      :error="composer.error"
      @close="composer.open = false"
      @submit="submitText"
    />

    <ConfirmDialog
      :open="removing.open"
      title="删除资源"
      :message="`「${removing.resource?.name ?? ''}」会从磁盘删除，不可恢复。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
