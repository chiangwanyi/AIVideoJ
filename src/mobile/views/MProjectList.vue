<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../lib/api'
import { coverStyle } from '../../lib/cover'
import { formatDuration, formatRelative } from '../../lib/format'
import { theme, toggleTheme } from '../../lib/theme'
import { RATIOS, type Project, type ProjectSort, type Ratio } from '../../lib/types'
import { preferDesktop } from '../detect'
import MActionSheet from '../components/MActionSheet.vue'
import MConfirm from '../components/MConfirm.vue'
import MSheet from '../components/MSheet.vue'

const projects = ref<Project[]>([])
const loading = ref(true)
const error = ref('')
const online = ref(false)
const sort = ref<ProjectSort>('updated')

const SORTS: { key: ProjectSort; label: string }[] = [
  { key: 'updated', label: '最近更新' },
  { key: 'created', label: '最新创建' },
  { key: 'name', label: '名称' },
]

const isDark = computed(() => theme.value === 'dark')

async function load() {
  loading.value = true
  error.value = ''
  try {
    projects.value = await api.listProjects(sort.value)
    online.value = true
  } catch (e) {
    online.value = false
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)
watch(sort, load)

/* ---------- 新建 / 编辑 ---------- */

const form = reactive({
  open: false,
  mode: 'create' as 'create' | 'edit',
  project: null as Project | null,
  name: '',
  description: '',
  ratio: '16:9' as Ratio,
  busy: false,
  error: '',
})

function openCreate() {
  Object.assign(form, {
    open: true,
    mode: 'create',
    project: null,
    name: '',
    description: '',
    ratio: '16:9',
    busy: false,
    error: '',
  })
}

function openEdit(p: Project) {
  Object.assign(form, {
    open: true,
    mode: 'edit',
    project: p,
    name: p.name,
    description: p.description,
    ratio: (RATIOS as readonly string[]).includes(p.defaultRatio) ? (p.defaultRatio as Ratio) : '16:9',
    busy: false,
    error: '',
  })
}

async function submitForm() {
  const name = form.name.trim()
  if (!name) {
    form.error = '项目名称不能为空'
    return
  }
  if (name.length > 80) {
    form.error = '项目名称不能超过 80 字'
    return
  }
  if (form.description.trim().length > 200) {
    form.error = '描述不能超过 200 字'
    return
  }

  form.busy = true
  form.error = ''
  const payload = { name, description: form.description.trim(), defaultRatio: form.ratio }
  try {
    if (form.mode === 'edit' && form.project) {
      const updated = await api.updateProject(form.project.id, payload)
      const i = projects.value.findIndex((p) => p.id === updated.id)
      if (i >= 0) projects.value[i] = updated
      form.open = false
      if (sort.value !== 'updated') await load()
    } else {
      const created = await api.createProject(payload)
      form.open = false
      if (sort.value === 'updated') projects.value = [created, ...projects.value]
      else await load()
    }
  } catch (e) {
    form.error = e instanceof Error ? e.message : String(e)
  } finally {
    form.busy = false
  }
}

/* ---------- 卡片菜单 ---------- */

const menu = reactive({ open: false, project: null as Project | null })

const menuActions = [
  { key: 'edit', label: '编辑项目', hint: '改名称、描述、默认画面比例' },
  { key: 'remove', label: '删除项目', hint: '连同分镜与素材记录一起删除，不可撤销', danger: true },
]

function openMenu(p: Project) {
  menu.project = p
  menu.open = true
}

function pickMenu(key: string) {
  const p = menu.project
  menu.open = false
  if (!p) return
  if (key === 'edit') openEdit(p)
  if (key === 'remove') askRemove(p)
}

/* ---------- 删除 ---------- */

const removing = reactive({
  open: false,
  project: null as Project | null,
  busy: false,
  error: '',
})

function askRemove(p: Project) {
  Object.assign(removing, { open: true, project: p, busy: false, error: '' })
}

async function confirmRemove() {
  if (!removing.project) return
  removing.busy = true
  removing.error = ''
  try {
    await api.deleteProject(removing.project.id)
    projects.value = projects.value.filter((p) => p.id !== removing.project!.id)
    removing.open = false
  } catch (e) {
    removing.error = e instanceof Error ? e.message : String(e)
  } finally {
    removing.busy = false
  }
}

function toProject(id: number) {
  location.hash = `#/m/p/${id}`
}

function useDesktop() {
  preferDesktop()
  location.hash = '#/'
}
</script>

<template>
  <div class="min-h-full pb-24">
    <header class="sticky top-0 z-20 border-b border-line bg-canvas/90 pt-[env(safe-area-inset-top)] backdrop-blur-md">
      <div class="flex h-12 items-center gap-2 px-4">
        <div class="flex items-center gap-2">
          <div
            class="grid size-[26px] place-items-center rounded-lg bg-gradient-to-br from-violet-500 to-cyan-400 text-[10px] font-extrabold tracking-tighter text-zinc-950"
          >
            AI
          </div>
          <span class="text-[13.5px] font-semibold tracking-wide text-fg">AIVideoJ</span>
        </div>

        <div class="ml-auto flex items-center gap-1">
          <span
            class="inline-flex h-7 items-center gap-1.5 rounded-full border px-2 text-[11px]"
            :class="online ? 'border-line bg-panel text-fg-muted' : 'border-amber-500/30 bg-amber-500/[0.07] text-warning'"
          >
            <i class="size-1.5 rounded-full" :class="online ? 'bg-emerald-400' : 'bg-amber-400'" />
            {{ online ? '在线' : '离线' }}
          </span>
          <button
            type="button"
            class="grid size-9 place-items-center rounded-full text-fg-muted active:bg-soft"
            :aria-label="isDark ? '切换到浅色主题' : '切换到深色主题'"
            @click="toggleTheme"
          >
            <svg
              v-if="isDark"
              width="16"
              height="16"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <circle cx="12" cy="12" r="4" />
              <path d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
            </svg>
            <svg
              v-else
              width="16"
              height="16"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M20 14.5A8.5 8.5 0 019.5 4a8.5 8.5 0 1010.5 10.5z" />
            </svg>
          </button>
          <button
            type="button"
            class="h-9 rounded-full px-2 text-[11.5px] text-fg-subtle active:bg-soft"
            @click="useDesktop"
          >
            桌面版
          </button>
        </div>
      </div>
    </header>

    <main class="px-4 pt-4">
      <div class="flex items-baseline gap-2">
        <h1 class="text-[20px] font-semibold tracking-tight text-fg">项目</h1>
        <span class="font-mono text-[12px] text-fg-subtle">{{ projects.length }}</span>
      </div>
      <p class="mt-1 text-[12px] leading-relaxed text-fg-subtle">
        一个项目 = 一组分镜 + 素材 + 一条成片时间线
      </p>

      <div class="mt-3 -mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1">
        <button
          v-for="s in SORTS"
          :key="s.key"
          type="button"
          class="h-8 shrink-0 rounded-full border px-3 text-[12.5px] transition"
          :class="sort === s.key ? 'border-violet-500/50 bg-violet-500/15 text-fg' : 'border-line bg-panel/60 text-fg-subtle'"
          @click="sort = s.key"
        >
          {{ s.label }}
        </button>
      </div>

      <p v-if="error" class="mt-3 rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2.5 text-[12.5px] text-danger">
        {{ error }}
        <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
      </p>

      <div v-if="loading" class="mt-3 flex flex-col gap-3">
        <div v-for="i in 3" :key="i" class="h-40 animate-pulse rounded-2xl border border-line bg-panel/50" />
      </div>

      <div v-else-if="projects.length" class="mt-3 flex flex-col gap-3">
        <div
          v-for="p in projects"
          :key="p.id"
          class="relative overflow-hidden rounded-2xl border border-line bg-panel/70 active:bg-raised/50"
          @click="toProject(p.id)"
        >
          <div class="h-[86px]" :style="coverStyle(p.cover)" />
          <div class="px-3.5 pb-3 pt-2.5">
            <div class="flex items-start gap-2">
              <h2 class="min-w-0 flex-1 truncate pt-1.5 text-[15px] font-medium text-fg">{{ p.name }}</h2>
              <button
                type="button"
                class="-mr-1.5 -mt-1 grid size-9 shrink-0 place-items-center rounded-full text-fg-subtle active:bg-soft"
                aria-label="项目操作"
                @click.stop="openMenu(p)"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor">
                  <circle cx="5" cy="12" r="1.7" />
                  <circle cx="12" cy="12" r="1.7" />
                  <circle cx="19" cy="12" r="1.7" />
                </svg>
              </button>
            </div>
            <p class="mt-0.5 line-clamp-2 text-[12.5px] leading-relaxed text-fg-subtle">
              {{ p.description || '暂无描述' }}
            </p>
            <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-fg-muted">
              <span>{{ p.defaultRatio }}</span>
              <span class="text-fg-faint">·</span>
              <span>{{ p.shotCount }} 分镜</span>
              <span class="text-fg-faint">·</span>
              <span>{{ p.durationSec > 0 ? formatDuration(Math.round(p.durationSec)) : '—' }}</span>
              <span class="ml-auto font-sans text-fg-subtle">{{ formatRelative(p.updatedAt) }}</span>
            </div>
          </div>
        </div>
      </div>

      <div v-else class="mt-3 grid place-items-center gap-3 rounded-2xl border border-dashed border-line px-6 py-16 text-center">
        <div class="grid size-12 place-items-center rounded-2xl border border-line text-fg-subtle">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
            <path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z" />
          </svg>
        </div>
        <div>
          <p class="text-[14px] text-fg-body">还没有项目</p>
          <p class="mt-1 text-[12px] leading-relaxed text-fg-subtle">一个项目装一条片子：分镜、素材、时间线都在里面</p>
        </div>
        <button
          type="button"
          class="mt-1 h-10 rounded-xl bg-violet-600 px-4 text-[13.5px] font-medium text-white active:bg-violet-500"
          @click="openCreate"
        >
          新建第一个项目
        </button>
      </div>
    </main>

    <button
      type="button"
      class="fixed right-4 z-30 grid size-14 place-items-center rounded-full bg-violet-600 text-white shadow-[0_12px_30px_-8px_rgba(124,58,237,.9)] active:bg-violet-500"
      style="bottom: calc(env(safe-area-inset-bottom) + 20px)"
      aria-label="新建项目"
      @click="openCreate"
    >
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
        <path d="M12 5v14M5 12h14" />
      </svg>
    </button>

    <!-- 新建 / 编辑项目 -->
    <MSheet
      :open="form.open"
      :title="form.mode === 'edit' ? '编辑项目' : '新建项目'"
      desc="名称必填；比例决定新建分镜时的默认画幅"
      @close="form.open = false"
    >
      <div class="flex flex-col gap-4">
        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">项目名称 <i class="text-brand">*</i></span>
          <input
            v-model="form.name"
            maxlength="80"
            placeholder="例：雾港 · 赛博短片"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>

        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">一句话描述</span>
          <input
            v-model="form.description"
            maxlength="200"
            placeholder="这个片子要做什么"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>

        <div>
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">默认比例</span>
          <div class="flex gap-1 rounded-xl border border-line bg-canvas p-1">
            <button
              v-for="r in RATIOS"
              :key="r"
              type="button"
              class="h-9 flex-1 rounded-lg text-[13px] transition"
              :class="form.ratio === r ? 'bg-raised text-fg' : 'text-fg-subtle'"
              @click="form.ratio = r"
            >
              {{ r }}
            </button>
          </div>
        </div>

        <p v-if="form.error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-danger">
          {{ form.error }}
        </p>
      </div>

      <template #footer>
        <div class="flex gap-2">
          <button
            type="button"
            class="h-11 flex-1 rounded-xl border border-line bg-raised/60 text-[14.5px] text-fg active:bg-raised"
            @click="form.open = false"
          >
            取消
          </button>
          <button
            type="button"
            :disabled="form.busy"
            class="h-11 flex-1 rounded-xl bg-violet-600 text-[14.5px] font-medium text-white active:bg-violet-500 disabled:bg-raised disabled:text-fg-subtle"
            @click="submitForm"
          >
            {{ form.busy ? '保存中…' : form.mode === 'edit' ? '保存' : '创建项目' }}
          </button>
        </div>
      </template>
    </MSheet>

    <MActionSheet
      :open="menu.open"
      :title="menu.project?.name"
      :actions="menuActions"
      @close="menu.open = false"
      @pick="pickMenu"
    />

    <MConfirm
      :open="removing.open"
      title="删除项目"
      :message="`「${removing.project?.name ?? ''}」及其分镜、素材记录会被永久删除，此操作不可撤销。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
