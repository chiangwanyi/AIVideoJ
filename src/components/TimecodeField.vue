<script setup lang="ts">
import { ref, watch } from 'vue'
import { formatTimecode, parseTimecode } from '../lib/format'

/**
 * 时间码输入框。显示 00:03.480，失焦或回车时解析回秒。
 * 解析不出来就恢复成当前值，不弹错误 —— 时间轴上差一点点是常态，没必要教育用户。
 */
const props = defineProps<{
  modelValue: number
  /** 上限，通常是片长 */
  max?: number
  disabled?: boolean
}>()

const emit = defineEmits<{ 'update:modelValue': [number] }>()

const focused = ref(false)
const text = ref(formatTimecode(props.modelValue))

watch(
  () => props.modelValue,
  (v) => {
    if (!focused.value) text.value = formatTimecode(v)
  },
)

function commit() {
  const parsed = parseTimecode(text.value)
  if (parsed === null) {
    text.value = formatTimecode(props.modelValue)
    return
  }
  const max = props.max ?? Number.POSITIVE_INFINITY
  const clamped = Math.min(Math.max(parsed, 0), max)
  text.value = formatTimecode(clamped)
  emit('update:modelValue', clamped)
}
</script>

<template>
  <input
    v-model="text"
    type="text"
    inputmode="decimal"
    spellcheck="false"
    :disabled="disabled"
    class="w-full rounded-md border border-line bg-panel px-2 py-[6px] font-mono text-[12px] text-fg outline-none transition focus:border-violet-500/60 focus:bg-panel disabled:bg-raised disabled:text-fg-subtle"
    @focus="focused = true"
    @blur="focused = false; commit()"
    @keydown.enter.prevent="commit()"
    @keydown.stop
  />
</template>
