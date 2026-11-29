<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../lib/api'
import { formatRelative } from '../../lib/format'
import { RATIOS, SHOT_TYPES, SHOT_TYPE_META, type CreateShotInput, type Ratio, type Shot, type ShotType, type Skill } from '../../lib/types'
import MActionSheet from '../components/MActionSheet.vue'
import MConfirm from '../components/MConfirm.vue'
import MSheet from '../components/MSheet.vue'

const props = defineProps<{ projectId: number; shotId: number; defaultRatio: Ratio }>()

const shots = ref<Shot[]>([])
const shot = ref<Shot | null>(null)
const loading = ref(true)
const error = ref('')
const notice = ref('')

const backHref = computed(() => `#/m/p/${props.projectId}/shots`)

/* 提示词草稿：原文 / 译文都自动保存，别让手机上还得找保存按钮 */
const draft = reactive({ en: '', zh: '' })
const saved = reactive({ en: '', zh: '' })

type SaveState = 'clean' | 'pending' | 'saving' | 'saved' | 'error'
const saveState = ref<SaveState>('clean')
const savedAt = ref('')

function adoptSaved(s: Shot | null) {
  saved.en = s?.promptEn ?? ''
  saved.zh = s?.promptZh ?? ''
  draft.en = saved.en
  draft.zh = saved.zh
  saveState.value = 'clean'
}

const promptDirty = computed(() => draft.en !== saved.en || draft.zh !== saved.zh)

let saveTimer: ReturnType<typeof setTimeout> | null = null

function clearTimer() {
  if (saveTimer) {
    clearTimeout(saveTimer)
    saveTimer = null
  }
}

function scheduleSave() {
  clearTimer()
  saveState.value = 'pending'
  saveTimer = setTimeout(() => {
    saveTimer = null
    void savePrompt()
  }, 800)
}

watch(
  () => [draft.en, draft.zh],
  () => {
    if (!shot.value) return
    if (!promptDirty.value) {
      saveState.value = 'clean'
      return
    }
    scheduleSave()
  },
)

/** 英文美化：句号后跟空白才切，1.5s / f2.8 这类小数点不会被拆开 */
const beautified = computed(() => {
  const raw = draft.en.trim()
  if (!raw) return []
  return raw
    .split(/(?<=\.)\s+/)
    .map((line) => line.replace(/\s*\n\s*/g, ' ').trim())
    .filter(Boolean)
})

const beautifiedText = computed(() => beautified.value.join('\n'))

