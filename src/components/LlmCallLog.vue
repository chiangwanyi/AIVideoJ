<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import ConfirmDialog from './ConfirmDialog.vue'
import { api } from '../lib/api'
import { toast } from '../lib/toast'
import type { LlmCall, LlmCallKind } from '../lib/types'

/**
 * 调用日志：读 llm_calls 表。每条记录都是「一次真实打到上游的 chat/completions」，
 * 包括失败的那次。筛选项只有类型和结果，够定位问题又不至于做成查询构造器。
 */

const PAGE_SIZE = 50

const items = ref<LlmCall[]>([])
const total = ref(0)
const loading = ref(false)
const loadingMore = ref(false)
const kind = ref<'' | LlmCallKind>('')
const status = ref<'' | 'ok' | 'error'>('')

const KIND_LABEL: Record<string, string> = {
  skill: '技能',
  test: '连通性测试',
  chat: '直连',
}

const hasMore = computed(() => items.value.length < total.value)

async function load(reset = true) {
  if (reset) {
    loading.value = true
  } else {
    loadingMore.value = true
  }
  try {
    const res = await api.listLlmCalls({
      kind: kind.value || undefined,
      status: status.value || undefined,
      limit: PAGE_SIZE,
      offset: reset ? 0 : items.value.length,
    })
    items.value = reset ? res.items : [...items.value, ...res.items]
    total.value = res.total
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: () => load(reset) })
  } finally {
    loading.value = false
    loadingMore.value = false
  }
}

onMounted(() => load())

watch([kind, status], () => load())

/* ---------- 清空 ---------- */
const clearing = ref(false)
const confirmOpen = ref(false)

async function confirmClear() {
  clearing.value = true
  try {
    const res = await api.clearLlmCalls()
    confirmOpen.value = false
    toast(`已清空 ${res.deleted} 条调用记录`, 'success')
    await load()
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error')
  } finally {
    clearing.value = false
  }
}

/* ---------- 展示 ---------- */

/** 日志要的是绝对时间，不是「3 分钟前」 */
function stamp(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const p = (n: number) => String(n).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

function fmtNum(n: number): string {
  return n.toLocaleString('zh-CN')
}

/* ---------- 展开详情：按需拉取，列表不带大字段 ---------- */
const expanded = ref<Record<number, boolean>>({})
const details = ref<Record<number, LlmCall | 'loading'>>({})
const detailError = ref<Record<number, string>>({})

async function toggle(c: LlmCall) {
  const open = !expanded.value[c.id]
  expanded.value = { ...expanded.value, [c.id]: open }
  if (!open || details.value[c.id]) return

  details.value = { ...details.value, [c.id]: 'loading' }
  try {
    const d = await api.getLlmCall(c.id)
    details.value = { ...details.value, [c.id]: d }
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e)
    const { [c.id]: _drop, ...rest } = details.value
    details.value = rest
    detailError.value = { ...detailError.value, [c.id]: msg }
  }
}

function detail(id: number): LlmCall | null {
  const d = details.value[id]
  return d && d !== 'loading' ? d : null
}

/** JSON 能解析就缩进；不能（比如 SSE 片段、HTML 错误页）就原样吐出来 */
function pretty(raw: string | undefined): string {
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

async function copy(text: string | undefined, label: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    toast(`${label}已复制`, 'success')
  } catch {
    toast('复制失败，请手动选中文本', 'error')
  }
}

/** 调用的消息列表，从请求体里拆出来单独展示，比让人在长 JSON 里找 messages 快 */
function messagesOf(raw: string | undefined): { role: string; content: string }[] {
  if (!raw) return []
  try {
    const obj = JSON.parse(raw) as { messages?: { role?: string; content?: unknown }[] }
    if (!Array.isArray(obj.messages)) return []
    return obj.messages.map((m) => ({
      role: String(m.role ?? ''),
      content: typeof m.content === 'string' ? m.content : JSON.stringify(m.content, null, 2),
    }))
  } catch {
    return []
  }
}
</script>

