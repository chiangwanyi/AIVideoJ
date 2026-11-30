<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ComfyPanel from '../components/ComfyPanel.vue'
import ComfyT2IPanel from '../components/ComfyT2IPanel.vue'
import LlmCallLog from '../components/LlmCallLog.vue'
import LlmConfigDialog from '../components/LlmConfigDialog.vue'
import LlmUsagePanel from '../components/LlmUsagePanel.vue'
import WorkbenchNav from '../components/WorkbenchNav.vue'
import { api } from '../lib/api'
import { providerLabel } from '../lib/llm'
import { formatRelative } from '../lib/format'
import { toast } from '../lib/toast'
import { SETTINGS_SECTIONS, rememberSection, type SettingsSection } from '../lib/nav'
import type { LlmConfig, LlmConfigInput, LlmTestResult, Skill } from '../lib/types'

/* 分区由路由决定，侧边栏和标题都跟着它走 */
const props = defineProps<{ section: SettingsSection }>()

const current = computed(
  () => SETTINGS_SECTIONS.find((s) => s.key === props.section) ?? SETTINGS_SECTIONS[0],
)

/* ---------- 大模型 ---------- */
const configs = ref<LlmConfig[]>([])
const loading = ref(false)

/** 大模型分区下三个子页签：配置 / 调用日志 / 用量统计 */
type LlmTab = 'configs' | 'calls' | 'usage'
const llmTab = ref<LlmTab>('configs')
const LLM_TABS: { key: LlmTab; label: string }[] = [
  { key: 'configs', label: '接入配置' },
  { key: 'calls', label: '调用日志' },
  { key: 'usage', label: '用量统计' },
]

/** ComfyUI 分区两个子页签：进程与监控 / 文生图工作流 */
type ComfyTab = 'process' | 't2i'
const COMFY_TAB_KEY = 'aivideoj.settings.comfytab'
const comfyTab = ref<ComfyTab>(readComfyTab())
watch(comfyTab, (v) => localStorage.setItem(COMFY_TAB_KEY, v))

/** 上次停在哪个子页签就回哪个：切去项目再回来不该又落回「进程与监控」 */
function readComfyTab(): ComfyTab {
  return localStorage.getItem(COMFY_TAB_KEY) === 't2i' ? 't2i' : 'process'
}
const COMFY_TABS: { key: ComfyTab; label: string }[] = [
  { key: 'process', label: '进程与监控' },
  { key: 't2i', label: '文生图' },
]

async function load() {
  loading.value = true
  try {
    configs.value = await api.listLlmConfigs()
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: load })
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  rememberSection(props.section)
  if (props.section === 'llm') load()
  if (props.section === 'skill') loadSkills()
})

watch(
  () => props.section,
  (s) => {
    rememberSection(s)
    if (s === 'llm') load()
    if (s === 'skill') loadSkills()
  },
)

/* ---------- 新建 / 编辑 ---------- */
const dialog = reactive({
  open: false,
  mode: 'create' as 'create' | 'edit',
  config: null as LlmConfig | null,
  submitting: false,
  error: '',
})

function openCreate() {
  Object.assign(dialog, { open: true, mode: 'create', config: null, error: '' })
}

function openEdit(c: LlmConfig) {
  Object.assign(dialog, { open: true, mode: 'edit', config: c, error: '' })
}

async function submit(payload: LlmConfigInput) {
  dialog.submitting = true
  dialog.error = ''
  try {
    if (dialog.mode === 'edit' && dialog.config) {
      await api.updateLlmConfig(dialog.config.id, payload)
    } else {
      await api.createLlmConfig(payload)
    }
    dialog.open = false
    await load()
  } catch (e) {
    dialog.error = e instanceof Error ? e.message : String(e)
  } finally {
    dialog.submitting = false
  }
}

/* ---------- 启用 ---------- */
const activating = ref(0)

async function activate(c: LlmConfig) {
  activating.value = c.id
  try {
    await api.activateLlmConfig(c.id)
    await load()
    toast(`已启用「${c.name}」`, 'success')
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    activating.value = 0
  }
}

