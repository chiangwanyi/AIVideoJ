<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ProjectCard from '../components/ProjectCard.vue'
import ProjectDialog from '../components/ProjectDialog.vue'
import ThemeToggle from '../components/ThemeToggle.vue'
import { api } from '../lib/api'
import type { Project, ProjectSort, Ratio } from '../lib/types'

const projects = ref<Project[]>([])
const loading = ref(true)
const error = ref('')
const online = ref(false)
const sort = ref<ProjectSort>('updated')

const sortOptions: { key: ProjectSort; label: string }[] = [
  { key: 'updated', label: '最近更新' },
  { key: 'name', label: '名称' },
]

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
const dialog = reactive({
  open: false,
  mode: 'create' as 'create' | 'edit',
  project: null as Project | null,
  submitting: false,
  error: '',
})

function openCreate() {
  Object.assign(dialog, { open: true, mode: 'create', project: null, error: '' })
}

function openEdit(p: Project) {
  Object.assign(dialog, { open: true, mode: 'edit', project: p, error: '' })
}

async function submitProject(payload: {
  name: string
  description: string
  defaultRatio: Ratio
}) {
  dialog.submitting = true
  dialog.error = ''
  try {
    if (dialog.mode === 'edit' && dialog.project) {
      const updated = await api.updateProject(dialog.project.id, payload)
      const i = projects.value.findIndex((p) => p.id === updated.id)
      if (i >= 0) projects.value[i] = updated
      dialog.open = false
      if (sort.value !== 'updated') await load()
    } else {
      const created = await api.createProject(payload)
      dialog.open = false
      if (sort.value === 'updated') projects.value = [created, ...projects.value]
      else await load()
    }
  } catch (e) {
    dialog.error = e instanceof Error ? e.message : String(e)
  } finally {
    dialog.submitting = false
  }
}

/* ---------- 删除 ---------- */
const removing = reactive({
  open: false,
  project: null as Project | null,
  busy: false,
  error: '',
})

function askDelete(p: Project) {
  Object.assign(removing, { open: true, project: p, busy: false, error: '' })
}