<template>
  <div>
    <div class="mt-4 flex flex-wrap items-center gap-2">
      <label class="flex items-center gap-1.5 text-[11.5px] text-fg-subtle">
        类型
        <select
          v-model="kind"
          class="h-[27px] rounded-lg border border-line bg-canvas px-2 text-[11.5px] text-fg-body outline-none focus:border-violet-500/50"
        >
          <option value="">全部</option>
          <option value="skill">技能</option>
          <option value="test">连通性测试</option>
          <option value="chat">直连</option>
        </select>
      </label>
      <label class="flex items-center gap-1.5 text-[11.5px] text-fg-subtle">
        结果
        <select
          v-model="status"
          class="h-[27px] rounded-lg border border-line bg-canvas px-2 text-[11.5px] text-fg-body outline-none focus:border-violet-500/50"
        >
          <option value="">全部</option>
          <option value="ok">成功</option>
          <option value="error">失败</option>
        </select>
      </label>

      <span class="text-[11.5px] text-fg-faint">共 {{ fmtNum(total) }} 条</span>

      <div class="ml-auto flex items-center gap-1.5">
        <button
          type="button"
          :disabled="loading"
          class="h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:text-fg-subtle"
          @click="load()"
        >
          {{ loading ? '刷新中…' : '刷新' }}
        </button>
        <button
          type="button"
          :disabled="!total"
          class="h-[27px] rounded-lg border border-rose-500/25 bg-canvas px-2.5 text-[11.5px] text-danger transition hover:border-rose-500/50 disabled:border-line disabled:text-fg-subtle"
          @click="confirmOpen = true"
        >
          清空
        </button>
      </div>
    </div>

    <div v-if="loading" class="mt-3 h-24 animate-pulse rounded-xl border border-line bg-panel/50" />

    <div
      v-else-if="!items.length"
      class="mt-3 rounded-xl border border-dashed border-line bg-panel/30 px-5 py-10 text-center"
    >
      <p class="text-[13px] text-fg-body">还没有调用记录</p>
      <p class="mx-auto mt-1.5 max-w-[420px] text-[11.5px] leading-relaxed text-fg-subtle">
        用「技能」跑一次生成，或者在接入配置上点一次「测试」，这里就会留下记录：模型、耗时、token 用量和失败原因。
      </p>
    </div>

    <ul v-else class="mt-3 space-y-1.5">
      <li
        v-for="c in items"
        :key="c.id"
        class="rounded-xl border bg-panel/40 px-3.5 py-2.5 transition"
        :class="c.status === 'ok' ? 'border-line' : 'border-rose-500/30 bg-rose-500/[0.04]'"
      >
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span class="font-mono text-[10.5px] text-fg-faint">{{ stamp(c.createdAt) }}</span>

          <span
            class="shrink-0 rounded px-1.5 py-px text-[10px]"
            :class="
              c.kind === 'skill'
                ? 'bg-violet-500/12 text-brand'
                : c.kind === 'test'
                  ? 'bg-sky-500/12 text-sky-600'
                  : 'bg-raised text-fg-muted'
            "
          >
            {{ KIND_LABEL[c.kind] ?? c.kind }}
          </span>

          <span v-if="c.source" class="truncate font-mono text-[10.5px] text-fg-subtle">{{ c.source }}</span>
          <span class="truncate font-mono text-[11px] text-fg-muted">{{ c.model }}</span>

          <span class="ml-auto flex items-center gap-2.5 text-[10.5px] text-fg-subtle">
            <span>{{ c.latencyMs }}ms</span>
            <span v-if="c.totalTokens" :title="`prompt ${c.promptTokens} / completion ${c.completionTokens}`">
              {{ fmtNum(c.totalTokens) }} tok
            </span>
            <span
              class="rounded px-1.5 py-px"
              :class="c.status === 'ok' ? 'bg-emerald-500/12 text-success' : 'bg-rose-500/12 text-danger'"
            >
              {{ c.status === 'ok' ? '成功' : c.httpStatus ? `失败 ${c.httpStatus}` : '失败' }}
            </span>
          </span>
        </div>

        <div v-if="c.error" class="mt-1.5">
          <p class="line-clamp-2 text-[11px] leading-relaxed text-danger">{{ c.error }}</p>
        </div>

        <div class="mt-1 flex items-center">
          <button
            type="button"
            class="text-[10.5px] text-fg-faint transition hover:text-fg-muted"
            @click="toggle(c)"
          >
            {{ expanded[c.id] ? '收起请求链路' : '查看请求链路' }}
          </button>
        </div>

        <!-- 展开区：按需拉详情，列表响应里没有这些大字段 -->
        <div v-if="expanded[c.id]" class="mt-1.5 rounded-lg border border-line bg-canvas/70 px-3 py-2.5">
          <p v-if="details[c.id] === 'loading'" class="text-[11px] text-fg-subtle">加载请求链路…</p>
          <p v-else-if="detailError[c.id]" class="text-[11px] text-danger">{{ detailError[c.id] }}</p>

          <template v-else-if="detail(c.id)">
            <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
              <span class="rounded bg-raised px-1.5 py-px font-mono text-[10px] text-fg-muted">POST</span>
              <span class="break-all font-mono text-[10.5px] text-fg-body">
                {{ detail(c.id)!.endpoint || '（未记录地址）' }}
              </span>
            </div>
            <p class="mt-1 text-[10px] leading-relaxed text-fg-faint">
              config #{{ c.configId }} {{ c.configName || '（已删除）' }} · temp {{ c.temperature }}
              · maxTokens {{ c.maxTokens }} · 请求 {{ fmtNum(c.promptChars) }} 字 / 回复
              {{ fmtNum(c.responseChars) }} 字
            </p>

            <details class="mt-2">
              <summary class="cursor-pointer select-none text-[10.5px] text-fg-subtle hover:text-fg-muted">
                请求头（密钥已脱敏）
              </summary>
              <pre class="mt-1 max-h-[160px] overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-panel/50 px-2 py-1.5 font-mono text-[10.5px] leading-relaxed text-fg-muted">{{ pretty(detail(c.id)!.requestHeaders) || '（未记录）' }}</pre>
            </details>

            <div v-if="messagesOf(detail(c.id)!.requestBody).length" class="mt-2">
              <p class="text-[10.5px] text-fg-subtle">消息</p>
              <div
                v-for="(m, i) in messagesOf(detail(c.id)!.requestBody)"
                :key="i"
                class="mt-1 rounded-md border border-line bg-panel/50 px-2 py-1.5"
              >
                <div class="flex items-center gap-2">
                  <span class="rounded bg-violet-500/12 px-1.5 py-px font-mono text-[10px] text-brand">
                    {{ m.role || '?' }}
                  </span>
                  <span class="text-[10px] text-fg-faint">{{ fmtNum(m.content.length) }} 字</span>
                  <button
                    type="button"
                    class="ml-auto text-[10px] text-fg-faint transition hover:text-fg-muted"
                    @click="copy(m.content, `${m.role || '消息'} 内容`)"
                  >
                    复制
                  </button>
                </div>
                <pre class="mt-1 max-h-[180px] overflow-auto whitespace-pre-wrap break-words font-mono text-[10.5px] leading-relaxed text-fg-muted">{{ m.content }}</pre>
              </div>
            </div>

            <div class="mt-2">
              <div class="flex items-center gap-2">
                <p class="text-[10.5px] text-fg-subtle">原始请求体</p>
                <button
                  type="button"
                  class="ml-auto text-[10px] text-fg-faint transition hover:text-fg-muted"
                  @click="copy(detail(c.id)!.requestBody, '请求体')"
                >
                  复制
                </button>
              </div>
              <pre
                v-if="detail(c.id)!.requestBody"
                class="mt-1 max-h-[220px] overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-panel/50 px-2 py-1.5 font-mono text-[10.5px] leading-relaxed text-fg-muted"
              >{{ pretty(detail(c.id)!.requestBody) }}</pre>
              <p v-else class="mt-1 text-[10.5px] text-fg-faint">（旧记录没有保存请求体）</p>
            </div>

            <div class="mt-2">
              <div class="flex items-center gap-2">
                <p class="text-[10.5px] text-fg-subtle">
                  上游响应
                  <span
                    class="ml-1 font-mono"
                    :class="c.httpStatus >= 200 && c.httpStatus < 300 ? 'text-success' : 'text-danger'"
                  >
                    {{ c.httpStatus || '未连接' }}
                  </span>
                </p>
                <button
                  type="button"
                  class="ml-auto text-[10px] text-fg-faint transition hover:text-fg-muted"
                  @click="copy(detail(c.id)!.responseBody, '响应体')"
                >
                  复制
                </button>
              </div>
              <pre
                v-if="detail(c.id)!.responseBody"
                class="mt-1 max-h-[260px] overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-panel/50 px-2 py-1.5 font-mono text-[10.5px] leading-relaxed text-fg-muted"
              >{{ pretty(detail(c.id)!.responseBody) }}</pre>
              <p v-else class="mt-1 text-[10.5px] text-fg-faint">（没有响应体：请求没发出去，或旧记录）</p>
            </div>
          </template>
        </div>
      </li>
    </ul>

    <div v-if="hasMore" class="mt-2.5 text-center">
      <button
        type="button"
        :disabled="loadingMore"
        class="h-[28px] rounded-lg border border-line bg-canvas px-3.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:text-fg-subtle"
        @click="load(false)"
      >
        {{ loadingMore ? '加载中…' : `加载更多（还有 ${total - items.length} 条）` }}
      </button>
    </div>

    <ConfirmDialog
      :open="confirmOpen"
      title="清空调用记录"
      message="所有调用日志与用量统计将一并被清空，包括失败记录。此操作不可撤销，但不会影响已接入的模型配置。"
      confirm-text="清空"
      danger
      :busy="clearing"
      @close="confirmOpen = false"
      @confirm="confirmClear"
    />
  </div>
</template>
