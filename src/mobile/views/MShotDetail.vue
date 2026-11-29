<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../lib/api'
import { formatDuration, formatRelative } from '../../lib/format'
import { RATIOS, SHOT_TYPES, SHOT_TYPE_META, type CreateShotInput, type Ratio, type Resource, type Shot, type ShotType, type Skill } from '../../lib/types'
import MActionSheet from '../components/MActionSheet.vue'
import MConfirm from '../components/MConfirm.vue'
import MSheet from '../components/MSheet.vue'

const props = defineProps<{ projectId: number; shotId: number; defaultRatio: Ratio }>()

const shots = ref<Shot[]>([])
const shot = ref<Shot | null>(null)
const videos = ref<Resource[]>([])
const loading = ref(true)
const error = ref('')
const notice = ref('')
const busy = ref(false)

const backHref = computed(() => `#/m/p/${props.projectId}/shots`)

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
  error.value = ''
  try {
    const [list, resources] = await Promise.all([
      api.listShots(props.projectId),
      api.listResources(props.projectId),
    ])
    shots.value = list
    shot.value = list.find((s) => s.id === props.shotId) ?? null
    videos.value = resources.filter((r) => r.kind === 'video')
    if (!shot.value) error.value = '这个分镜不存在或已被删除'
    syncPrompt()
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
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
const primary = computed(() => shot.value?.takes.find((t) => t.isPrimary) ?? null)
const showPrompt = computed(() => shot.value?.shotType === 'T2VA')

const index = computed(() => shots.value.findIndex((s) => s.id === props.shotId))
const prevShot = computed(() => (index.value > 0 ? shots.value[index.value - 1] : null))
const nextShot = computed(() =>
  index.value >= 0 && index.value < shots.value.length - 1 ? shots.value[index.value + 1] : null,
)

async function run(action: () => Promise<Shot>, okText: string) {
  busy.value = true
  error.value = ''
  try {
    shot.value = await action()
    if (!promptDirty.value) syncPrompt()
    notice.value = okText
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

/* ---------- 候选 ---------- */

const takeForm = reactive({ resourceId: '', seed: '', note: '' })

const seedError = computed(() =>
  takeForm.seed.trim() && !/^\d+$/.test(takeForm.seed.trim()) ? '种子只能是非负整数' : '',
)
const canAdd = computed(() => !!takeForm.resourceId && !seedError.value)

const availableVideos = computed(() => {
  const used = new Set(shot.value?.takes.map((t) => t.resourceId) ?? [])
  return videos.value.filter((v) => !used.has(v.id))
})

function addTake() {
  if (!canAdd.value || !shot.value) return
  const sid = shot.value.id
  const payload = {
    resourceId: Number(takeForm.resourceId),
    seed: takeForm.seed.trim() ? Number(takeForm.seed.trim()) : null,
    note: takeForm.note.trim(),
  }
  void run(async () => {
    const updated = await api.addShotTake(props.projectId, sid, payload)
    takeForm.resourceId = ''
    takeForm.seed = ''
    takeForm.note = ''
    return updated
  }, '已添加候选')
}

function setPrimary(takeId: number) {
  const sid = shot.value?.id
  if (!sid) return
  void run(() => api.setPrimaryTake(props.projectId, sid, takeId), '已切换主版本')
}

const removingTake = reactive({ open: false, takeId: 0, name: '' })

function askRemoveTake(takeId: number, name: string) {
  Object.assign(removingTake, { open: true, takeId, name })
}

async function confirmRemoveTake() {
  const sid = shot.value?.id
  removingTake.open = false
  if (!sid || !removingTake.takeId) return
  await run(() => api.deleteShotTake(props.projectId, sid, removingTake.takeId), '已移除候选（资源文件保留）')
}

/* ---------- 提示词 ---------- */

async function savePrompt() {
  const sid = shot.value?.id
  if (!sid) return
  await run(
    () => api.updateShot(props.projectId, sid, { promptEn: prompt.en, promptZh: prompt.zh }),
    '提示词已保存',
  )
}

/* ---------- 技能翻译 ---------- */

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
    notice.value = '没扫描到翻译技能，先去「Agent SKILL」确认 skills/ 目录'
    return
  }
  const src = prompt.en.trim()
  if (!src) {
    notice.value = '英文提示词是空的'
    return
  }
  translating.value = true
  try {
    const res = await api.runSkill(translateSkill.value.id, src)
    prompt.zh = res.text
    notice.value = '译文已填入中文框，确认后点保存'
  } catch (e) {
    notice.value = e instanceof Error ? e.message : String(e)
  } finally {
    translating.value = false
  }
}

/* ---------- 编辑 / 删除 ---------- */

const form = reactive({
  open: false,
  name: '',
  shotType: 'T2VA' as ShotType,
  ratio: '16:9' as Ratio,
  duration: '',
  note: '',
  busy: false,
  error: '',
})

function openEdit() {
  const s = shot.value
  if (!s) return
  Object.assign(form, {
    open: true,
    name: s.name,
    shotType: (SHOT_TYPES as readonly string[]).includes(s.shotType) ? s.shotType : 'T2VA',
    ratio: (RATIOS as readonly string[]).includes(s.ratio) ? s.ratio : props.defaultRatio,
    duration: s.durationSec > 0 ? String(Number(s.durationSec.toFixed(2))) : '',
    note: s.note,
    busy: false,
    error: '',
  })
}

async function submitEdit() {
  const sid = shot.value?.id
  if (!sid) return
  const name = form.name.trim()
  if (!name) {
    form.error = '分镜名称不能为空'
    return
  }
  if (name.length > 80) {
    form.error = '分镜名称不能超过 80 字'
    return
  }
  let sec = 0
  if (form.duration.trim()) {
    const v = Number(form.duration)
    if (!Number.isFinite(v) || v < 0 || v > 600) {
      form.error = '计划时长只接受 0 ~ 600 秒'
      return
    }
    sec = v
  }

  form.busy = true
  form.error = ''
  const payload: CreateShotInput = {
    name,
    shotType: form.shotType,
    ratio: form.ratio,
    durationSec: sec,
    note: form.note.trim(),
  }
  try {
    shot.value = await api.updateShot(props.projectId, sid, payload)
    form.open = false
    if (!promptDirty.value) syncPrompt()
    notice.value = '分镜参数已更新'
  } catch (e) {
    form.error = e instanceof Error ? e.message : String(e)
  } finally {
    form.busy = false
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

const headerMenu = reactive({ open: false })
const headerActions = [
  { key: 'edit', label: '编辑分镜', hint: '名称、类型、比例、计划时长、备注' },
  { key: 'remove', label: '删除分镜', hint: '候选记录一并删除，视频文件保留在资源里', danger: true },
]

function pickHeader(key: string) {
  headerMenu.open = false
  if (key === 'edit') openEdit()
  if (key === 'remove') removing.open = true
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex items-center gap-1">
      <a
        :href="backHref"
        class="-ml-1 flex h-9 items-center gap-1 rounded-full pl-1 pr-2.5 text-[12.5px] text-fg-body active:bg-soft"
      >
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
          <path d="M15 5l-7 7 7 7" />
        </svg>
        分镜列表
      </a>
      <div class="min-w-0 flex-1">
        <p class="truncate text-[13.5px] font-medium text-fg">{{ shot?.name ?? '…' }}</p>
        <p class="text-[10.5px] text-fg-subtle">
          <span class="font-mono">{{ no }}</span>
          <template v-if="shot"> · {{ shot.shotType }} · {{ SHOT_TYPE_META[shot.shotType]?.label }}</template>
        </p>
      </div>
      <button
        type="button"
        class="grid size-9 shrink-0 place-items-center rounded-full text-fg-muted active:bg-soft"
        aria-label="分镜操作"
        @click="headerMenu.open = true"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor">
          <circle cx="5" cy="12" r="1.7" />
          <circle cx="12" cy="12" r="1.7" />
          <circle cx="19" cy="12" r="1.7" />
        </svg>
      </button>
    </div>

    <p v-if="error" class="rounded-xl border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2.5 text-[12px] text-danger">
      {{ error }}
      <button type="button" class="ml-2 underline underline-offset-2" @click="load">重试</button>
    </p>
    <p v-else-if="notice" class="rounded-xl border border-emerald-500/25 bg-emerald-500/[0.06] px-3 py-2.5 text-[12px] text-success">
      {{ notice }}
    </p>

    <div v-if="loading" class="h-44 animate-pulse rounded-2xl border border-line bg-panel/50" />

    <template v-else-if="shot">
      <!-- 主版本 -->
      <div class="overflow-hidden rounded-2xl border border-line bg-black">
        <video
          v-if="primary"
          :key="primary.id"
          :src="primary.url"
          controls
          preload="metadata"
          playsinline
          class="max-h-[52vh] w-full bg-black object-contain"
        />
        <div v-else class="grid aspect-video place-content-center justify-items-center gap-1 px-6 text-center">
          <p class="text-[12.5px] text-fg-muted">这个分镜还没有候选</p>
          <p class="text-[11px] text-fg-subtle">从下方挑一条视频资源挂进来</p>
        </div>
      </div>

      <div v-if="shot.takes.length" class="flex flex-col gap-1.5">
        <p class="text-[10.5px] text-fg-subtle">
          候选 {{ shot.takes.length }} 个，点缩略图切换主版本；× 只移除候选，不删资源文件
        </p>
        <div class="-mx-1 flex gap-2 overflow-x-auto px-1 pb-1">
          <div v-for="(t, i) in shot.takes" :key="t.id" class="relative shrink-0">
            <button
              type="button"
              class="block h-[56px] w-[92px] overflow-hidden rounded-lg border-2 bg-canvas"
              :class="t.isPrimary ? 'border-violet-500' : 'border-line'"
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
              <span class="absolute bottom-1 left-1 rounded bg-black/65 px-1 font-mono text-[9px] text-white/85">
                {{ i + 1 }}{{ t.isPrimary ? ' · 主' : '' }}
              </span>
            </button>
            <button
              type="button"
              class="absolute -right-1.5 -top-1.5 grid size-6 place-items-center rounded-full border border-line-strong bg-raised text-fg-body active:bg-rose-600 active:text-white"
              aria-label="移除候选"
              @click="askRemoveTake(t.id, t.resourceName)"
            >
              <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">
                <path d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
          </div>
        </div>
      </div>

      <!-- 参数 -->
      <dl class="grid grid-cols-[76px_1fr] gap-x-2 gap-y-2.5 rounded-2xl border border-line bg-panel/60 px-3.5 py-3 text-[12px]">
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
          <span v-if="primary" class="ml-1 text-fg-subtle">（主版本 {{ formatDuration(Math.round(primary.durationSec)) }}）</span>
        </dd>
        <dt class="text-fg-subtle">主版本</dt>
        <dd class="min-w-0 text-fg-body">
          <span v-if="primary" class="block truncate">{{ primary.resourceName }}</span>
          <span v-else>未选择</span>
        </dd>
        <dt class="text-fg-subtle">种子</dt>
        <dd class="font-mono text-fg-body">{{ primary?.seed ?? '—' }}</dd>
        <dt class="text-fg-subtle">创建</dt>
        <dd class="text-fg-muted">{{ formatRelative(shot.createdAt) }}</dd>
      </dl>

      <div v-if="shot.note" class="rounded-2xl border border-line bg-canvas/50 px-3.5 py-3">
        <p class="text-[10.5px] text-fg-subtle">备注</p>
        <p class="mt-1 whitespace-pre-wrap break-words text-[12.5px] leading-relaxed text-fg-body">{{ shot.note }}</p>
      </div>

      <!-- 添加候选 -->
      <div class="rounded-2xl border border-violet-500/20 bg-violet-500/[0.05] px-3.5 py-3">
        <p class="text-[13px] text-fg">添加候选</p>
        <p class="mt-0.5 text-[11px] leading-relaxed text-fg-subtle">
          从项目已有的视频里挑一条；生成链路要等工作流模块，现在先用编辑器截好的片段
        </p>

        <template v-if="availableVideos.length">
          <select
            v-model="takeForm.resourceId"
            class="mt-2.5 h-11 w-full rounded-xl border border-line bg-canvas px-2.5 text-[15px] text-fg outline-none focus:border-violet-500/60"
          >
            <option value="">选择视频资源…</option>
            <option v-for="v in availableVideos" :key="v.id" :value="String(v.id)">{{ v.name }}</option>
          </select>

          <div class="mt-2 flex gap-2">
            <input
              v-model="takeForm.seed"
              type="text"
              inputmode="numeric"
              placeholder="种子（可选）"
              class="h-11 min-w-0 flex-1 rounded-xl border border-line bg-canvas px-2.5 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
            <input
              v-model="takeForm.note"
              type="text"
              maxlength="500"
              placeholder="备注（可选）"
              class="h-11 min-w-0 flex-[1.3] rounded-xl border border-line bg-canvas px-2.5 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </div>

          <p v-if="seedError" class="mt-1.5 text-[11px] text-danger">{{ seedError }}</p>

          <button
            type="button"
            :disabled="busy || !canAdd"
            class="mt-2.5 h-11 w-full rounded-xl bg-violet-600 text-[14px] font-medium text-white active:bg-violet-500 disabled:bg-raised disabled:text-fg-subtle"
            @click="addTake"
          >
            {{ busy ? '处理中…' : '添加为候选' }}
          </button>
        </template>

        <p v-else-if="videos.length" class="mt-2 text-[11.5px] text-fg-muted">
          项目里的视频都已经挂成这个分镜的候选了。
        </p>
        <a
          v-else
          :href="`#/m/p/${projectId}/resources`"
          class="mt-2 inline-flex h-10 items-center rounded-xl border border-line px-3 text-[12.5px] text-fg-body active:bg-soft"
        >
          先去资源里上传视频
        </a>
      </div>

      <!-- 提示词（仅 T2VA） -->
      <section v-if="showPrompt" class="overflow-hidden rounded-2xl border border-line bg-panel/50">
        <div class="flex items-center gap-2 border-b border-line px-3.5 py-2.5">
          <h2 class="text-[13px] font-medium text-fg">提示词</h2>
          <div class="ml-auto flex gap-1.5">
            <button
              type="button"
              :disabled="translating || !prompt.en.trim()"
              class="h-8 rounded-lg border border-violet-500/35 bg-violet-500/[0.08] px-2.5 text-[12px] text-brand active:bg-violet-500/[0.16] disabled:opacity-40"
              @click="translatePrompt"
            >
              {{ translating ? '翻译中…' : '译成中文' }}
            </button>
            <button
              type="button"
              :disabled="!promptDirty"
              class="h-8 rounded-lg border border-line px-2.5 text-[12px] text-fg-body active:bg-soft disabled:opacity-40"
              @click="syncPrompt"
            >
              还原
            </button>
            <button
              type="button"
              :disabled="busy || !promptDirty"
              class="h-8 rounded-lg bg-violet-600 px-3 text-[12px] font-medium text-white active:bg-violet-500 disabled:bg-raised disabled:text-fg-subtle"
              @click="savePrompt"
            >
              {{ busy ? '保存中…' : '保存' }}
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-3 px-3.5 py-3">
          <label class="block">
            <span class="flex items-baseline gap-1.5 text-[11px] text-fg-subtle">
              英文原始提示词（直接喂模型）
              <span class="ml-auto font-mono text-[10px] text-fg-faint">{{ prompt.en.length }}/4000</span>
            </span>
            <textarea
              v-model="prompt.en"
              spellcheck="false"
              maxlength="4000"
              placeholder="The camera slowly pushes in on a rain-soaked alley at night..."
              class="mt-1.5 h-40 w-full resize-y rounded-xl border border-line bg-canvas/80 px-2.5 py-2 text-[13px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </label>

          <label class="block">
            <span class="flex items-baseline gap-1.5 text-[11px] text-fg-subtle">
              中文翻译（只给界面读）
              <span class="ml-auto font-mono text-[10px] text-fg-faint">{{ prompt.zh.length }}/4000</span>
            </span>
            <textarea
              v-model="prompt.zh"
              maxlength="4000"
              placeholder="镜头缓慢推近，雨夜的小巷……"
              class="mt-1.5 h-32 w-full resize-y rounded-xl border border-line bg-canvas/80 px-2.5 py-2 text-[13px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </label>
          <p class="text-[10.5px] leading-relaxed text-fg-subtle">两者不会互相改写，保存时一起提交。</p>
        </div>
      </section>

      <!-- 上一镜 / 下一镜 -->
      <div class="flex items-center gap-2 pb-1">
        <a
          v-if="prevShot"
          :href="`#/m/p/${projectId}/shots/${prevShot.id}`"
          class="flex h-11 min-w-0 flex-1 items-center gap-1.5 rounded-xl border border-line bg-raised/40 px-3 text-[12.5px] text-fg-body active:bg-raised"
        >
          <span class="shrink-0 text-fg-subtle">上一镜</span>
          <span class="truncate">{{ prevShot.name }}</span>
        </a>
        <a
          v-if="nextShot"
          :href="`#/m/p/${projectId}/shots/${nextShot.id}`"
          class="flex h-11 min-w-0 flex-1 items-center justify-end gap-1.5 rounded-xl border border-line bg-raised/40 px-3 text-[12.5px] text-fg-body active:bg-raised"
        >
          <span class="truncate">{{ nextShot.name }}</span>
          <span class="shrink-0 text-fg-subtle">下一镜</span>
        </a>
      </div>
    </template>

    <MActionSheet
      :open="headerMenu.open"
      :title="shot?.name"
      :actions="headerActions"
      @close="headerMenu.open = false"
      @pick="pickHeader"
    />

    <!-- 编辑分镜 -->
    <MSheet :open="form.open" title="编辑分镜" @close="form.open = false">
      <div class="flex flex-col gap-4">
        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">名称 <i class="text-brand">*</i></span>
          <input
            v-model="form.name"
            maxlength="80"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none focus:border-violet-500/60"
          />
        </label>

        <div>
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">分镜类型</span>
          <div class="flex gap-1 rounded-xl border border-line bg-canvas p-1">
            <button
              v-for="t in SHOT_TYPES"
              :key="t"
              type="button"
              class="h-9 flex-1 rounded-lg text-[12px] transition"
              :class="form.shotType === t ? 'bg-raised text-fg' : 'text-fg-subtle'"
              @click="form.shotType = t"
            >
              {{ t }}
            </button>
          </div>
          <p class="mt-1.5 text-[11px] leading-relaxed text-fg-subtle">{{ SHOT_TYPE_META[form.shotType].hint }}</p>
        </div>

        <div>
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">画面比例</span>
          <div class="flex gap-1 rounded-xl border border-line bg-canvas p-1">
            <button
              v-for="r in RATIOS"
              :key="r"
              type="button"
              class="h-9 flex-1 rounded-lg text-[12.5px] transition"
              :class="form.ratio === r ? 'bg-raised text-fg' : 'text-fg-subtle'"
              @click="form.ratio = r"
            >
              {{ r }}
            </button>
          </div>
        </div>

        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">计划时长（秒）</span>
          <input
            v-model="form.duration"
            type="number"
            inputmode="decimal"
            min="0"
            max="600"
            step="0.1"
            placeholder="留空表示不限"
            class="h-11 w-full rounded-xl border border-line bg-canvas px-3 text-[16px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
          />
        </label>

        <label class="block">
          <span class="mb-1.5 block text-[12.5px] text-fg-muted">备注</span>
          <textarea
            v-model="form.note"
            rows="3"
            maxlength="500"
            class="w-full resize-y rounded-xl border border-line bg-canvas px-3 py-2.5 text-[16px] leading-relaxed text-fg outline-none focus:border-violet-500/60"
          />
        </label>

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
            @click="submitEdit"
          >
            {{ form.busy ? '保存中…' : '保存' }}
          </button>
        </div>
      </template>
    </MSheet>

    <MConfirm
      :open="removingTake.open"
      title="移除候选"
      :message="`把「${removingTake.name}」从这个分镜的候选里移除；视频文件仍保留在资源里。`"
      confirm-text="移除"
      danger
      :busy="busy"
      @close="removingTake.open = false"
      @confirm="confirmRemoveTake"
    />

    <MConfirm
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
