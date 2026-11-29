<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ShotDialog from '../components/ShotDialog.vue'
import { api } from '../lib/api'
import { formatDuration, formatRelative } from '../lib/format'
import { toast } from '../lib/toast'
import { SHOT_TYPE_META, type CreateShotInput, type Ratio, type Resource, type Shot, type Skill } from '../lib/types'

/**
 * 分镜详情页（独立路由 #/p/<pid>/shots/<sid>）。
 * 以前是弹窗，候选一多、提示词一长就没地方放，所以换成整页。
 */
const props = defineProps<{ projectId: number; shotId: number; defaultRatio: Ratio }>()

const shots = ref<Shot[]>([])
const shot = ref<Shot | null>(null)
const videos = ref<Resource[]>([])
const loading = ref(true)
const busy = ref(false)

const backHref = computed(() => `#/p/${props.projectId}/shots`)

/* 提示词草稿：和库里不一致才算脏，按钮据此启用 */
const prompt = reactive({ en: '', zh: '' })

function syncPrompt() {
  prompt.en = shot.value?.promptEn ?? ''
  prompt.zh = shot.value?.promptZh ?? ''
}

const promptDirty = computed(
  () => !!shot.value && (prompt.en !== shot.value.promptEn || prompt.zh !== shot.value.promptZh),
)

async function load() {
  loading.value = true
  try {
    const [list, resources] = await Promise.all([
      api.listShots(props.projectId),
      api.listResources(props.projectId),
    ])
    shots.value = list
    shot.value = list.find((s) => s.id === props.shotId) ?? null
    videos.value = resources.filter((r) => r.kind === 'video')
    if (!shot.value) toast('这个分镜不存在或已被删除', 'error')
    syncPrompt()
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: load })
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
  void loadTranslateSkill()
})

watch(() => props.shotId, load)

const no = computed(() => (shot.value ? `SH${String(shot.value.position).padStart(2, '0')}` : ''))

const prevShot = computed(() => {
  const i = shots.value.findIndex((s) => s.id === props.shotId)
  return i > 0 ? shots.value[i - 1] : null
})
const nextShot = computed(() => {
  const i = shots.value.findIndex((s) => s.id === props.shotId)
  return i >= 0 && i < shots.value.length - 1 ? shots.value[i + 1] : null
})

const primary = computed(() => shot.value?.takes.find((t) => t.isPrimary) ?? null)

/** T2VA 才显示提示词窗口：另外两种类型的输入素材是图，不是文字 */
const showPrompt = computed(() => shot.value?.shotType === 'T2VA')

async function run(action: () => Promise<Shot>, okText: string) {
  busy.value = true
  try {
    shot.value = await action()
    if (!promptDirty.value) syncPrompt()
    toast(okText, 'success')
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    busy.value = false
  }
}

/* ---------- 候选 ---------- */

const form = reactive({ resourceId: '', seed: '', note: '' })
const seedError = computed(() =>
  form.seed.trim() && !/^\d+$/.test(form.seed.trim()) ? '种子只能是非负整数' : '',
)
const canAdd = computed(() => !!form.resourceId && !seedError.value)

/** 已经是该分镜候选的资源不再出现在下拉里，避免重复添加 */
const availableVideos = computed(() => {
  const used = new Set(shot.value?.takes.map((t) => t.resourceId) ?? [])
  return videos.value.filter((v) => !used.has(v.id))
})

function addTake() {
  if (!canAdd.value || !shot.value) return
  const seed = form.seed.trim() ? Number(form.seed.trim()) : null
  const payload = { resourceId: Number(form.resourceId), seed, note: form.note.trim() }
  const sid = shot.value.id
  void run(async () => {
    const updated = await api.addShotTake(props.projectId, sid, payload)
    form.resourceId = ''
    form.seed = ''
    form.note = ''
    return updated
  }, '已添加候选')
}

function setPrimary(takeId: number) {
  const sid = shot.value?.id
  if (!sid) return
  void run(() => api.setPrimaryTake(props.projectId, sid, takeId), '已切换主版本')
}

function removeTake(takeId: number) {
  const sid = shot.value?.id
  if (!sid) return
  void run(() => api.deleteShotTake(props.projectId, sid, takeId), '已移除候选（资源文件保留）')
}

