<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api, resourceFileURL, uploadResources } from '../../lib/api'
import { loadCapabilities } from '../../lib/caps'
import { formatBytes, formatRelative } from '../../lib/format'
import { ACCEPT_ATTR, RESOURCE_EXT, RESOURCE_KINDS, kindLabel } from '../../lib/resource'
import type { Resource, ResourceKind } from '../../lib/types'
import type { MAction } from '../components/actions'
import MActionSheet from '../components/MActionSheet.vue'
import MConfirm from '../components/MConfirm.vue'
import MSheet from '../components/MSheet.vue'
import {
  MOBILE_EDITING_DESC,
  MOBILE_EDITING_ENABLED,
  MOBILE_EDITING_HINT,
  MOBILE_EDITING_TITLE,
} from '../editing'

const props = defineProps<{ projectId: number }>()

const items = ref<Resource[]>([])
const loading = ref(true)
const error = ref('')
const notice = ref('')
const filter = ref<'all' | ResourceKind>('all')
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

/** 手机屏放不下全量扩展名，每类只列前三个当代表 */
const extHint = computed(() =>
  RESOURCE_KINDS.map((k) => `${k.label} ${RESOURCE_EXT[k.key].slice(0, 3).join('/')}`).join(' · '),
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

/**
 * 编辑能力：先看这一版要不要开放（`editing.ts`），再看后端有没有 ffmpeg。
 * 两道门都过了才真的进编辑器 —— 移动端目前停在第一道。
 */
const capsEditing = ref(true)
const capsReason = ref('')

onMounted(() => {
  void loadCapabilities().then((c) => {
    capsEditing.value = c.editing
    capsReason.value = c.editingReason ?? ''
  })
})

const editingAllowed = computed(() => MOBILE_EDITING_ENABLED && capsEditing.value)

/** 点了「编辑视频」但进不去时的说明 */
const blocked = reactive({ open: false, title: MOBILE_EDITING_TITLE, desc: MOBILE_EDITING_DESC })

function askEditingBlocked() {
  blocked.title = MOBILE_EDITING_ENABLED ? '这台设备不能剪辑' : MOBILE_EDITING_TITLE
  blocked.desc =
    MOBILE_EDITING_ENABLED && capsReason.value
      ? capsReason.value
      : MOBILE_EDITING_DESC
  blocked.open = true
}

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

/* ---------- 行菜单 ---------- */

const menu = reactive({ open: false, resource: null as Resource | null })

const menuActions = computed<MAction[]>(() => {
  const r = menu.resource
  const list: MAction[] = [{ key: 'preview', label: '预览' }]
  if (r?.kind === 'video') {
    // 入口保留：移动端暂不开放时置灰 + 标注，点了给说明，别让按钮凭空消失
    list.push({
      key: 'edit',
      label: '编辑视频',
      hint: editingAllowed.value ? '时间轴截取片段 / 抽帧 / 提音频' : MOBILE_EDITING_HINT,
      disabled: !editingAllowed.value,
      badge: editingAllowed.value ? undefined : '暂不开放',
    })
  }
  list.push({ key: 'download', label: '下载到本机' })
  list.push({ key: 'remove', label: '删除资源', hint: '文件会从磁盘删除，不可恢复', danger: true })
  return list
})

function openMenu(r: Resource) {
  menu.resource = r
  menu.open = true
}

function pickMenu(key: string) {
  const r = menu.resource
  menu.open = false
  if (!r) return
  if (key === 'preview') openPreview(r)
  if (key === 'edit') {
    if (editingAllowed.value) openEditor(r)
    else askEditingBlocked()
  }
  if (key === 'download') window.location.href = resourceFileURL(props.projectId, r.id, true)
  if (key === 'remove') askRemove(r)
}

function openEditor(r: Resource) {
  location.hash = `#/m/p/${props.projectId}/resources/${r.id}/edit`
}

/* ---------- 预览 ---------- */

const preview = reactive({ open: false, resource: null as Resource | null, text: '', loading: false, error: '' })

async function openPreview(r: Resource) {
  Object.assign(preview, { open: true, resource: r, text: '', error: '', loading: r.kind === 'text' })
  if (r.kind !== 'text') return
  try {
    const res = await fetch(r.url)
    if (!res.ok) throw new Error(`读取失败 ${res.status}`)
    preview.text = await res.text()
  } catch (e) {
    preview.error = e instanceof Error ? e.message : String(e)
  } finally {
    preview.loading = false
  }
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

const composer = reactive({ open: false, name: '', content: '', busy: false, error: '' })

function openComposer() {
  Object.assign(composer, { open: true, name: '', content: '', busy: false, error: '' })
}

async function submitText() {
  const name = composer.name.trim()
  if (!name) {
    composer.error = '名称不能为空'
    return
  }
  composer.busy = true
  composer.error = ''
  try {
    const created = await api.createTextResource(props.projectId, name, composer.content)
    items.value = [created, ...items.value]
    if (filter.value !== 'all' && filter.value !== 'text') filter.value = 'all'
    composer.open = false
  } catch (e) {
    composer.error = e instanceof Error ? e.message : String(e)
  } finally {
    composer.busy = false
  }
}

/* 音频没有封面，用稳定假波形保证同一文件每次长得一样 */
function bars(id: number) {
  return Array.from({ length: 12 }, (_, i) => 8 + ((id * 7919 + i * 104729) % 20))
}

function extLabel(r: Resource) {
  return r.ext.replace('.', '').toUpperCase() || 'FILE'
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex items-start gap-2">
      <div class="min-w-0 flex-1">
        <h2 class="text-[16px] font-semibold tracking-tight text-fg">资源</h2>
        <p class="mt-0.5 text-[11.5px] leading-relaxed text-fg-subtle">
          <template v-if="items.length">
            {{ items.length }} 个 · {{ formatBytes(totalSize) }}
          </template>
          <template v-else>{{ extHint }}</template>
        </p>
      </div>
      <button
        type="button"
        class="h-9 shrink-0 rounded-full border border-line bg-raised/60 px-3 text-[12.5px] text-fg active:bg-raised"
        @click="openComposer"
      >
        新建文本
      </button>
      <button
        type="button"
        class="h-9 shrink-0 rounded-full bg-violet-600 px-3.5 text-[12.5px] font-medium text-white active:bg-violet-500"
        @click="pick"
      >
        上传
      </button>
    </div>

    <input ref="input" type="file" multiple :accept="ACCEPT_ATTR" class="hidden" @change="onPick" />

    <div
      class="rounded-2xl border border-dashed border-line bg-soft px-4 py-4 active:bg-raised/60"
      @click="pick"
    >
      <p class="text-[12.5px] text-fg-body">点这里上传文件</p>
      <p class="mt-0.5 break-words text-[11px] leading-relaxed text-fg-subtle">{{ extHint }}</p>
    </div>

    <div v-if="uploading.active" class="rounded-xl border border-line bg-panel/70 px-3 py-2">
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

    <p v-if="error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2.5 text-[12px] text-danger">
      {{ error }}
      <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
    </p>
    <p v-else-if="notice" class="rounded-xl border border-amber-500/30 bg-amber-500/[0.07] px-3 py-2.5 text-[12px] text-warning">
      {{ notice }}
    </p>

    <div class="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1">
      <button
        v-for="t in tabs"
        :key="t.key"
        type="button"
        class="h-8 shrink-0 rounded-full border px-3 text-[12.5px] transition"
        :class="filter === t.key ? 'border-violet-500/50 bg-violet-500/15 text-fg' : 'border-line bg-panel/60 text-fg-subtle'"
        @click="filter = t.key"
      >
        {{ t.label }}<span v-if="t.count" class="ml-1 font-mono text-[10.5px] text-fg-subtle">{{ t.count }}</span>
      </button>
    </div>

    <div v-if="loading" class="flex flex-col gap-2.5">
      <div v-for="i in 4" :key="i" class="h-[68px] animate-pulse rounded-2xl border border-line bg-panel/50" />
    </div>

    <div v-else-if="filtered.length" class="flex flex-col gap-2.5">
      <div
        v-for="r in filtered"
        :key="r.id"
        class="flex items-center gap-3 rounded-2xl border border-line bg-panel/60 p-2"
      >
        <div class="relative size-[62px] shrink-0 overflow-hidden rounded-xl bg-canvas/80" @click="openPreview(r)">
          <video
            v-if="r.kind === 'video'"
            :src="`${r.url}#t=0.1`"
            preload="metadata"
            muted
            playsinline
            class="pointer-events-none size-full object-cover"
          />
          <img v-else-if="r.kind === 'image'" :src="r.url" :alt="r.name" loading="lazy" class="size-full object-cover" />
          <div v-else-if="r.kind === 'audio'" class="flex size-full items-end justify-center gap-[2px] px-1.5 pb-2 pt-2">
            <i
              v-for="(h, i) in bars(r.id)"
              :key="i"
              class="w-[2px] rounded-full bg-gradient-to-t from-violet-500/70 to-cyan-400/60"
              :style="{ height: `${h}px` }"
            />
          </div>
          <div v-else class="grid size-full place-items-center">
            <span class="font-mono text-[11px] font-semibold text-fg-subtle">{{ extLabel(r) }}</span>
          </div>
        </div>

        <div class="min-w-0 flex-1" @click="openPreview(r)">
          <p class="truncate text-[13px] text-fg">{{ r.name }}</p>
          <p class="mt-1 flex items-center gap-1.5 text-[11px] text-fg-subtle">
            <span class="rounded bg-soft px-1 py-px">{{ kindLabel(r.kind) }}</span>
            <span class="font-mono">{{ formatBytes(r.size) }}</span>
            <span class="truncate">{{ formatRelative(r.createdAt) }}</span>
          </p>
        </div>

        <button
          type="button"
          class="-mr-1 grid size-10 shrink-0 place-items-center rounded-full text-fg-subtle active:bg-soft"
          aria-label="资源操作"
          @click="openMenu(r)"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor">
            <circle cx="5" cy="12" r="1.7" />
            <circle cx="12" cy="12" r="1.7" />
            <circle cx="19" cy="12" r="1.7" />
          </svg>
        </button>
      </div>
    </div>

    <div v-else class="grid place-items-center gap-2 rounded-2xl border border-dashed border-line px-5 py-14 text-center">
      <p class="text-[13.5px] text-fg-body">
        {{ filter === 'all' ? '还没有资源' : `还没有${tabs.find((t) => t.key === filter)?.label}资源` }}
      </p>
      <p class="text-[12px] leading-relaxed text-fg-subtle">点上方「上传」选文件，或新建一份文本资源</p>
    </div>

    <!-- 全屏预览 -->
    <Teleport to="body">
      <Transition name="m-fade">
        <div v-if="preview.open && preview.resource" class="fixed inset-0 z-50 flex flex-col bg-black/95">
          <div class="flex shrink-0 items-center gap-2 px-3 pb-2 pt-[calc(env(safe-area-inset-top)+10px)]">
            <div class="min-w-0 flex-1">
              <p class="truncate text-[13px] text-white/90">{{ preview.resource.name }}</p>
              <p class="text-[10.5px] text-white/45">
                {{ kindLabel(preview.resource.kind) }} · {{ formatBytes(preview.resource.size) }}
              </p>
            </div>
            <a
              :href="resourceFileURL(projectId, preview.resource.id, true)"
              class="grid size-10 place-items-center rounded-full text-white/70 active:bg-white/10"
              aria-label="下载"
            >
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 4v10m0 0l3.5-3.5M12 14l-3.5-3.5M5 18h14" />
              </svg>
            </a>
            <button
              type="button"
              class="grid size-10 place-items-center rounded-full text-white/70 active:bg-white/10"
              aria-label="关闭"
              @click="preview.open = false"
            >
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
                <path d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
          </div>

          <div class="flex min-h-0 flex-1 items-center justify-center overflow-auto px-2 pb-[calc(env(safe-area-inset-bottom)+16px)]">
            <video
              v-if="preview.resource.kind === 'video'"
              :key="preview.resource.url"
              :src="preview.resource.url"
              controls
              autoplay
              playsinline
              class="max-h-full w-full bg-black object-contain"
            />
            <img
              v-else-if="preview.resource.kind === 'image'"
              :key="preview.resource.url"
              :src="preview.resource.url"
              :alt="preview.resource.name"
              class="max-h-full w-full object-contain"
            />
            <div v-else-if="preview.resource.kind === 'audio'" class="w-full px-4">
              <div class="mb-6 flex items-end justify-center gap-[3px]">
                <i
                  v-for="i in 34"
                  :key="i"
                  class="w-[3px] rounded-full bg-gradient-to-t from-violet-500/70 to-cyan-400/60"
                  :style="{ height: `${16 + ((preview.resource.id * 131 + i * 37) % 46)}px` }"
                />
              </div>
              <audio :key="preview.resource.url" :src="preview.resource.url" controls autoplay class="w-full" />
            </div>
            <div v-else class="w-full">
              <p v-if="preview.loading" class="py-10 text-center text-[13px] text-white/60">读取中…</p>
              <p v-else-if="preview.error" class="rounded-xl bg-rose-500/15 px-3 py-2 text-[12.5px] text-rose-300">
                {{ preview.error }}
              </p>
              <pre
                v-else
                class="whitespace-pre-wrap break-words rounded-xl bg-white/5 p-3 font-mono text-[12px] leading-relaxed text-white/80"
              >{{ preview.text }}</pre>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <MActionSheet
      :open="menu.open"
      :title="menu.resource?.name"
      :actions="menuActions"
      @close="menu.open = false"
      @pick="pickMenu"
    />

    <!-- 新建文本 -->
    <MSheet :open="composer.open" title="新建文本资源" desc="落在项目资源目录里，可作为提示词、字幕或配置引用" @close="composer.open = false">
      <div class="flex flex-col gap-4">
        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">名称 <i class="text-brand">*</i></span>
          <input
            v-model="composer.name"
            maxlength="120"
            placeholder="例：第 3 幕台词"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>
        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">内容</span>
          <textarea
            v-model="composer.content"
            rows="8"
            placeholder="正文…"
            class="w-full resize-y rounded-xl border border-line bg-canvas px-3 py-2.5 text-[16px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>
        <p v-if="composer.error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-danger">
          {{ composer.error }}
        </p>
      </div>

      <template #footer>
        <div class="flex gap-2">
          <button
            type="button"
            class="h-11 flex-1 rounded-xl border border-line bg-raised/60 text-[14.5px] text-fg active:bg-raised"
            @click="composer.open = false"
          >
            取消
          </button>
          <button
            type="button"
            :disabled="composer.busy"
            class="h-11 flex-1 rounded-xl bg-violet-600 text-[14.5px] font-medium text-white active:bg-violet-500 disabled:bg-raised disabled:text-fg-subtle"
            @click="submitText"
          >
            {{ composer.busy ? '保存中…' : '创建' }}
          </button>
        </div>
      </template>
    </MSheet>

    <MConfirm
      :open="removing.open"
      title="删除资源"
      :message="`「${removing.resource?.name ?? ''}」会从磁盘删除，不可恢复。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />

    <!-- 剪辑入口保留但暂不开放：说清楚原因和替代路径 -->
    <MSheet :open="blocked.open" :title="blocked.title" :desc="blocked.desc" @close="blocked.open = false">
      <ul class="flex flex-col gap-2 text-[12.5px] leading-relaxed text-fg-muted">
        <li class="flex gap-2">
          <span class="text-fg-faint">·</span>
          <span>桌面端：资源卡片上的铅笔图标进编辑器，支持截取片段 / 抽帧 / 提音频。</span>
        </li>
        <li class="flex gap-2">
          <span class="text-fg-faint">·</span>
          <span>手机端：上传、预览、编排分镜、调远程 ComfyUI 都正常，不受影响。</span>
        </li>
      </ul>

      <template #footer>
        <button
          type="button"
          class="h-11 w-full rounded-xl border border-line bg-raised/60 text-[14.5px] text-fg active:bg-raised"
          @click="blocked.open = false"
        >
          知道了
        </button>
      </template>
    </MSheet>
  </div>
</template>