/* ---------- 连通性测试 ---------- */
const testing = ref(0)
const results = reactive<Record<number, LlmTestResult | { pending: true }>>({})

async function test(c: LlmConfig) {
  testing.value = c.id
  results[c.id] = { pending: true }
  try {
    results[c.id] = await api.testLlmConfig(c.id)
  } catch (e) {
    results[c.id] = {
      ok: false,
      latencyMs: 0,
      reply: '',
      error: e instanceof Error ? e.message : String(e),
      endpoint: '',
      model: c.model,
      totalTokens: 0,
      promptTokens: 0,
    }
  } finally {
    testing.value = 0
  }
}

function testResult(id: number): LlmTestResult | null {
  const r = results[id]
  return r && !('pending' in r) ? r : null
}

function isPending(id: number): boolean {
  const r = results[id]
  return !!r && 'pending' in r
}

/* ---------- 删除 ---------- */
const removing = reactive({
  open: false,
  config: null as LlmConfig | null,
  busy: false,
})

function askDelete(c: LlmConfig) {
  Object.assign(removing, { open: true, config: c, busy: false })
}

async function confirmDelete() {
  if (!removing.config) return
  removing.busy = true
  try {
    await api.deleteLlmConfig(removing.config.id)
    removing.open = false
    await load()
    toast('配置已删除', 'success')
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    removing.busy = false
  }
}

/* ---------- 技能 ---------- */
const skills = ref<Skill[]>([])
const skillDir = ref('')
const skillLoading = ref(false)
/** 展开的技能 id → 正文；没展开就没有 key */
const expanded = reactive<Record<string, string>>({})

async function loadSkills() {
  skillLoading.value = true
  try {
    const res = await api.listSkills()
    skills.value = res.items
    skillDir.value = res.dir
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: loadSkills })
  } finally {
    skillLoading.value = false
  }
}

async function toggleSkill(s: Skill) {
  if (s.id in expanded) {
    delete expanded[s.id]
    return
  }
  expanded[s.id] = '加载中…'
  try {
    expanded[s.id] = (await api.getSkill(s.id)).body || '（这个 SKILL.md 没有正文）'
  } catch (e) {
    delete expanded[s.id]
    toast(e instanceof Error ? e.message : String(e), 'error')
  }
}

/* ---------- 占位分区的规划条目 ---------- */
const plans = {
  general: [
    { name: '外观', note: '主题与界面密度' },
    { name: '默认生成参数', note: '分辨率、帧率、时长，新建分镜时作为初值' },
    { name: '数据', note: '数据库路径、备份与导出' },
  ],
} as const
</script>

