<script setup lang="ts">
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
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="open" class="fixed inset-0 z-40 bg-canvas/70 backdrop-blur-[2px]" @click="emit('close')" />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open"
        class="fixed left-1/2 top-1/2 z-50 w-[min(380px,92vw)] -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-xl border border-line bg-panel p-4 shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)]"
        role="alertdialog"
        aria-modal="true"
      >
        <h2 class="text-[13px] font-medium text-fg">{{ title }}</h2>
        <p class="mt-1.5 text-[12px] leading-relaxed text-fg-muted">{{ message }}</p>

        <div class="mt-4 flex justify-end gap-2">
          <button
            type="button"
            class="h-[30px] rounded-lg border border-line bg-raised/60 px-3 text-[12.5px] text-fg transition hover:bg-raised"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            type="button"
            :disabled="busy"
            class="h-[30px] rounded-lg px-3.5 text-[12.5px] font-medium text-white transition disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
            :class="danger ? 'bg-rose-600 hover:bg-rose-500' : 'bg-violet-600 hover:bg-violet-500'"
            @click="emit('confirm')"
          >
            {{ busy ? '处理中…' : (confirmText ?? '确认') }}
          </button>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.12s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
