<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../lib/api'
import { toast } from '../lib/toast'
import type { LlmUsage } from '../lib/types'

/**
 * 用量统计：数据来自 llm_calls，口径在服务端固定为「最近 N 天、排除连通性测试」。
 * 前端只负责画，不再二次聚合 —— 否则同一个数字在两个地方算出两种结果。
 */

const RANGES = [7, 14, 30] as const
const days = ref<number>(14)
const usage = ref<LlmUsage | null>(null)
const loading = ref(false)

const totals = computed(() => usage.value?.totals)
const daily = computed(() => usage.value?.daily ?? [])

const successRate = computed(() => {
  const t = totals.value
  if (!t || !t.calls) return 0
  return Math.round((t.success / t.calls) * 1000) / 10
})

async function load() {
  loading.value = true
  try {
    usage.value = await api.llmUsage(days.value)
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error', { label: '重试', run: load })
  } finally {
    loading.value = false
  }
}

onMounted(load)

function pick(d: number) {
  if (days.value === d) return
  days.value = d
  load()
}

/* ---------- 图表 ---------- */
const metric = ref<'calls' | 'tokens'>('calls')

const maxValue = computed(() => {
  const vals = daily.value.map((d) => (metric.value === 'calls' ? d.calls : d.tokens))
  return Math.max(1, ...vals)
})

function barHeight(d: { calls: number; tokens: number }): string {
  const v = metric.value === 'calls' ? d.calls : d.tokens
  if (v <= 0) return '0%'
  // 最小 4%，否则 1 次调用在 30 天的图里完全看不见
  return `${Math.max(4, Math.round((v / maxValue.value) * 100))}%`
}

/** 30 根柱子下面不可能每个都标日期，隔几个标一个 */
const labelStep = computed(() => Math.ceil(daily.value.length / 8))

function shortDate(d: string): string {
  return d.slice(5).replace('-', '/')
}

