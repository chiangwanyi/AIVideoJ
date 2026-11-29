<script setup lang="ts">
import { closeToast, toasts, type ToastKind } from '../lib/toast'

const DOT: Record<ToastKind, string> = {
  success: 'bg-success',
  error: 'bg-danger',
  info: 'bg-brand',
}
</script>

<template>
  <div class="pointer-events-none fixed inset-x-0 top-3 z-[60] flex flex-col items-center gap-2 px-4">
    <TransitionGroup
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="-translate-y-2 scale-95 opacity-0"
      leave-active-class="transition duration-150 ease-in"
      leave-to-class="opacity-0"
    >
      <div
        v-for="t in toasts"
        :key="t.id"
        role="status"
        class="pointer-events-auto flex max-w-[min(560px,90vw)] cursor-pointer items-start gap-2.5 rounded-2xl border border-line bg-panel/95 px-3.5 py-2.5 text-[12.5px] leading-relaxed text-fg-body shadow-xl shadow-black/25 backdrop-blur-md"
        @click="closeToast(t.id)"
      >
        <span class="mt-[6px] size-1.5 shrink-0 rounded-full" :class="DOT[t.kind]" />
        <span class="min-w-0 whitespace-pre-wrap break-words">{{ t.text }}</span>
        <button
          v-if="t.action"
          type="button"
          class="ml-1 shrink-0 rounded-full border border-line px-2 py-0.5 text-[11.5px] text-fg transition hover:bg-soft"
          @click.stop="t.action.run(); closeToast(t.id)"
        >
          {{ t.action.label }}
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