/* ---------- 提示词（仅 T2VA） ---------- */

async function savePrompt() {
  const sid = shot.value?.id
  if (!sid) return
  await run(
    () => api.updateShot(props.projectId, sid, { promptEn: prompt.en, promptZh: prompt.zh }),
    '提示词已保存',
  )
}

/* ---------- 技能翻译：英文原文 → 中文译文 ---------- */

/** 带这个标签的技能会被当成「翻译器」；没有就退回 id 约定 */
const TRANSLATE_TAG = 'prompt-translate-zh'
const translateSkill = ref<Skill | null>(null)
const translating = ref(false)

async function loadTranslateSkill() {
  try {
    const { items } = await api.listSkills()
    translateSkill.value =
      items.find((s) => s.tags.includes(TRANSLATE_TAG)) ??
      items.find((s) => s.id === 'h3-prompt-zh') ??
      null
  } catch {
    translateSkill.value = null
  }
}

async function translatePrompt() {
  if (!translateSkill.value) {
    toast('没扫描到翻译技能，先去「Agent SKILL」确认 skills/ 目录', 'error')
    return
  }
  const src = prompt.en.trim()
  if (!src) {
    toast('英文提示词是空的，没东西可翻', 'error')
    return
  }
  translating.value = true
  try {
    const res = await api.runSkill(translateSkill.value.id, src)
    // 只填中文框，英文原文一个字不动 —— 生成时用的是英文
    prompt.zh = res.text
    toast(
      `译文已填入中文框（${res.model} · ${res.latencyMs}ms${res.totalTokens ? ` · ${res.totalTokens} tok` : ''}），确认后点保存`,
      'success',
    )
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    translating.value = false
  }
}

/* ---------- 编辑 / 删除 ---------- */

const editor = reactive({ open: false, busy: false, error: '' })

function openEdit() {
  Object.assign(editor, { open: true, busy: false, error: '' })
}

async function submitShot(payload: CreateShotInput) {
  const sid = shot.value?.id
  if (!sid) return
  editor.busy = true
  editor.error = ''
  try {
    shot.value = await api.updateShot(props.projectId, sid, payload)
    editor.open = false
    if (!promptDirty.value) syncPrompt()
    toast('分镜参数已更新', 'success')
  } catch (e) {
    editor.error = e instanceof Error ? e.message : String(e)
  } finally {
    editor.busy = false
  }
}

const removing = reactive({ open: false, busy: false, error: '' })

async function confirmRemove() {
  const sid = shot.value?.id
  if (!sid) return
  removing.busy = true
  removing.error = ''
  try {
    await api.deleteShot(props.projectId, sid)
    location.hash = backHref.value
  } catch (e) {
    removing.error = e instanceof Error ? e.message : String(e)
    removing.busy = false
  }
}
</script>

