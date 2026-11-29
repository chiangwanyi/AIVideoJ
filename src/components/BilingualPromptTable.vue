<script setup lang="ts">
import { computed, nextTick, ref, watchEffect } from 'vue'

/**
 * T2VA 提示词的「中英对照」表：英文一句一行，右边同一位置就是那一句的中文。
 *
 * 为什么不用两个 textarea / 两个滚动容器：
 *   两个独立滚动容器想「同步滚动」只能互相追 scrollTop，必然慢一帧，
 *   而且 A 滚动触发 B、B 再回喂 A 的 scroll 事件容易抖。
 *   这里的英文句与中文行本来就一一对应，直接把它们放在**同一个滚动容器的同一行**里，
 *   同步滚动就是布局的副产品 —— 零监听、零误差，滚多快都不会错位。
 *
 * 中文单元格用 contenteditable(plaintext-only)：想改哪句改哪句。
 * 回写**严格按行号**替换（第 i 句 ⟷ 第 i 行），中间的空白行也当成一行占位显示。
 * 这点很要紧：如果展示层把空行过滤掉、却又按「第几个可见行」回写，
 * 那么在第 2 句补内容时会覆盖掉第 3 句 —— 静默的数据损坏，比报错糟得多。
 */
const props = withDefaults(
  defineProps<{
    /** 英文句子，已按句号切好一句一行 */
    enLines: string[]
    /** 中文译文整段文本，第 i 行对应第 i 句 */
    zhText: string
    editable?: boolean
  }>(),
  { editable: true },
)

const emit = defineEmits<{ (e: 'update:zhText', v: string): void }>()

/** 行号即句号：空行保留为占位行，不顺移、不过滤 */
const zhLines = computed(() => props.zhText.split('\n'))

const rows = computed(() =>
  Array.from({ length: Math.max(props.enLines.length, zhLines.value.length) }, (_, i) => ({
    no: i + 1,
    en: props.enLines[i] ?? '',
    zh: (zhLines.value[i] ?? '').trim(),
  })),
)

const empty = computed(() => rows.value.length === 0)

const filled = computed(() => rows.value.filter((r) => r.zh).length)

/**
 * 只要中文行数超过英文句数，就说明译文里多出了英文没有的行 —— 那些行会去挤后面的位置，
 * 从那里开始整表错位。中文比英文少只是还没译完，不算错位，所以不告警。
 */
const overflowRows = computed(() =>
  props.enLines.length > 0 ? Math.max(0, zhLines.value.length - props.enLines.length) : 0,
)

const zhFill = computed(() => {
  if (!props.enLines.length) return 0
  return Math.min(1, filled.value / props.enLines.length)
})

/* ---------- contenteditable：DOM 文本单向写入，避开正在输入的单元格 ---------- */

const boxRef = ref<HTMLElement | null>(null)

function cellAt(i: number): HTMLElement | null {
  return boxRef.value?.querySelector<HTMLElement>(`.prompt-zh[data-row="${i}"]`) ?? null
}

watchEffect(() => {
  const snapshot = rows.value
  void nextTick(() => {
    for (const row of snapshot) {
      const el = cellAt(row.no - 1)
      // 聚焦中的单元格交给浏览器管，回写 props 时不能打断光标
      if (!el || document.activeElement === el) continue
      if (el.innerText !== row.zh) el.textContent = row.zh
    }
  })
})

function onInput(i: number, ev: Event) {
  commit(i, (ev.currentTarget as HTMLElement).innerText)
}

function onBlur(i: number, ev: FocusEvent) {
  commit(i, (ev.currentTarget as HTMLElement).innerText)
}

/** 一句一行是要维持的结构，回车不新增行 */
function onKeydown(ev: KeyboardEvent) {
  if (ev.key === 'Enter') ev.preventDefault()
}

/**
 * 粘贴一律落成纯文本。否则从 Word / 网页粘一段带样式的文字进来，
 * 单元格里会塞进 span/style 脏节点，回写 innerText 时被抹平、光标也会跳。
 * 用 execCommand 是为了保住撤销栈 —— 它虽被标废弃，各浏览器仍在正常实现。
 */
function onPaste(ev: ClipboardEvent) {
  ev.preventDefault()
  const flat = (ev.clipboardData?.getData('text/plain') ?? '').replace(/\s+/g, ' ').trim()
  if (!flat) return
  document.execCommand('insertText', false, flat)
}

/** 第 i 句只改第 i 行，缺行就补齐空行占位，绝不动别的行 */
function commit(i: number, raw: string) {
  const text = raw.replace(/\s+/g, ' ').trim()
  const lines = [...zhLines.value]
  while (lines.length <= i) lines.push('')
  if (lines[i].trim() === text) return
  lines[i] = text
  // 末尾的空行没有信息量，落库前收掉（后端本也会 TrimSpace）
  while (lines.length && !lines[lines.length - 1].trim()) lines.pop()
  emit('update:zhText', lines.join('\n'))
}
</script>

