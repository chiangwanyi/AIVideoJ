<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import LlmConfigDialog from '../components/LlmConfigDialog.vue'
import ThemeToggle from '../components/ThemeToggle.vue'
import { api } from '../lib/api'
import { providerLabel } from '../lib/llm'
import { formatRelative } from '../lib/format'
import type { LlmConfig, LlmConfigInput, LlmTestResult } from '../lib/types'

const configs = ref<LlmConfig[]>([])
const loading = ref(true)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    configs.value = await api.listLlmConfigs()
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)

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
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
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
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    removing.busy = false
  }
}
</script>

<template>
  <div class="min-h-full">
    <header class="sticky top-0 z-20 border-b border-line bg-canvas/85 backdrop-blur-md">
      <div class="flex h-[52px] items-center gap-4 px-5">
        <a href="#/" class="flex items-center gap-2.5">
          <div
            class="grid size-[26px] place-items-center rounded-lg bg-gradient-to-br from-violet-500 to-cyan-400 text-[10px] font-extrabold tracking-tighter text-zinc-950"
          >
            AI
          </div>
          <span class="text-[13px] font-semibold tracking-wide text-fg">AIVideoJ</span>
        </a>
        <nav class="flex items-center gap-1.5 text-[12.5px] text-fg-subtle">
          <a href="#/" class="transition hover:text-fg-body">项目</a>
          <span>/</span>
          <span class="text-fg">设置</span>
        </nav>
        <div class="ml-auto flex items-center gap-2.5">
          <ThemeToggle />
          <button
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

    <main class="mx-auto max-w-[900px] px-6 pb-20 pt-6">
      <h1 class="text-[15px] font-semibold tracking-tight text-fg">大模型</h1>
      <p class="mt-1 text-[12px] leading-relaxed text-fg-subtle">
        全局生效，供所有项目共用。只支持 OpenAI 兼容协议（<code class="font-mono text-[11px]">POST /chat/completions</code>），
        同一时间只有一条配置处于生效状态。
      </p>

      <p
        v-if="error"
        class="mt-4 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-3 py-2 text-[12px] text-danger"
      >
        {{ error }}
      </p>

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
            <div class="min-w-0 flex-1">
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
                <span class="ml-2 text-fg-faint">更新于 {{ formatRelative(c.updatedAt) }}</span>
              </p>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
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
</template>
