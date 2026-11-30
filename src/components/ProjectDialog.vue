<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { RATIOS, type Project, type Ratio } from '../lib/types'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  project?: Project | null
  submitting?: boolean
  error?: string
}>()

const emit = defineEmits<{
  close: []
  submit: [payload: { name: string; description: string; defaultRatio: Ratio }]
}>()

const name = ref('')
const description = ref('')
const ratio = ref<Ratio>('16:9')
const localError = ref('')
const nameInput = ref<HTMLInputElement | null>(null)

const isEdit = () => props.mode === 'edit'
const title = () => (isEdit() ? '编辑项目' : '新建项目')

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    if (isEdit() && props.project) {
      name.value = props.project.name
      description.value = props.project.description
      ratio.value = (RATIOS as readonly string[]).includes(props.project.defaultRatio)
        ? (props.project.defaultRatio as Ratio)
        : '16:9'
    } else {
      name.value = ''
      description.value = ''
      ratio.value = '16:9'
    }
    localError.value = ''
    await nextTick()
    nameInput.value?.focus()
  },
)

function submit() {
  const n = name.value.trim()
  if (!n) {
    localError.value = '项目名称不能为空'
    return
  }
  if (n.length > 80) {
    localError.value = '项目名称不能超过 80 字'
    return
  }
  if (description.value.trim().length > 200) {
    localError.value = '描述不能超过 200 字'
    return
  }
  localError.value = ''
  emit('submit', { name: n, description: description.value.trim(), defaultRatio: ratio.value })
}
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div
        v-if="open"
        class="fixed inset-0 z-40 bg-canvas/70 backdrop-blur-[2px]"
        @click="emit('close')"
      />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open"
        class="fixed left-1/2 top-1/2 z-50 w-[min(460px,92vw)] -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-xl border border-line bg-panel shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)] max-sm:top-[6vh] max-sm:max-h-[88dvh] max-sm:translate-y-0 max-sm:overflow-y-auto"
        role="dialog"
        aria-modal="true"
        @keydown.esc="emit('close')"
      >
        <div class="flex items-center gap-2 border-b border-line px-4 py-3">
          <h2 class="text-[13px] font-medium text-fg">{{ title() }}</h2>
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
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">
              项目名称 <span class="text-brand">*</span>
            </span>
            <input
              ref="nameInput"
              v-model="name"
              maxlength="80"
              placeholder="例：雾港 · 赛博短片"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12.5px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
            />
          </label>

          <label class="block">
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">一句话描述</span>
            <input
              v-model="description"
              maxlength="200"
              placeholder="这个片子要做什么"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12.5px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
            />
          </label>

          <div>
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">默认比例</span>
            <div class="flex gap-0.5 rounded-lg border border-line bg-canvas p-0.5">
              <button
                v-for="r in RATIOS"
                :key="r"
                type="button"
                class="h-6 flex-1 rounded-md text-[11.5px] transition"
                :class="
                  ratio === r
                    ? 'bg-raised text-fg shadow-sm'
                    : 'text-fg-subtle hover:text-fg-body'
                "
                @click="ratio = r"
              >
                {{ r }}
              </button>
            </div>
          </div>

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
              :disabled="submitting"
              class="h-[30px] rounded-lg bg-violet-600 px-3.5 text-[12.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
            >
              {{ submitting ? '保存中…' : isEdit() ? '保存' : '创建项目' }}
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
