<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = defineProps<{
  open: boolean
  busy?: boolean
  error?: string
}>()

const emit = defineEmits<{
  close: []
  submit: [payload: { name: string; content: string }]
}>()

const name = ref('')
const content = ref('')
const localError = ref('')
const textarea = ref<HTMLTextAreaElement | null>(null)

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    name.value = ''
    content.value = ''
    localError.value = ''
    await nextTick()
    textarea.value?.focus()
  },
)

function submit() {
  if (!content.value.trim()) {
    localError.value = '文本内容不能为空'
    return
  }
  localError.value = ''
  emit('submit', { name: name.value.trim(), content: content.value })
}
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="open" class="fixed inset-0 z-40 bg-canvas/70 backdrop-blur-[2px]" @click="emit('close')" />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open"
        class="fixed left-1/2 top-1/2 z-50 w-[min(560px,94vw)] -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-xl border border-line bg-panel shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)] max-sm:top-[6vh] max-sm:max-h-[88dvh] max-sm:translate-y-0"
        role="dialog"
        aria-modal="true"
        @keydown.esc="emit('close')"
      >
        <div class="flex items-center gap-2 border-b border-line px-4 py-3">
          <h2 class="text-[13px] font-medium text-fg">新建文本资源</h2>
          <button
            type="button"
            class="ml-auto grid size-6 place-items-center rounded-md text-fg-subtle transition hover:bg-soft hover:text-fg"
            aria-label="关闭"
            @click="emit('close')"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </button>
        </div>

        <form class="space-y-3 px-4 py-4" @submit.prevent="submit">
          <label class="block">
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">名称</span>
            <input
              v-model="name"
              maxlength="80"
              placeholder="例：分镜提示词 / 旁白文案"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12.5px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
            />
          </label>

          <label class="block">
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">
              内容 <span class="text-brand">*</span>
            </span>
            <textarea
              ref="textarea"
              v-model="content"
              rows="10"
              placeholder="粘贴提示词、旁白、字幕稿…"
              class="w-full resize-y rounded-lg border border-line bg-canvas px-2.5 py-2 font-mono text-[11.5px] leading-relaxed text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
            />
          </label>

          <p class="text-[11px] text-fg-subtle">会存成 .txt，落在该项目的资源目录里，可被后续分镜引用。</p>

          <p
            v-if="localError || error"
            class="rounded-md border border-rose-500/30 bg-rose-500/10 px-2.5 py-1.5 text-[11.5px] text-danger"
          >
            {{ localError || error }}
          </p>

          <div class="flex justify-end gap-2 pt-1">
            <button
              type="button"
              class="h-[30px] rounded-lg border border-line bg-raised/60 px-3 text-[12.5px] text-fg transition hover:bg-raised"
              @click="emit('close')"
            >
              取消
            </button>
            <button
              type="submit"
              :disabled="busy"
              class="h-[30px] rounded-lg bg-violet-600 px-3.5 text-[12.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
            >
              {{ busy ? '保存中…' : '保存文本' }}
            </button>
          </div>
        </form>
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
