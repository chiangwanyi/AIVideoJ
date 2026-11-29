<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import BilingualPromptTable from '../components/BilingualPromptTable.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ShotDialog from '../components/ShotDialog.vue'
import { api } from '../lib/api'
import { formatRelative } from '../lib/format'
import { toast } from '../lib/toast'
import { SHOT_TYPE_META, type CreateShotInput, type Ratio, type Shot, type Skill } from '../lib/types'

/**
 * 分镜详情页（独立路由 #/p/<pid>/shots/<sid>）。
 *
 * 这一版只留「参数 + 提示词」：候选（Take）已经从详情页撤掉 —— T2VA 本来就没有候选，
 * 另外两种类型的成片片段统一在「资源」里管，详情页再挂一遍候选只会让页面变成缩略图墙。
 *
 * 提示词是这一页的主角，分两个 Tab：
 *   Tab1「英文原文」：可编辑的 textarea，直接喂模型的那份；
 *   Tab2「中英对照」：不复用 textarea，自己画一个「一句一行、左英右中」的对照表，
 *     英文按句号切句美化，中文逐句对齐，整张表放在同一个滚动容器里 —— 两侧天然同步滚动，
 *     不需要靠两个独立 scroller 互相追 scrollTop（那种做法一定会抖）。
 *     中文每句都可用 contenteditable 直接改，改完写回 draft.zh 的对应行。
 * 原文与译文都自动落库，后端同时把提示词镜像成项目里的一条文本资源。
 */
const props = defineProps<{ projectId: number; shotId: number; defaultRatio: Ratio }>()

const shots = ref<Shot[]>([])
const shot = ref<Shot | null>(null)
const loading = ref(true)

const backHref = computed(() => `#/p/${props.projectId}/shots`)
const resourcesHref = computed(() => `#/p/${props.projectId}/resources`)

const no = computed(() => (shot.value ? `SH${String(shot.value.position).padStart(2, '0')}` : ''))

/* ---------- 提示词草稿与自动保存 ---------- */

const draft = reactive({ en: '', zh: '' })
const saved = reactive({ en: '', zh: '' })

type SaveState = 'clean' | 'pending' | 'saving' | 'saved' | 'error'
const saveState = ref<SaveState>('clean')
const savedAt = ref('')

/** 用服务端数据重置草稿；只有在没有未保存改动时才会被调用 */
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

/** 输入停下来 700ms 再落库，避免每敲一个字符打一次 PATCH */
function scheduleSave() {
  clearTimer()
  saveState.value = 'pending'
  saveTimer = setTimeout(() => {
    saveTimer = null
    void savePrompt()
  }, 700)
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
    // 请求期间又敲了字：以新输入为准，继续等下一次保存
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
    toast(e instanceof Error ? e.message : String(e), 'error')
  }
}

/* ---------- 英文美化：按句号切句 ---------- */

/** 句号后跟空白才切 —— 这样 1.5s、f/2.8 这类小数点不会被拆开 */
const beautified = computed(() => {
  const raw = draft.en.trim()
  if (!raw) return []
  return raw
    .split(/(?<=\.)\s+/)
    .map((s) => s.replace(/\s*\n\s*/g, ' ').trim())
    .filter(Boolean)
})

const beautifiedText = computed(() => beautified.value.join('\n'))

async function copyBeautified() {
  if (!beautifiedText.value) return
  try {
    await navigator.clipboard.writeText(beautifiedText.value)
    toast('美化后的英文已复制', 'success')
  } catch {
    toast('浏览器不让写剪贴板，手动选中复制吧', 'error')
  }
}

/* ---------- Tab：原文 / 中英对照 ---------- */

const PROMPT_TABS = [
  { key: 'raw' as const, label: '英文原文' },
  { key: 'pair' as const, label: '中英对照' },
]

const promptTab = ref<'raw' | 'pair'>('raw')