async function confirmDelete() {
  if (!removing.project) return
  removing.busy = true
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

/* ---------- 卡片操作菜单 ---------- */
const menu = reactive({
  open: false,
  x: 0,
  y: 0,
  project: null as Project | null,
})

function openMenu(p: Project, event: MouseEvent) {
  menu.project = p
  menu.x = Math.min(event.clientX, window.innerWidth - 168)
  menu.y = Math.min(event.clientY + 6, window.innerHeight - 110)
  menu.open = true
}

function closeMenu() {
  menu.open = false
}

function menuEdit() {
  const p = menu.project
  closeMenu()
  if (p) openEdit(p)
}

function menuDelete() {
  const p = menu.project
  closeMenu()
  if (p) askDelete(p)
}

function toProject(id: number) {
  location.hash = `#/p/${id}`
}

onMounted(() => document.addEventListener('click', closeMenu))
onUnmounted(() => document.removeEventListener('click', closeMenu))
</script>

<template>
  <div class="min-h-full">
    <header
      class="sticky top-0 z-20 border-b border-line bg-canvas/85 backdrop-blur-md"
    >
      <div class="flex h-[52px] items-center gap-4 px-5">
        <div class="flex items-center gap-2.5">
          <div
            class="grid size-[26px] place-items-center rounded-lg bg-gradient-to-br from-violet-500 to-cyan-400 text-[10px] font-extrabold tracking-tighter text-zinc-950"
          >
            AI
          </div>
          <span class="text-[13px] font-semibold tracking-wide text-fg">AIVideoJ</span>
        </div>

        <nav class="flex items-center gap-1.5 text-[12.5px] text-fg-subtle">
          <span>/</span>
          <span class="text-fg">项目</span>
        </nav>

        <div class="ml-auto flex items-center gap-2.5">
          <a
            href="#/settings"
            class="grid size-[26px] place-items-center rounded-md border border-line bg-panel text-fg-muted transition hover:border-line-strong hover:bg-soft hover:text-fg"
            title="设置 · 大模型接入"
            aria-label="设置"
          >
            <svg
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6" />
            </svg>
          </a>
          <ThemeToggle />
          <span
            class="inline-flex h-[26px] items-center gap-1.5 rounded-md border px-2.5 text-[11.5px]"
            :class="
              online
                ? 'border-line bg-panel text-fg-muted'
                : 'border-amber-500/30 bg-amber-500/[0.07] text-warning'
            "
          >
            <span
              class="size-1.5 rounded-full"
              :class="online ? 'bg-emerald-400' : 'bg-amber-400'"
            />
            {{ online ? '服务在线' : '服务离线' }}
          </span>
          <button
            type="button"
            class="inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
            @click="openCreate"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round">
              <path d="M12 5v14M5 12h14" />
            </svg>
            新建项目
          </button>
        </div>
      </div>
    </header>

    <main class="mx-auto max-w-[1180px] px-6 pb-20 pt-5">
      <div class="mb-5 flex items-start gap-3">
        <div>
          <h1 class="text-[17px] font-semibold tracking-tight text-fg">项目</h1>
          <p class="mt-0.5 text-[12px] text-fg-subtle">
            一个项目 = 一组分镜 + 素材 + 一条成片时间线
          </p>
        </div>
        <div class="ml-auto flex gap-0.5 rounded-lg border border-line bg-panel p-0.5">
          <button
            v-for="opt in sortOptions"
            :key="opt.key"
            type="button"
            class="h-6 rounded-md px-2.5 text-[11.5px] transition"
            :class="
              sort === opt.key
                ? 'bg-raised text-fg shadow-sm'
                : 'text-fg-subtle hover:text-fg-body'
            "
            @click="sort = opt.key"
          >
            {{ opt.label }}
          </button>
        </div>
      </div>

      <p
        v-if="error"
        class="mb-4 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-danger"
      >
        {{ error }}
        <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
      </p>

      <div v-if="loading" class="grid grid-cols-[repeat(auto-fill,minmax(268px,1fr))] gap-3.5">
        <div
          v-for="i in 3"
          :key="i"
          class="h-[212px] animate-pulse rounded-xl border border-line bg-panel/50"
        />
      </div>

      <div
        v-else-if="projects.length"
        class="grid grid-cols-[repeat(auto-fill,minmax(268px,1fr))] gap-3.5"
      >
        <ProjectCard
          v-for="p in projects"
          :key="p.id"
          :project="p"
          @open="toProject(p.id)"
          @menu="openMenu(p, $event)"
        />

        <button
          type="button"
          class="grid min-h-[212px] place-items-center gap-2 rounded-xl border border-dashed border-line text-fg-subtle transition hover:border-line-strong hover:bg-soft hover:text-fg-muted"
          @click="openCreate"
        >
          <span class="grid size-[34px] place-items-center rounded-lg border border-line">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round">
              <path d="M12 5v14M5 12h14" />
            </svg>
          </span>
          <span class="text-[12px]">新建项目</span>
        </button>
      </div>

      <div
        v-else
        class="grid place-items-center gap-3 rounded-xl border border-dashed border-line px-6 py-20 text-center"
      >
        <div class="grid size-11 place-items-center rounded-xl border border-line text-fg-subtle">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
            <path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z" />
          </svg>
        </div>
        <div>
          <p class="text-[13px] text-fg-body">还没有项目</p>
          <p class="mt-1 text-[11.5px] text-fg-subtle">
            一个项目装一条片子：分镜、素材、时间线都在里面
          </p>
        </div>
        <button
          type="button"
          class="mt-1 inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3.5 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
          @click="openCreate"
        >
          新建第一个项目
        </button>
      </div>
    </main>

    <!-- 卡片操作菜单 -->
    <Teleport to="body">
      <div
        v-if="menu.open"
        class="fixed z-50 w-[152px] overflow-hidden rounded-lg border border-line bg-panel p-1 shadow-[0_16px_40px_-12px_rgba(0,0,0,.95)]"
        :style="{ left: `${menu.x}px`, top: `${menu.y}px` }"
        @click.stop
      >
        <button
          type="button"
          class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[12px] text-fg-body transition hover:bg-soft"
          @click="menuEdit"
        >
          编辑项目
        </button>
        <button
          type="button"
          class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[12px] text-danger transition hover:bg-rose-500/10"
          @click="menuDelete"
        >
          删除项目
        </button>
      </div>
    </Teleport>

    <ProjectDialog
      :open="dialog.open"
      :mode="dialog.mode"
      :project="dialog.project"
      :submitting="dialog.submitting"
      :error="dialog.error"
      @close="dialog.open = false"
      @submit="submitProject"
    />

    <ConfirmDialog
      :open="removing.open"
      title="删除项目"
      :message="`「${removing.project?.name ?? ''}」将被永久删除，此操作不可撤销。`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmDelete"
    />
  </div>
</template>