<template>
  <div>
    <div class="flex flex-wrap items-center gap-x-2.5 gap-y-2">
      <a
        :href="backHref"
        class="inline-flex h-[26px] items-center gap-1 rounded-md border border-line px-2 text-[11.5px] text-fg-body transition hover:bg-soft"
      >
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
          <path d="M15 5l-7 7 7 7" />
        </svg>
        分镜列表
      </a>

      <template v-if="shot">
        <span class="font-mono text-[11px] text-fg-subtle">{{ no }}</span>
        <h1 class="min-w-0 truncate text-[15px] font-semibold tracking-tight text-fg">{{ shot.name }}</h1>
        <span class="shrink-0 rounded border border-line bg-soft px-1.5 py-px font-mono text-[10px] text-fg-muted">
          {{ shot.shotType }}
        </span>
        <span class="shrink-0 text-[11px] text-fg-subtle">
          {{ SHOT_TYPE_META[shot.shotType]?.label ?? '' }}
        </span>
        <span
          class="shrink-0 rounded border px-1.5 py-px text-[10px]"
          :class="primary ? 'border-success/35 bg-success-soft text-success' : 'border-line bg-soft text-fg-muted'"
        >
          {{ primary ? '已出片' : '待生成' }}
        </span>

        <div class="ml-auto flex items-center gap-1.5">
          <button
            type="button"
            class="inline-flex h-[26px] items-center gap-1 rounded-md border border-line px-2 text-[11.5px] text-fg-body transition hover:bg-soft"
            @click="openEdit"
          >
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path d="M4 20h4L20 8l-4-4L4 16v4zM14 6l4 4" />
            </svg>
            编辑
          </button>
          <button
            type="button"
            class="inline-flex h-[26px] items-center gap-1 rounded-md border border-rose-500/25 px-2 text-[11.5px] text-danger transition hover:bg-rose-500/10"
            @click="removing.open = true"
          >
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M5 7h14M10 7V5h4v2M8 7l.7 12h6.6L16 7" />
            </svg>
            删除
          </button>
        </div>
      </template>
    </div>

    <div v-if="loading" class="mt-4 h-40 animate-pulse rounded-xl border border-line bg-panel/50" />

    <div v-else-if="shot" class="mt-4">
      <div class="grid gap-4 md:grid-cols-[1.35fr_1fr]">
        <!-- 主版本预览 + 候选条 -->
        <div class="min-w-0">
          <div class="grid aspect-video place-items-center overflow-hidden rounded-lg border border-line bg-black">
            <video
              v-if="primary"
              :key="primary.id"
              :src="primary.url"
              controls
              preload="metadata"
              playsinline
              class="size-full object-contain"
            />
            <div v-else class="text-center">
              <p class="text-[12px] text-fg-muted">这个分镜还没有候选</p>
              <p class="mt-1 text-[11px] text-fg-subtle">从右侧挑一条视频资源挂进来</p>
            </div>
          </div>

          <div v-if="shot.takes.length" class="mt-2">
            <p class="mb-1.5 text-[10.5px] text-fg-subtle">
              候选 {{ shot.takes.length }} 个，点缩略图切换主版本；× 只移除候选，不删资源文件
            </p>
            <div class="flex gap-2 overflow-x-auto pb-1">
              <div v-for="(t, i) in shot.takes" :key="t.id" class="group/take relative shrink-0">
                <button
                  type="button"
                  class="block h-[52px] w-[88px] overflow-hidden rounded-md border-2 bg-canvas transition"
                  :class="t.isPrimary ? 'border-violet-500' : 'border-line hover:border-line-strong'"
                  :title="`候选 ${i + 1}：${t.resourceName}`"
                  @click="!t.isPrimary && setPrimary(t.id)"
                >
                  <video
                    :src="`${t.url}#t=0.1`"
                    preload="metadata"
                    muted
                    playsinline
                    draggable="false"
                    class="pointer-events-none size-full object-cover"
                  />
                  <span class="absolute bottom-0.5 left-0.5 rounded bg-black/65 px-1 font-mono text-[9px] text-white/85">
                    {{ i + 1 }}{{ t.isPrimary ? ' · 主' : '' }}
                  </span>
                </button>
                <button
                  type="button"
                  class="absolute -right-1 -top-1 grid size-4 place-items-center rounded-full border border-line-strong bg-raised text-fg-body opacity-0 transition hover:bg-rose-600 hover:text-white group-hover/take:opacity-100"
                  aria-label="移除候选"
                  title="移除候选（不影响资源文件）"
                  @click="removeTake(t.id)"
                >
                  <svg width="9" height="9" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">
                    <path d="M6 6l12 12M18 6L6 18" />
                  </svg>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- 参数与添加候选 -->
        <div class="min-w-0">
          <dl class="grid grid-cols-[64px_1fr] gap-x-2 gap-y-2 text-[11.5px]">
            <dt class="text-fg-subtle">类型</dt>
            <dd class="text-fg-body">
              <span class="font-mono">{{ shot.shotType }}</span>
              <span class="ml-1 text-fg-subtle">{{ SHOT_TYPE_META[shot.shotType]?.label ?? '' }}</span>
            </dd>
            <dt class="text-fg-subtle">比例</dt>
            <dd class="font-mono text-fg-body">{{ shot.ratio }}</dd>
            <dt class="text-fg-subtle">计划时长</dt>
            <dd class="font-mono text-fg-body">
              {{ shot.durationSec > 0 ? `${Number(shot.durationSec.toFixed(1))}s` : '—' }}
              <span v-if="primary" class="ml-1 text-fg-subtle">
                （主版本 {{ formatDuration(Math.round(primary.durationSec)) }}）
              </span>
            </dd>
            <dt class="text-fg-subtle">主版本</dt>
            <dd class="text-fg-body">
              <span v-if="primary" :title="primary.resourceName" class="block truncate">{{ primary.resourceName }}</span>
              <span v-else>未选择</span>
            </dd>
            <dt class="text-fg-subtle">种子</dt>
            <dd class="font-mono text-fg-body">{{ primary?.seed ?? '—' }}</dd>
            <dt class="text-fg-subtle">创建</dt>
            <dd class="text-fg-muted">{{ formatRelative(shot.createdAt) }}</dd>
          </dl>

          <div v-if="shot.note" class="mt-2 rounded-lg border border-line bg-canvas/50 px-2.5 py-2">
            <p class="text-[10.5px] text-fg-subtle">备注</p>
            <p class="mt-1 whitespace-pre-wrap break-words text-[11.5px] leading-relaxed text-fg-body">
              {{ shot.note }}
            </p>
          </div>

          <div class="mt-3 rounded-lg border border-violet-500/20 bg-violet-500/[0.05] px-2.5 py-2.5">
            <p class="text-[11.5px] text-fg">添加候选</p>
            <p class="mt-0.5 text-[10.5px] text-fg-subtle">
              从项目已有的视频里挑一条。生成链路要等工作流模块，现在先用编辑器截好的片段。
            </p>

            <template v-if="availableVideos.length">
              <select
                v-model="form.resourceId"
                class="mt-2 h-[30px] w-full rounded-md border border-line bg-canvas/80 px-2 text-[12px] text-fg outline-none focus:border-violet-500/60"
              >
                <option value="">选择视频资源…</option>
                <option v-for="v in availableVideos" :key="v.id" :value="String(v.id)">
                  {{ v.name }}
                </option>
              </select>

              <div class="mt-1.5 flex gap-1.5">
                <input
                  v-model="form.seed"
                  type="text"
                  inputmode="numeric"
                  placeholder="种子（可选）"
                  class="h-[30px] min-w-0 flex-1 rounded-md border border-line bg-canvas/80 px-2 font-mono text-[12px] text-fg outline-none placeholder:font-sans placeholder:text-fg-subtle focus:border-violet-500/60"
                />
                <input
                  v-model="form.note"
                  type="text"
                  maxlength="500"
                  placeholder="备注（可选）"
                  class="h-[30px] min-w-0 flex-[1.4] rounded-md border border-line bg-canvas/80 px-2 text-[12px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
                />
              </div>

              <p v-if="seedError" class="mt-1.5 text-[10.5px] text-danger">{{ seedError }}</p>

              <button
                type="button"
                :disabled="busy || !canAdd"
                class="mt-1.5 h-[30px] w-full rounded-md bg-violet-600 text-[12px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
                @click="addTake"
              >
                {{ busy ? '处理中…' : '添加为候选' }}
              </button>
            </template>

            <p v-else-if="videos.length" class="mt-2 text-[11px] text-fg-muted">
              项目里的视频都已经挂成这个分镜的候选了。
            </p>
            <a
              v-else
              :href="`#/p/${projectId}/resources`"
              class="mt-2 inline-flex h-[28px] items-center rounded-md border border-line px-2.5 text-[11.5px] text-fg-body transition hover:bg-soft"
            >
              先去资源里上传视频
            </a>
          </div>
        </div>
      </div>

      <!-- 提示词：T2VA 才有，英文原文与中文翻译左右对照 -->
      <section v-if="showPrompt" class="mt-4 overflow-hidden rounded-xl border border-line bg-panel/50">
        <div class="flex flex-wrap items-center gap-2 border-b border-line px-3.5 py-2.5">
          <h2 class="text-[12.5px] font-medium text-fg">提示词</h2>
          <p class="min-w-0 text-[10.5px] text-fg-subtle">
            左边是直接喂模型的英文原文，右边只是给你读的翻译；两者不会互相改写。
          </p>
          <div class="ml-auto flex items-center gap-1.5">
            <button
              type="button"
              :disabled="translating || !prompt.en.trim()"
              :title="translateSkill ? `用技能「${translateSkill.title}」翻译` : '没扫描到翻译技能'"
              class="inline-flex h-[26px] items-center gap-1 rounded-md border border-violet-500/35 bg-violet-500/[0.08] px-2 text-[11.5px] text-brand transition hover:bg-violet-500/[0.16] disabled:cursor-not-allowed disabled:opacity-40"
              @click="translatePrompt"
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <path d="M4 5h10M9 3v2c0 4-2 7-5 9" />
                <path d="M6 9c1.5 2.5 3.5 4 6 5" />
                <path d="M13 20l4-9 4 9M14.5 17h5" />
              </svg>
              {{ translating ? '翻译中…' : '译成中文' }}
            </button>
            <button
              type="button"
              :disabled="!promptDirty"
              class="h-[26px] rounded-md border border-line px-2 text-[11.5px] text-fg-body transition hover:bg-soft disabled:cursor-not-allowed disabled:opacity-40"
              @click="syncPrompt"
            >
              还原
            </button>
            <button
              type="button"
              :disabled="busy || !promptDirty"
              class="h-[26px] rounded-md bg-violet-600 px-2.5 text-[11.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
              @click="savePrompt"
            >
              {{ busy ? '保存中…' : '保存' }}
            </button>
          </div>
        </div>

        <div class="grid gap-3 px-3.5 py-3 md:grid-cols-2">
          <label class="block min-w-0">
            <span class="flex items-baseline gap-1.5 text-[10.5px] text-fg-subtle">
              英文原始提示词
              <span class="font-mono text-[10px] text-fg-faint">{{ prompt.en.length }}/4000</span>
            </span>
            <textarea
              v-model="prompt.en"
              spellcheck="false"
              maxlength="4000"
              placeholder="The camera slowly pushes in on a rain-soaked alley at night..."
              class="mt-1.5 h-[260px] w-full resize-y rounded-lg border border-line bg-canvas/80 px-2.5 py-2 font-mono text-[12px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </label>

          <label class="block min-w-0">
            <span class="flex items-baseline gap-1.5 text-[10.5px] text-fg-subtle">
              中文翻译
              <span class="font-mono text-[10px] text-fg-faint">{{ prompt.zh.length }}/4000</span>
            </span>
            <textarea
              v-model="prompt.zh"
              maxlength="4000"
              placeholder="镜头缓慢推近，雨夜的小巷……"
              class="mt-1.5 h-[260px] w-full resize-y rounded-lg border border-line bg-canvas/80 px-2.5 py-2 text-[12px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </label>
        </div>
      </section>

      <!-- 上一镜 / 下一镜 -->
      <div class="mt-4 flex items-center gap-2">
        <a
          v-if="prevShot"
          :href="`#/p/${projectId}/shots/${prevShot.id}`"
          class="inline-flex min-w-0 items-center gap-1.5 rounded-lg border border-line bg-raised/40 px-2.5 py-1.5 text-[11.5px] text-fg-body transition hover:bg-raised"
        >
          <span class="text-fg-subtle">上一镜</span>
          <span class="truncate">{{ prevShot.name }}</span>
        </a>
        <a
          v-if="nextShot"
          :href="`#/p/${projectId}/shots/${nextShot.id}`"
          class="ml-auto inline-flex min-w-0 items-center gap-1.5 rounded-lg border border-line bg-raised/40 px-2.5 py-1.5 text-[11.5px] text-fg-body transition hover:bg-raised"
        >
          <span class="truncate">{{ nextShot.name }}</span>
          <span class="text-fg-subtle">下一镜</span>
        </a>
      </div>
    </div>

    <ShotDialog
      :open="editor.open"
      mode="edit"
      :shot="shot"
      :default-ratio="defaultRatio"
      :submitting="editor.busy"
      :error="editor.error"
      @close="editor.open = false"
      @submit="submitShot"
    />

    <ConfirmDialog
      :open="removing.open"
      title="删除分镜"
      :message="`「${shot?.name ?? ''}」及其 ${shot?.takes.length ?? 0} 条候选记录会被删除；视频文件仍保留在资源里。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