async function load() {
  loading.value = true
  error.value = ''
  try {
    const list = await api.listShots(props.projectId)
    shots.value = list
    shot.value = list.find((s) => s.id === props.shotId) ?? null
    if (!shot.value) error.value = '这个分镜不存在或已被删除'
    adoptSaved(shot.value)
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
watch(
  () => props.shotId,
  async () => {
    clearTimer()
    await savePrompt()
    await load()
  },
)

const no = computed(() => (shot.value ? `SH${String(shot.value.position).padStart(2, '0')}` : ''))
const showPrompt = computed(() => shot.value?.shotType === 'T2VA')
const resourcesHref = computed(() => `#/m/p/${props.projectId}/resources`)

const index = computed(() => shots.value.findIndex((s) => s.id === props.shotId))
const prevShot = computed(() => (index.value > 0 ? shots.value[index.value - 1] : null))
const nextShot = computed(() =>
  index.value >= 0 && index.value < shots.value.length - 1 ? shots.value[index.value + 1] : null,
)

/* ---------- 提示词落库 ---------- */

async function savePrompt() {
  const cur = shot.value
  if (!cur || !promptDirty.value) return
  clearTimer()
  const payload = { promptEn: draft.en, promptZh: draft.zh }
  saveState.value = 'saving'
  try {
    const updated = await api.updateShot(props.projectId, cur.id, payload)
    shot.value = updated
    saved.en = updated.promptEn
    saved.zh = updated.promptZh
    // 保存期间又改了：以新输入为准，接着等下一轮
    if (draft.en === payload.promptEn && draft.zh === payload.promptZh) {
      draft.en = saved.en
      draft.zh = saved.zh
      savedAt.value = new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
      saveState.value = 'saved'
    } else {
      scheduleSave()
    }
  } catch (e) {
    saveState.value = 'error'
    error.value = e instanceof Error ? e.message : String(e)
  }
}

onBeforeUnmount(() => {
  clearTimer()
  void savePrompt()
})

async function copyBeautified() {
  if (!beautifiedText.value) return
  try {
    await navigator.clipboard.writeText(beautifiedText.value)
    notice.value = '美化后的英文已复制'
  } catch {
    notice.value = '这个浏览器不让写剪贴板'
  }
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
  const src = beautifiedText.value
  if (!src) {
    notice.value = '英文提示词是空的，没东西可翻'
    return
  }
  translating.value = true
  try {
    const res = await api.runSkill(translateSkill.value.id, src)
    draft.zh = res.text
    // 译文直接落库，手机上不用再找保存按钮
    await savePrompt()
    notice.value = `译文已保存（${res.model} · ${res.latencyMs}ms）`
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
  clearTimer()
  try {
    await savePrompt()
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
  { key: 'remove', label: '删除分镜', hint: '提示词资源一并清掉，视频文件保留在资源里', danger: true },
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
        </dd>
        <dt class="text-fg-subtle">创建</dt>
        <dd class="text-fg-muted">{{ formatRelative(shot.createdAt) }}</dd>
        <template v-if="showPrompt">
          <dt class="text-fg-subtle">提示词</dt>
          <dd class="min-w-0">
            <a v-if="shot.promptResourceId" :href="resourcesHref" class="text-brand">已存为文本资源</a>
            <a v-else :href="resourcesHref" class="text-fg-subtle">还没同步</a>
          </dd>
        </template>
      </dl>

      <p v-if="!showPrompt" class="rounded-2xl border border-line bg-panel/40 px-3.5 py-2.5 text-[11.5px] leading-relaxed text-fg-subtle">
        这个类型不在详情页挂候选；成片片段统一在
        <a :href="resourcesHref" class="text-brand">资源</a> 里管理。
      </p>

      <div v-if="shot.note" class="rounded-2xl border border-line bg-canvas/50 px-3.5 py-3">
        <p class="text-[10.5px] text-fg-subtle">备注</p>
        <p class="mt-1 whitespace-pre-wrap break-words text-[12.5px] leading-relaxed text-fg-body">{{ shot.note }}</p>
      </div>

      <!-- 提示词（仅 T2VA）：原文 → 美化 → 译文 -->
      <section v-if="showPrompt" class="overflow-hidden rounded-2xl border border-line bg-panel/50">
        <div class="flex flex-wrap items-center gap-2 border-b border-line px-3.5 py-2.5">
          <h2 class="text-[13px] font-medium text-fg">提示词</h2>
          <span class="font-mono text-[10px] text-fg-faint">
            <template v-if="saveState === 'saving'">保存中…</template>
            <template v-else-if="saveState === 'pending'">待保存…</template>
            <template v-else-if="saveState === 'saved'">已保存{{ savedAt ? ` · ${savedAt}` : '' }}</template>
            <template v-else-if="saveState === 'error'">保存失败</template>
          </span>
          <button
            v-if="saveState === 'error'"
            type="button"
            class="text-[11px] text-danger underline"
            @click="savePrompt"
          >
            重试
          </button>
          <button
            type="button"
            :disabled="translating || !beautified.length"
            class="ml-auto h-8 rounded-lg border border-violet-500/35 bg-violet-500/[0.08] px-2.5 text-[12px] text-brand active:bg-violet-500/[0.16] disabled:opacity-40"
            @click="translatePrompt"
          >
            {{ translating ? '翻译中…' : '译成中文' }}
          </button>
        </div>

        <div class="flex flex-col gap-3 px-3.5 py-3">
          <label class="block">
            <span class="flex items-baseline gap-1.5 text-[11px] text-fg-subtle">
              英文原始提示词
              <span class="text-fg-faint">· 直接喂模型</span>
              <span class="ml-auto font-mono text-[10px] text-fg-faint">{{ draft.en.length }}/4000</span>
            </span>
            <textarea
              v-model="draft.en"
              spellcheck="false"
              maxlength="4000"
              placeholder="The camera slowly pushes in on a rain-soaked alley at night. Neon signs flicker above puddles."
              class="mt-1.5 h-40 w-full resize-y rounded-xl border border-line bg-canvas/80 px-2.5 py-2 text-[13px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </label>

          <div class="block">
            <div class="flex items-baseline gap-1.5 text-[11px] text-fg-subtle">
              <span>英文提示词美化</span>
              <span class="text-fg-faint">· 按 . 切句</span>
              <span class="ml-auto font-mono text-[10px] text-fg-faint">{{ beautified.length }} 句</span>
              <button
                type="button"
                :disabled="!beautified.length"
                class="text-[10.5px] text-brand disabled:opacity-40"
                @click="copyBeautified"
              >
                复制
              </button>
            </div>
            <div class="mt-1.5 max-h-[240px] overflow-y-auto rounded-xl border border-line bg-canvas/60 px-2.5 py-2">
              <ol v-if="beautified.length" class="space-y-1.5">
                <li v-for="(line, i) in beautified" :key="i" class="flex gap-2">
                  <span class="w-4 shrink-0 select-none text-right font-mono text-[10px] leading-[19px] text-fg-faint">
                    {{ i + 1 }}
                  </span>
                  <span class="min-w-0 break-words font-mono text-[12.5px] leading-relaxed text-fg-body">{{ line }}</span>
                </li>
              </ol>
              <p v-else class="py-1.5 text-[11.5px] text-fg-subtle">上面填了英文原文，这里会按句号自动断行。</p>
            </div>
          </div>

          <label class="block">
            <span class="flex items-baseline gap-1.5 text-[11px] text-fg-subtle">
              中文翻译
              <span class="text-fg-faint">· 译自上面 {{ beautified.length }} 句</span>
              <span class="ml-auto font-mono text-[10px] text-fg-faint">{{ draft.zh.length }}/4000</span>
            </span>
            <textarea
              v-model="draft.zh"
              maxlength="4000"
              placeholder="镜头缓慢推近，雨夜的小巷……"
              class="mt-1.5 h-32 w-full resize-y rounded-xl border border-line bg-canvas/80 px-2.5 py-2 text-[13px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
            />
          </label>
          <p class="text-[10.5px] leading-relaxed text-fg-subtle">原文和译文都会自动保存，提示词同时镜像成项目里的一条文本资源。</p>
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
      :open="removing.open"
      title="删除分镜"
      :message="`「${shot?.name ?? ''}」会被删除，它同步出来的提示词资源也一并清掉；视频文件仍保留在资源里。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
