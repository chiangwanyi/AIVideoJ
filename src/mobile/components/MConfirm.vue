<script setup lang="ts">
import MSheet from './MSheet.vue'

defineProps<{
  open: boolean
  title: string
  message: string
  confirmText?: string
  danger?: boolean
  busy?: boolean
}>()

const emit = defineEmits<{ close: []; confirm: [] }>()
</script>

<template>
  <MSheet :open="open" :title="title" @close="emit('close')">
    <p class="pb-1 text-[13.5px] leading-relaxed text-fg-muted">{{ message }}</p>

    <template #footer>
      <div class="flex gap-2">
        <button
          type="button"
          class="h-11 flex-1 rounded-xl border border-line bg-raised/60 text-[14.5px] text-fg active:bg-raised"
          @click="emit('close')"
        >
          取消
        </button>
        <button
          type="button"
          :disabled="busy"
          class="h-11 flex-1 rounded-xl text-[14.5px] font-medium text-white transition disabled:bg-raised disabled:text-fg-subtle"
          :class="danger ? 'bg-rose-600 active:bg-rose-500' : 'bg-violet-600 active:bg-violet-500'"
          @click="emit('confirm')"
        >
          {{ busy ? '处理中…' : (confirmText ?? '确认') }}
        </button>
      </div>
    </template>
  </MSheet>
</template>
