<script setup lang="ts">
import type { MAction } from './actions'
import MSheet from './MSheet.vue'

defineProps<{
  open: boolean
  title?: string
  actions: MAction[]
}>()

const emit = defineEmits<{ close: []; pick: [key: string] }>()
</script>

<template>
  <MSheet :open="open" :title="title" @close="emit('close')">
    <div class="flex flex-col gap-1.5">
      <button
        v-for="a in actions"
        :key="a.key"
        type="button"
        :data-locked="a.disabled || undefined"
        class="flex w-full items-center gap-3 rounded-xl border border-line bg-canvas/60 px-4 py-3.5 text-left active:bg-raised"
        :class="a.disabled ? 'opacity-60' : ''"
        @click="emit('pick', a.key)"
      >
        <span class="min-w-0 flex-1">
          <span
            class="block text-[15px]"
            :class="a.danger ? 'text-danger' : a.disabled ? 'text-fg-muted' : 'text-fg'"
          >
            {{ a.label }}
          </span>
          <span v-if="a.hint" class="mt-0.5 block text-[11.5px] leading-relaxed text-fg-subtle">{{ a.hint }}</span>
        </span>
        <span
          v-if="a.badge"
          class="shrink-0 rounded-full border border-line bg-soft px-2 py-0.5 text-[10.5px] text-fg-subtle"
        >
          {{ a.badge }}
        </span>
        <svg class="shrink-0 text-fg-faint" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
          <path d="M9 5l7 7-7 7" />
        </svg>
      </button>
    </div>

    <template #footer>
      <button
        type="button"
        class="h-11 w-full rounded-xl border border-line bg-raised/60 text-[14.5px] text-fg active:bg-raised"
        @click="emit('close')"
      >
        取消
      </button>
    </template>
  </MSheet>
</template>