/** createdAt 是「最近一次调用」，没有就是 null */
function lastCallText(): string {
  const t = totals.value
  if (!t?.lastCallAt) return '—'
  const d = new Date(t.lastCallAt)
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '—'
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getMonth() + 1} 月 ${d.getDate()} 日 ${p(d.getHours())}:${p(d.getMinutes())}`
}

function fmtNum(n: number | undefined): string {
  return (n ?? 0).toLocaleString('zh-CN')
}
</script>

<template>
  <div>
    <div class="mt-4 flex flex-wrap items-center gap-2">
      <div class="flex items-center gap-1 rounded-lg border border-line bg-panel/40 p-0.5">
        <button
          v-for="r in RANGES"
          :key="r"
          type="button"
          class="h-[25px] rounded-md px-2.5 text-[11.5px] transition"
          :class="days === r ? 'bg-raised text-fg' : 'text-fg-subtle hover:text-fg-body'"
          @click="pick(r)"
        >
          近 {{ r }} 天
        </button>
      </div>
      <span class="text-[11px] text-fg-faint">口径不含连通性测试</span>
      <button
        type="button"
        :disabled="loading"
        class="ml-auto h-[27px] rounded-lg border border-line bg-canvas px-2.5 text-[11.5px] text-fg-body transition hover:border-line-strong hover:text-fg disabled:text-fg-subtle"
        @click="load"
      >
        {{ loading ? '统计中…' : '刷新' }}
      </button>
    </div>

    <div v-if="loading && !usage" class="mt-3 h-24 animate-pulse rounded-xl border border-line bg-panel/50" />

    <template v-else-if="usage">
      <!-- 指标卡 -->
      <div class="mt-3 grid gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
        <div class="rounded-xl border border-line bg-panel/40 px-3.5 py-3">
          <p class="text-[10.5px] uppercase tracking-[0.08em] text-fg-subtle">调用次数</p>
          <p class="mt-1 text-[20px] font-semibold leading-none text-fg">{{ fmtNum(totals?.calls) }}</p>
          <p class="mt-1.5 text-[10.5px] text-fg-subtle">
            失败 <span :class="totals?.failed ? 'text-danger' : ''">{{ fmtNum(totals?.failed) }}</span>
            · 测试 {{ fmtNum(totals?.testCalls) }} 次
          </p>
        </div>

        <div class="rounded-xl border border-line bg-panel/40 px-3.5 py-3">
          <p class="text-[10.5px] uppercase tracking-[0.08em] text-fg-subtle">成功率</p>
          <p
            class="mt-1 text-[20px] font-semibold leading-none"
            :class="!totals?.calls ? 'text-fg' : successRate >= 95 ? 'text-success' : successRate >= 80 ? 'text-warning' : 'text-danger'"
          >
            {{ totals?.calls ? `${successRate}%` : '—' }}
          </p>
          <p class="mt-1.5 text-[10.5px] text-fg-subtle">成功 {{ fmtNum(totals?.success) }} 次</p>
        </div>

        <div class="rounded-xl border border-line bg-panel/40 px-3.5 py-3">
          <p class="text-[10.5px] uppercase tracking-[0.08em] text-fg-subtle">平均延迟</p>
          <p class="mt-1 text-[20px] font-semibold leading-none text-fg">
            {{ totals?.calls ? `${fmtNum(totals?.avgLatencyMs)}ms` : '—' }}
          </p>
          <p class="mt-1.5 text-[10.5px] text-fg-subtle">最慢 {{ fmtNum(totals?.maxLatencyMs) }}ms</p>
        </div>

        <div class="rounded-xl border border-line bg-panel/40 px-3.5 py-3">
          <p class="text-[10.5px] uppercase tracking-[0.08em] text-fg-subtle">Token 总量</p>
          <p class="mt-1 text-[20px] font-semibold leading-none text-fg">{{ fmtNum(totals?.totalTokens) }}</p>
          <p class="mt-1.5 text-[10.5px] text-fg-subtle">
            入 {{ fmtNum(totals?.promptTokens) }} · 出 {{ fmtNum(totals?.completionTokens) }}
          </p>
        </div>
      </div>

      <!-- 趋势 -->
      <div class="mt-2.5 rounded-xl border border-line bg-panel/40 px-3.5 py-3">
        <div class="flex items-center gap-2">
          <p class="text-[12px] font-medium text-fg">每日趋势</p>
          <div class="ml-auto flex items-center gap-1 rounded-md border border-line bg-canvas p-0.5">
            <button
              type="button"
              class="h-[22px] rounded px-2 text-[11px] transition"
              :class="metric === 'calls' ? 'bg-raised text-fg' : 'text-fg-subtle hover:text-fg-body'"
              @click="metric = 'calls'"
            >
              调用次数
            </button>
            <button
              type="button"
              class="h-[22px] rounded px-2 text-[11px] transition"
              :class="metric === 'tokens' ? 'bg-raised text-fg' : 'text-fg-subtle hover:text-fg-body'"
              @click="metric = 'tokens'"
            >
              Token
            </button>
          </div>
        </div>

        <div class="mt-3 flex h-[112px] items-end gap-[3px]">
          <div
            v-for="d in daily"
            :key="d.date"
            class="group relative flex h-full min-w-0 flex-1 flex-col justify-end"
            :title="`${d.date}\n调用 ${d.calls} 次 · 失败 ${d.failed} 次 · ${d.tokens} tokens`"
          >
            <div
              class="w-full rounded-t-[3px] transition-colors"
              :class="d.failed ? 'bg-rose-400/70 group-hover:bg-rose-400' : 'bg-violet-500/55 group-hover:bg-violet-500'"
              :style="{ height: barHeight(d) }"
            />
          </div>
        </div>

        <div class="mt-1.5 flex gap-[3px]">
          <div v-for="(d, i) in daily" :key="d.date" class="min-w-0 flex-1 text-center">
            <span v-if="i % labelStep === 0 || i === daily.length - 1" class="font-mono text-[9.5px] text-fg-faint">
              {{ shortDate(d.date) }}
            </span>
          </div>
        </div>

        <p class="mt-2 text-[10.5px] text-fg-subtle">
          最近调用 {{ lastCallText() }} · 红色柱表示当天有失败
        </p>
      </div>

      <!-- 按模型 -->
      <div class="mt-2.5 rounded-xl border border-line bg-panel/40 px-3.5 py-3">
        <p class="text-[12px] font-medium text-fg">按模型分布</p>

        <p v-if="!usage.models.length" class="mt-2 text-[11.5px] text-fg-subtle">
          这段时间还没有调用。跑一次技能之后再看。
        </p>

        <ul v-else class="mt-2 space-y-1.5">
          <li v-for="m in usage.models" :key="`${m.provider}/${m.model}`" class="flex items-center gap-3">
            <div class="min-w-0 flex-1">
              <p class="flex items-baseline gap-2">
                <span class="truncate font-mono text-[11.5px] text-fg-body">{{ m.model }}</span>
                <span class="shrink-0 text-[10px] text-fg-faint">{{ m.provider }}</span>
              </p>
              <div class="mt-1 h-[3px] overflow-hidden rounded-full bg-raised">
                <div
                  class="h-full rounded-full"
                  :class="m.failed ? 'bg-rose-400' : 'bg-violet-500/70'"
                  :style="{ width: `${Math.max(3, Math.round((m.calls / (totals?.calls || 1)) * 100))}%` }"
                />
              </div>
            </div>
            <span class="shrink-0 text-right text-[10.5px] tabular-nums text-fg-subtle">
              {{ fmtNum(m.calls) }} 次 · {{ fmtNum(m.tokens) }} tok · {{ fmtNum(m.avgLatencyMs) }}ms
            </span>
          </li>
        </ul>
      </div>
    </template>
  </div>
</template>