<template>
  <div class="overflow-hidden rounded-lg border border-line bg-canvas/60">
    <!-- 表头：粘在滚动容器顶部，滚到第 20 句也知道左边是英文右边是中文 -->
    <div
      class="prompt-head grid grid-cols-[2.25rem_minmax(0,1fr)_minmax(0,1fr)] gap-x-2.5 border-b border-line bg-panel/85 px-2.5 py-1.5 backdrop-blur"
    >
      <span class="text-right font-mono text-[10px] leading-4 text-fg-faint">#</span>
      <span class="text-[10.5px] leading-4 text-fg-subtle">
        英文 · 按句号切句
        <span class="ml-1 font-mono text-[10px] text-fg-faint">{{ enLines.length }}</span>
      </span>
      <span class="text-[10.5px] leading-4 text-fg-subtle">
        中文 · 逐句对齐，可直接改
        <span class="ml-1 font-mono text-[10px] text-fg-faint">{{ filled }}/{{ enLines.length || 0 }}</span>
      </span>
    </div>

    <p
      v-if="overflowRows"
      class="border-b border-line bg-amber-500/[0.07] px-2.5 py-1 text-[10.5px] leading-relaxed text-warning"
    >
      译文比英文多出 {{ overflowRows }} 行，多出来的行会挤掉后面的对应关系 —— 点右上「译成中文」重译一次通常能对齐。
    </p>

    <div ref="boxRef" class="prompt-pairs h-[380px] resize-y overflow-y-auto">
      <p v-if="empty" class="px-2.5 py-3 text-[11.5px] leading-relaxed text-fg-subtle">
        「英文原文」里填了内容，这里会按句号自动断行。
      </p>

      <div
        v-for="(row, i) in rows"
        :key="row.no"
        class="prompt-pair grid grid-cols-[2.25rem_minmax(0,1fr)_minmax(0,1fr)] gap-x-2.5 border-b border-line/50 px-2.5 py-2 last:border-b-0"
      >
        <span class="select-none pt-0.5 text-right font-mono text-[10px] leading-[19px] text-fg-faint">
          {{ row.no }}
        </span>

        <p class="min-w-0 whitespace-pre-wrap break-words font-mono text-[12px] leading-relaxed text-fg-body">
          <template v-if="row.en">{{ row.en }}</template>
          <span v-else class="italic text-fg-faint">（原文缺这一句）</span>
        </p>

        <div
          v-if="editable"
          contenteditable="plaintext-only"
          spellcheck="false"
          :data-row="i"
          class="prompt-zh min-w-0 whitespace-pre-wrap break-words rounded border-l border-line/70 py-0 pl-2.5 pr-1 text-[12.5px] leading-relaxed text-fg outline-none transition focus:border-violet-500/50 focus:bg-violet-500/[0.08]"
          :data-empty="row.zh ? '' : '点这里补一句中文'"
          @input="onInput(i, $event)"
          @blur="onBlur(i, $event)"
          @keydown="onKeydown"
          @paste="onPaste"
        />
        <p
          v-else
          class="min-w-0 whitespace-pre-wrap break-words border-l border-line/70 pl-2.5 text-[12.5px] leading-relaxed text-fg"
        >
          {{ row.zh }}
        </p>
      </div>
    </div>

    <!-- 底部进度：替换成「译了几成」比单看两个数字直观 -->
    <div class="flex items-center gap-2 border-t border-line bg-panel/40 px-2.5 py-1">
      <div class="h-0.5 w-16 overflow-hidden rounded-full bg-soft-strong">
        <div
          class="h-full rounded-full transition-[width] duration-200"
          :class="overflowRows ? 'bg-warning' : 'bg-brand'"
          :style="{ width: `${Math.round(zhFill * 100)}%` }"
        />
      </div>
      <span class="font-mono text-[10px] text-fg-faint">
        {{ filled }}/{{ enLines.length || 0 }} 句已译
      </span>
      <span class="ml-auto hidden text-[10px] text-fg-faint sm:block">整表同一容器滚动 · 两侧不会错位</span>
    </div>
  </div>
</template>

<style scoped>
.prompt-zh:empty::before {
  content: attr(data-empty);
  color: var(--c-fg-faint);
  font-style: italic;
}

/* 悬停整行一起提亮：横向看同一句到底对没对上，眼睛不用来回找 */
.prompt-pair:hover {
  background-color: var(--c-soft);
}

/*
 * 窄屏（比如把窗口拖到 700px 以下）改成一列：英文在前、中文在后、序号退到行首，
 * 三列硬挤在 500px 里两边都只剩十几个字，一行能折成七八行，反而没法读。
 */
@media (max-width: 700px) {
  .prompt-head {
    grid-template-columns: 2.25rem minmax(0, 1fr);
  }
  .prompt-head > span:last-child {
    display: none;
  }
  .prompt-pair {
    grid-template-columns: 2.25rem minmax(0, 1fr);
    row-gap: 0.25rem;
  }
  .prompt-pair > :last-child {
    grid-column: 2;
    border-left: 0;
    padding-left: 0;
  }
}
</style>