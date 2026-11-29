<script setup lang="ts">
import { onUnmounted, watch } from 'vue'

/**
 * 移动端底部抽屉。桌面的居中弹窗在手机上会被键盘顶飞、按钮够不到，
 * 一律改用从底部升起、内部滚动的抽屉。
 */
const props = defineProps<{
  open: boolean
  title?: string
  desc?: string
}>()

const emit = defineEmits<{ close: [] }>()

let locked = false

function lockBody(on: boolean) {
  if (on === locked) return
  locked = on
  document.body.style.overflow = on ? 'hidden' : ''
}

watch(
  () => props.open,
  (open) => lockBody(open),
  { immediate: true },
)

onUnmounted(() => lockBody(false))
</script>

<template>
  <Teleport to="body">
    <Transition name="m-fade">
      <div
        v-if="open"
        class="fixed inset-0 z-40 bg-black/60 backdrop-blur-[2px]"
        @click="emit('close')"
      />
    </Transition>

    <Transition name="m-sheet">
      <div
        v-if="open"
        class="fixed inset-x-0 bottom-0 z-50 flex max-h-[88vh] flex-col overflow-hidden rounded-t-2xl border-t border-line bg-panel shadow-[0_-20px_60px_-16px_rgba(0,0,0,.85)]"
        role="dialog"
        aria-modal="true"
      >
        <div class="shrink-0 px-4 pb-2 pt-2.5">
          <div class="mx-auto mb-2.5 h-1 w-9 rounded-full bg-line-strong" />
          <div class="flex items-start gap-3">
            <div class="min-w-0 flex-1">
              <h2 v-if="title" class="text-[16px] font-medium text-fg">{{ title }}</h2>
              <p v-if="desc" class="mt-1 text-[12.5px] leading-relaxed text-fg-subtle">{{ desc }}</p>
            </div>
            <button
              type="button"
              class="-mr-1 grid size-9 shrink-0 place-items-center rounded-full text-fg-subtle active:bg-soft"
              aria-label="关闭"
              @click="emit('close')"
            >
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
                <path d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
          </div>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pb-[calc(env(safe-area-inset-bottom)+14px)]">
          <slot />
        </div>

        <div
          v-if="$slots.footer"
          class="shrink-0 border-t border-line px-4 pb-[calc(env(safe-area-inset-bottom)+12px)] pt-3"
        >
          <slot name="footer" />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