/** 中文侧实际行数（含空行占位）：行号即句号，所以这里不能用 filter 掉空行 */
const zhLineCount = computed(() => draft.zh.split('\n').length)
const zhFilledCount = computed(() => draft.zh.split('\n').filter((l) => l.trim()).length)

/**
 * 只有译文行数**多于**英文句数才叫错位 —— 多出来的行会挤掉后面的对应关系。
 * 少于只是还没译完，按行号对齐时不会串位，不该报警吓人。
 */
const pairOverflow = computed(() =>
  beautified.value.length > 0 ? Math.max(0, zhLineCount.value - beautified.value.length) : 0,
)

async function copyTranslation() {
  if (!draft.zh.trim()) return
  try {
    await navigator.clipboard.writeText(draft.zh)
    toast('中文译文已复制', 'success')
  } catch {
    toast('浏览器不让写剪贴板，手动选中复制吧', 'error')
  }
}

async function copyRawEn() {
  if (!draft.en.trim()) return
  try {
    await navigator.clipboard.writeText(draft.en)
    toast('英文原文已复制', 'success')
  } catch {
    toast('浏览器不让写剪贴板，手动选中复制吧', 'error')
  }
}

/* ---------- 加载 ---------- */

async function load() {
  loading.value = true
  try {
    const list = await api.listShots(props.projectId)
    shots.value = list
    shot.value = list.find((s) => s.id === props.shotId) ?? null
    if (!shot.value) toast('这个分镜不存在或已被删除', 'error')
    adoptSaved(shot.value)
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

// 切分镜前把未落库的输入冲掉，否则换一个分镜就丢了
watch(
  () => props.shotId,
  async () => {
    clearTimer()
    await savePrompt()
    await load()
  },
)

onBeforeUnmount(() => {
  clearTimer()
  void savePrompt()
})

/** T2VA 才显示提示词窗口：另外两种类型的输入素材是图，不是文字 */
const showPrompt = computed(() => shot.value?.shotType === 'T2VA')

const prevShot = computed(() => {
  const i = shots.value.findIndex((s) => s.id === props.shotId)
  return i > 0 ? shots.value[i - 1] : null
})
const nextShot = computed(() => {
  const i = shots.value.findIndex((s) => s.id === props.shotId)
  return i >= 0 && i < shots.value.length - 1 ? shots.value[i + 1] : null
})

/* ---------- 技能翻译：美化区 → 中文译文 ---------- */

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
  // 送进去的就是美化区那份文本 —— 界面看到什么，翻的就是什么
  const src = beautifiedText.value
  if (!src) {
    toast('英文提示词是空的，没东西可翻', 'error')
    return
  }
  translating.value = true
  try {
    const res = await api.runSkill(translateSkill.value.id, src)
    draft.zh = res.text
    // 译文直接落库（顺带把英文原文一起存），不需要再点保存
    await savePrompt()
    toast(
      `译文已保存（${res.model} · ${res.latencyMs}ms${res.totalTokens ? ` · ${res.totalTokens} tok` : ''}）`,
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
  clearTimer()
  try {
    // 先确保草稿落库，避免「刚写完就删」把最后一次输入留在客户端
    await savePrompt()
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
      <!-- 参数：候选撤掉后单独一张横排卡片，别占掉提示词的位置 -->
      <section class="rounded-xl border border-line bg-panel/50 px-3.5 py-3">
        <div class="flex flex-wrap items-start gap-x-7 gap-y-2.5 text-[11.5px]">
          <div>
            <p class="text-[10.5px] text-fg-subtle">类型</p>
            <p class="mt-0.5 text-fg-body">
              <span class="font-mono">{{ shot.shotType }}</span>
              <span class="ml-1 text-fg-subtle">{{ SHOT_TYPE_META[shot.shotType]?.label ?? '' }}</span>
            </p>
          </div>
          <div>
            <p class="text-[10.5px] text-fg-subtle">比例</p>
            <p class="mt-0.5 font-mono text-fg-body">{{ shot.ratio }}</p>
          </div>
          <div>
            <p class="text-[10.5px] text-fg-subtle">计划时长</p>
            <p class="mt-0.5 font-mono text-fg-body">
              {{ shot.durationSec > 0 ? `${Number(shot.durationSec.toFixed(1))}s` : '—' }}
            </p>
          </div>
          <div>
            <p class="text-[10.5px] text-fg-subtle">创建</p>
            <p class="mt-0.5 text-fg-muted">{{ formatRelative(shot.createdAt) }}</p>
          </div>
          <div v-if="showPrompt" class="min-w-0">
            <p class="text-[10.5px] text-fg-subtle">提示词资源</p>
            <a
              v-if="shot.promptResourceId"
              :href="resourcesHref"
              class="mt-0.5 inline-flex items-center gap-1 text-brand transition hover:underline"
              title="提示词已同步成项目资源，可下载 / 备份"
            >
              <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                <path d="M10 13a5 5 0 007 0l3-3a5 5 0 00-7-7l-1 1" />
                <path d="M14 11a5 5 0 00-7 0l-3 3a5 5 0 007 7l1-1" />
              </svg>
              已存为文本资源
            </a>
            <p v-else class="mt-0.5 text-fg-subtle">还没同步</p>
          </div>
        </div>

        <div v-if="shot.note" class="mt-2.5 rounded-lg border border-line bg-canvas/50 px-2.5 py-2">
          <p class="text-[10.5px] text-fg-subtle">备注</p>
          <p class="mt-1 whitespace-pre-wrap break-words text-[11.5px] leading-relaxed text-fg-body">
            {{ shot.note }}
          </p>
        </div>

        <p v-if="!showPrompt" class="mt-2.5 text-[11px] text-fg-subtle">
          这个类型不在详情页挂候选；成片片段统一在「资源」里管理。
          <a :href="resourcesHref" class="text-brand hover:underline">去资源页</a>
        </p>
      </section>

      <!-- 提示词：Tab1 原文可编辑；Tab2 中英逐句对照（同一个滚动容器，同步滚动天然成立） -->
      <section v-if="showPrompt" class="mt-4 overflow-hidden rounded-xl border border-line bg-panel/50">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1.5 border-b border-line px-3.5 py-2.5">
          <h2 class="text-[12.5px] font-medium text-fg">提示词</h2>
          <p class="min-w-0 text-[10.5px] text-fg-subtle">
            原文直接喂模型；对照页按句号切句，译文只认美化后的文本。两边都会自动保存。
          </p>
          <div class="ml-auto flex items-center gap-2">
            <button
              v-if="saveState === 'error'"
              type="button"
              class="text-[10.5px] text-danger underline decoration-dotted"
              @click="savePrompt"
            >
              保存失败，重试
            </button>
            <span v-else class="font-mono text-[10px] text-fg-faint">
              <template v-if="saveState === 'saving'">保存中…</template>
              <template v-else-if="saveState === 'pending'">待保存…</template>
              <template v-else-if="saveState === 'saved'">
                已保存{{ savedAt ? ` · ${savedAt}` : '' }}
              </template>
              <template v-else>无改动</template>
            </span>
            <button
              type="button"
              :disabled="translating || !beautified.length"
              :title="translateSkill ? `用技能「${translateSkill.title}」翻译美化区` : '没扫描到翻译技能'"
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
          </div>
        </div>

        <!-- Tab 条：切换只看不重置输入，右侧放当前 Tab 的计数与复制 -->
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1.5 border-b border-line px-3.5 py-2">
          <div class="flex w-fit gap-0.5 rounded-lg border border-line bg-canvas/60 p-0.5">
            <button
              v-for="t in PROMPT_TABS"
              :key="t.key"
              type="button"
              class="flex h-6 items-center gap-1.5 rounded-md px-2.5 text-[11.5px] transition"
              :class="promptTab === t.key ? 'bg-raised text-fg shadow-sm' : 'text-fg-subtle hover:text-fg-body'"
              @click="promptTab = t.key"
            >
              {{ t.label }}
              <span
                v-if="t.key === 'pair' && pairOverflow"
                class="size-1.5 rounded-full bg-warning"
                :title="`译文比英文多 ${pairOverflow} 行，后面的句子会错位`"
              />
            </button>
          </div>

          <p class="min-w-0 text-[10.5px] text-fg-faint">
            <template v-if="promptTab === 'raw'">改这里就是改喂给模型的那一份</template>
            <template v-else>英文一句一行 · 中文逐句对齐 · 中文可直接改</template>
          </p>

          <div class="ml-auto flex items-center gap-2 font-mono text-[10px] text-fg-faint">
            <template v-if="promptTab === 'raw'">
              <span>{{ draft.en.length }}/4000</span>
              <button
                type="button"
                :disabled="!draft.en.trim()"
                class="font-sans text-[10px] text-brand transition hover:underline disabled:opacity-40"
                @click="copyRawEn"
              >
                复制
              </button>
            </template>
            <template v-else>
              <span>英文 {{ beautified.length }} 句 · 中文 {{ zhFilledCount }} 句已译</span>
              <button
                type="button"
                :disabled="!beautified.length"
                class="font-sans text-[10px] text-brand transition hover:underline disabled:opacity-40"
                @click="copyBeautified"
              >
                复制英文
              </button>
              <button
                type="button"
                :disabled="!draft.zh.trim()"
                class="font-sans text-[10px] text-brand transition hover:underline disabled:opacity-40"
                @click="copyTranslation"
              >
                复制中文
              </button>
            </template>
          </div>
        </div>

        <div class="px-3.5 py-3">
          <!-- Tab1：英文原始提示词（保留 textarea，编辑体验不动） -->
          <div v-show="promptTab === 'raw'">
            <label class="block min-w-0">
              <span class="flex items-baseline gap-1.5 text-[10.5px] text-fg-subtle">
                英文原始提示词
                <span class="text-fg-faint">· 保留原始换行，直接喂模型</span>
              </span>
              <textarea
                v-model="draft.en"
                spellcheck="false"
                maxlength="4000"
                placeholder="The camera slowly pushes in on a rain-soaked alley at night. Neon signs flicker above puddles."
                class="mt-1.5 h-[380px] w-full resize-y rounded-lg border border-line bg-canvas/80 px-2.5 py-2 font-mono text-[12px] leading-relaxed text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
              />
            </label>
            <p class="mt-1.5 text-[10.5px] leading-relaxed text-fg-subtle">
              这里写什么就存什么。切到「中英对照」只是换个看法，不会改动原文。
            </p>
          </div>

          <!-- Tab2：英文美化 + 中文翻译，逐句同行 -->
          <div v-show="promptTab === 'pair'">
            <BilingualPromptTable
              :en-lines="beautified"
              :zh-text="draft.zh"
              @update:zh-text="draft.zh = $event"
            />
            <p class="mt-1.5 text-[10.5px] leading-relaxed text-fg-subtle">
              <template v-if="pairOverflow">
                译文比英文多出 {{ pairOverflow }} 行，后面几句会因此错位 —— 点右上「译成中文」重译一次通常能对齐。
              </template>
              <template v-else>
                左英右中逐句对齐，整张表在同一个容器里滚动，所以两侧永远同步；改中文直接点那一句，回车不会加行。
              </template>
            </p>
          </div>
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
      :message="`「${shot?.name ?? ''}」会被删除，它同步出来的提示词资源也一并清掉；视频文件仍保留在资源里。${removing.error ? `（${removing.error}）` : ''}`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmRemove"
    />
  </div>
</template>