<template>
  <div class="flex min-h-screen flex-col md:flex-row">
    <WorkbenchNav :active="section" />

    <div class="flex min-w-0 flex-1 flex-col">
      <header class="border-b border-line bg-canvas/85 backdrop-blur-md md:sticky md:top-0 md:z-20">
        <div class="flex min-h-[52px] items-center gap-3 px-5 py-2.5">
          <div class="flex items-baseline gap-2">
            <h1 class="text-[13px] font-semibold tracking-tight text-fg">{{ current.label }}</h1>
            <p class="hidden text-[11.5px] text-fg-subtle lg:block">{{ current.description }}</p>
          </div>
          <div class="ml-auto flex items-center gap-2.5">
            <button
              v-if="section === 'llm' && llmTab === 'configs'"
              type="button"
              class="inline-flex h-[30px] items-center gap-1.5 rounded-lg bg-violet-600 px-3 text-[12.5px] font-medium text-white transition hover:bg-violet-500"
              @click="openCreate"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round">
                <path d="M12 5v14M5 12h14" />
              </svg>
              接入模型
            </button>
          </div>
        </div>
      </header>

      <main class="px-5 pb-20 pt-5 lg:px-8">
        <!-- 大模型 -->
        <section v-if="section === 'llm'">
          <p class="text-[12px] leading-relaxed text-fg-subtle">
            全局生效，供所有项目共用。只支持 OpenAI 兼容协议（<code class="font-mono text-[11px]">POST /chat/completions</code>），
            同一时间只有一条配置处于生效状态。
          </p>

          <div class="mt-3 flex w-fit items-center gap-1 rounded-lg border border-line bg-panel/40 p-0.5">
            <button
              v-for="t in LLM_TABS"
              :key="t.key"
              type="button"
              class="h-[26px] rounded-md px-2.5 text-[11.5px] transition"
              :class="llmTab === t.key ? 'bg-raised text-fg' : 'text-fg-subtle hover:text-fg-body'"
              @click="llmTab = t.key"
            >
              {{ t.label }}
            </button>
          </div>

          <LlmCallLog v-if="llmTab === 'calls'" />
          <LlmUsagePanel v-else-if="llmTab === 'usage'" />

        <div v-show="llmTab === 'configs'">
        <div v-if="loading" class="mt-4 h-24 animate-pulse rounded-xl border border-line bg-panel/50" />

        <div
          v-else-if="!configs.length"
          class="mt-4 rounded-xl border border-dashed border-line bg-panel/30 px-5 py-10 text-center"
        >
          <p class="text-[13px] text-fg-body">还没接入任何模型</p>
          <p class="mx-auto mt-1.5 max-w-[420px] text-[11.5px] leading-relaxed text-fg-subtle">
            提示词生成、分镜翻译这些能力都要走这里配置的接口。填地址和 key 即可，密钥只存本地数据库，接口不会把它回传给前端。
          </p>
          <button
            type="button"
            class="mt-4 inline-flex h-[30px] items-center rounded-lg border border-line bg-raised/60 px-3.5 text-[12.5px] text-fg transition hover:bg-raised"
            @click="openCreate"
          >
            接入第一个模型
          </button>
        </div>

        <ul v-else class="mt-4 space-y-2.5">
          <li
            v-for="c in configs"
            :key="c.id"
            class="rounded-xl border bg-panel/40 px-4 py-3.5 transition"
            :class="c.isActive ? 'border-violet-500/35 bg-violet-500/[0.05]' : 'border-line'"
          >
            <div class="flex flex-wrap items-start gap-x-3 gap-y-1.5">
              <div class="min-w-0 flex-1 max-sm:basis-full">
                <p class="flex items-center gap-2 text-[13px] font-medium text-fg">
                  <span class="truncate">{{ c.name }}</span>
                  <span
                    v-if="c.isActive"
                    class="shrink-0 rounded bg-violet-500/15 px-1.5 py-px text-[10px] font-normal text-brand"
                  >
                    生效中
                  </span>
                </p>
                <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11.5px] text-fg-subtle">
                  <span>{{ providerLabel(c.provider) }}</span>
                  <span class="text-fg-faint">·</span>
                  <span class="font-mono text-[11px] text-fg-muted">{{ c.model }}</span>
                  <span class="text-fg-faint">·</span>
                  <span>temperature {{ c.temperature }}</span>
                  <span class="text-fg-faint">·</span>
                  <span>maxTokens {{ c.maxTokens }}</span>
                </p>
                <p class="mt-1 truncate font-mono text-[10.5px] text-fg-subtle">{{ c.baseUrl }}</p>
                <p class="mt-1 text-[10.5px] text-fg-subtle">
                  密钥
                  <span class="font-mono text-fg-muted">{{ c.hasKey ? c.keyHint : '未设置（无鉴权）' }}</span>
                  <span class="ml-2 whitespace-nowrap text-fg-faint">更新于 {{ formatRelative(c.updatedAt) }}</span>
                </p>
              </div>

              <div class="flex shrink-0 items-center gap-1.5 max-sm:w-full max-sm:justify-end">
                <button
                  type="button"
                  :disabled="testing === c.id"
                  class="h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:cursor-not-allowed disabled:text-fg-subtle"
                  @click="test(c)"
                >
                  {{ testing === c.id ? '测试中…' : '测试' }}
                </button>
                <button
                  v-if="!c.isActive"
                  type="button"
                  :disabled="activating === c.id"
                  class="h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:cursor-not-allowed disabled:text-fg-subtle"
                  @click="activate(c)"
                >
                  {{ activating === c.id ? '启用中…' : '启用' }}
                </button>
                <button
                  type="button"
                  class="h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg"
                  @click="openEdit(c)"
                >
                  编辑
                </button>
                <button
                  type="button"
                  class="h-[27px] rounded-lg border border-rose-500/25 bg-canvas px-2.5 text-[11.5px] text-danger transition hover:border-rose-500/50"
                  @click="askDelete(c)"
                >
                  删除
                </button>
              </div>
            </div>

            <!-- 测试结果就地显示：失败时把上游原话带出来，别只说「测试失败」 -->
            <div
              v-if="isPending(c.id)"
              class="mt-2.5 rounded-lg border border-line bg-canvas/60 px-2.5 py-1.5 text-[11.5px] text-fg-subtle"
            >
              正在请求 <span class="font-mono text-[10.5px]">{{ c.baseUrl }}</span> …
            </div>
            <div
              v-else-if="testResult(c.id)"
              class="mt-2.5 rounded-lg border px-2.5 py-2 text-[11.5px] leading-relaxed"
              :class="
                testResult(c.id)!.ok
                  ? 'border-emerald-500/30 bg-emerald-500/[0.07] text-success'
                  : 'border-rose-500/30 bg-rose-500/[0.07] text-danger'
              "
            >
              <template v-if="testResult(c.id)!.ok">
                连通正常 · {{ testResult(c.id)!.latencyMs }}ms
                <span v-if="testResult(c.id)!.totalTokens" class="text-fg-muted">
                  · {{ testResult(c.id)!.totalTokens }} tok
                </span>
                <span v-if="testResult(c.id)!.reply" class="text-fg-muted"> · 回复「{{ testResult(c.id)!.reply }}」</span>
              </template>
              <template v-else>
                {{ testResult(c.id)!.error }}
                <span class="mt-0.5 block font-mono text-[10.5px] text-fg-subtle">
                  {{ testResult(c.id)!.endpoint || c.baseUrl }}
                </span>
              </template>
            </div>
          </li>
        </ul>

        <p class="mt-5 text-[11px] leading-relaxed text-fg-subtle">
          密钥以明文存进本地 SQLite（<code class="font-mono text-[10.5px]">data/aivideoj.db</code>），
          备份数据库等于备份密钥，别把这个文件传出去。
        </p>
        </div>
      </section>

      <!-- Agent SKILL -->
      <section v-else-if="section === 'skill'">
        <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
          <p class="text-[12px] leading-relaxed text-fg-subtle">
            技能目录里的 SKILL.md 就是系统提示词，正文会在调用时原样喂给「大模型」里生效的配置。
            改 SKILL.md 不用重启，刷新这一页即可。
          </p>
          <button
            type="button"
            :disabled="skillLoading"
            class="ml-auto h-[26px] shrink-0 rounded-md border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:text-fg-subtle"
            @click="loadSkills"
          >
            {{ skillLoading ? '扫描中…' : '重新扫描' }}
          </button>
        </div>
        <p class="mt-1.5 text-[10.5px] text-fg-subtle">
          扫描目录
          <code class="font-mono text-[10px] text-fg-muted">{{ skillDir || '（未找到 skills/ 目录）' }}</code>
        </p>

        <div v-if="skillLoading && !skills.length" class="mt-4 h-20 animate-pulse rounded-xl border border-line bg-panel/50" />

        <div
          v-else-if="!skills.length"
          class="mt-4 rounded-xl border border-dashed border-line bg-panel/30 px-5 py-8 text-center"
        >
          <p class="text-[13px] text-fg-body">没扫描到技能</p>
          <p class="mx-auto mt-1.5 max-w-[420px] text-[11.5px] leading-relaxed text-fg-subtle">
            在项目根的 <code class="font-mono text-[10.5px]">skills/&lt;id&gt;/SKILL.md</code> 放一个带 frontmatter
            （name / description）的 Markdown，然后点「重新扫描」。
          </p>
        </div>

        <ul v-else class="mt-4 space-y-2.5">
          <li
            v-for="s in skills"
            :key="s.id"
            class="rounded-xl border border-line bg-panel/40 px-4 py-3.5"
          >
            <div class="flex flex-wrap items-start gap-x-3 gap-y-1.5">
              <div class="min-w-0 flex-1">
                <p class="flex items-center gap-2 text-[13px] font-medium text-fg">
                  <span class="truncate">{{ s.title }}</span>
                  <span class="shrink-0 rounded bg-raised px-1.5 py-px font-mono text-[10px] font-normal text-fg-subtle">
                    {{ s.id }}
                  </span>
                </p>
                <p class="mt-1 text-[11.5px] leading-relaxed text-fg-subtle">{{ s.description || '没有 description' }}</p>
                <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[10.5px] text-fg-subtle">
                  <span
                    v-for="t in s.tags"
                    :key="t"
                    class="rounded bg-violet-500/12 px-1.5 py-px text-[10px] text-brand"
                  >
                    {{ t }}
                  </span>
                  <span class="truncate font-mono text-[10px] text-fg-faint">{{ s.path }}</span>
                  <span class="text-fg-faint">· 更新于 {{ formatRelative(s.updatedAt) }}</span>
                </p>
              </div>
              <button
                type="button"
                class="h-[27px] shrink-0 rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg"
                @click="toggleSkill(s)"
              >
                {{ s.id in expanded ? '收起' : '查看正文' }}
              </button>
            </div>
            <pre
              v-if="s.id in expanded"
              class="mt-2.5 max-h-[320px] overflow-auto whitespace-pre-wrap break-words rounded-lg border border-line bg-canvas/70 px-3 py-2 font-mono text-[11px] leading-relaxed text-fg-muted"
            >{{ expanded[s.id] }}</pre>
          </li>
        </ul>
      </section>

      <!-- ComfyUI -->
      <section v-else-if="section === 'comfyui'">
        <div class="mb-3 flex w-fit items-center gap-1 rounded-lg border border-line bg-panel/40 p-0.5">
          <button
            v-for="t in COMFY_TABS"
            :key="t.key"
            type="button"
            class="h-[26px] rounded-md px-2.5 text-[11.5px] transition"
            :class="comfyTab === t.key ? 'bg-raised text-fg' : 'text-fg-subtle hover:text-fg-body'"
            @click="comfyTab = t.key"
          >
            {{ t.label }}
          </button>
        </div>

        <ComfyT2IPanel v-if="comfyTab === 't2i'" />
        <ComfyPanel v-else />
      </section>

      <!-- 通用配置 -->
      <section v-else>
        <p class="flex items-baseline gap-2 text-[12px] leading-relaxed text-fg-subtle">
          <span class="shrink-0 rounded bg-amber-500/15 px-1.5 py-px text-[10px] text-warning">待接入</span>
          主题切换在左侧边栏底部，剩下的默认参数和数据管理还没接后端。
        </p>
        <ul class="mt-4 space-y-2.5">
          <li
            v-for="p in plans.general"
            :key="p.name"
            class="rounded-xl border border-dashed border-line bg-panel/25 px-4 py-3"
          >
            <p class="text-[12.5px] font-medium text-fg-body">{{ p.name }}</p>
            <p class="mt-0.5 text-[11.5px] leading-relaxed text-fg-subtle">{{ p.note }}</p>
          </li>
        </ul>
      </section>
    </main>

    <LlmConfigDialog
      :open="dialog.open"
      :mode="dialog.mode"
      :config="dialog.config"
      :submitting="dialog.submitting"
      :error="dialog.error"
      @close="dialog.open = false"
      @submit="submit"
    />

    <ConfirmDialog
      :open="removing.open"
      title="删除模型配置"
      :message="`「${removing.config?.name ?? ''}」将被删除${removing.config?.isActive ? '，它当前正在生效' : ''}。此操作不可撤销。`"
      confirm-text="删除"
      danger
      :busy="removing.busy"
      @close="removing.open = false"
      @confirm="confirmDelete"
    />
    </div>
  </div>
</template>
