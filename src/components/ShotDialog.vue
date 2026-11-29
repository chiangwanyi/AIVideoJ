<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { RATIOS, type CreateShotInput, type Ratio, type Shot } from '../lib/types'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  shot?: Shot | null
  defaultRatio: Ratio
  submitting?: boolean
  error?: string
}>()

const emit = defineEmits<{ close: []; submit: [payload: CreateShotInput] }>()

const name = ref('')
const prompt = ref('')
const ratio = ref<Ratio>('16:9')
const duration = ref('')
const note = ref('')
const localError = ref('')
const nameInput = ref<HTMLInputElement | null>(null)

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    if (props.mode === 'edit' && props.shot) {
      name.value = props.shot.name
      prompt.value = props.shot.prompt
      ratio.value = (RATIOS as readonly string[]).includes(props.shot.ratio) ? props.shot.ratio : props.defaultRatio
      duration.value = props.shot.durationSec > 0 ? String(Number(props.shot.durationSec.toFixed(2))) : ''
      note.value = props.shot.note
    } else {
      name.value = ''
      prompt.value = ''
      ratio.value = props.defaultRatio
      duration.value = ''
      note.value = ''
    }
    localError.value = ''
    await nextTick()
    nameInput.value?.focus()
  },
)

function submit() {
  const n = name.value.trim()
  if (!n) {
    localError.value = '镜头名称不能为空'
    return
  }
  if (n.length > 80) {
    localError.value = '镜头名称不能超过 80 字'
    return
  }
  if (prompt.value.trim().length > 2000) {
    localError.value = '提示词不能超过 2000 字'
    return
  }

  let sec = 0
  if (duration.value.trim()) {
    const v = Number(duration.value)
    if (!Number.isFinite(v) || v < 0 || v > 600) {
      localError.value = '计划时长只接受 0 ~ 600 秒'
      return
    }
    sec = v
  }

  localError.value = ''
  emit('submit', {
    name: n,
    prompt: prompt.value.trim(),
    ratio: ratio.value,
    durationSec: sec,
    note: note.value.trim(),
  })
}
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="open" class="fixed inset-0 z-40 bg-zinc-950/70 backdrop-blur-[2px]" @click="emit('close')" />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open"
        class="fixed left-1/2 top-1/2 z-50 flex max-h-[88vh] w-[min(520px,94vw)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-white/12 bg-zinc-900 shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)]"
        role="dialog"
        aria-modal="true"
        @keydown.esc="emit('close')"
      >
        <div class="flex shrink-0 items-center gap-2 border-b border-white/[0.07] px-4 py-3">
          <h2 class="text-[13px] font-medium text-zinc-100">{{ mode === 'edit' ? '编辑镜头' : '新建镜头' }}</h2>
          <span class="text-[11px] text-zinc-500">镜头是成片的一个片段，顺序即成片顺序</span>
          <button
            type="button"
            class="ml-auto grid size-6 place-items-center rounded-md text-zinc-500 transition hover:bg-white/5 hover:text-zinc-200"
            aria-label="关闭"
            @click="emit('close')"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </button>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3.5">
          <label class="block">
            <span class="mb-1 block text-[11.5px] text-zinc-400">名称 <i class="text-violet-400">*</i></span>
            <input
              ref="nameInput"
              v-model="name"
              type="text"
              maxlength="80"
              placeholder="例如：雨夜港口横移"
              class="h-[32px] w-full rounded-lg border border-white/10 bg-zinc-950/80 px-2.5 text-[12.5px] text-zinc-100 outline-none transition placeholder:text-zinc-600 focus:border-violet-500/60"
              @keydown.enter.prevent="submit"
            />
          </label>

          <label class="mt-3 block">
            <span class="mb-1 block text-[11.5px] text-zinc-400">提示词</span>
            <textarea
              v-model="prompt"
              rows="4"
              maxlength="2000"
              placeholder="描述画面内容、镜头运动、光线与质感。接上工作流后这里会直接映射到模板字段。"
              class="w-full resize-y rounded-lg border border-white/10 bg-zinc-950/80 px-2.5 py-2 text-[12.5px] leading-relaxed text-zinc-100 outline-none transition placeholder:text-zinc-600 focus:border-violet-500/60"
            />
            <span class="mt-1 block text-right font-mono text-[10px] text-zinc-600">{{ prompt.length }} / 2000</span>
          </label>

          <div class="mt-3 grid grid-cols-2 gap-3">
            <div>
              <span class="mb-1 block text-[11.5px] text-zinc-400">画面比例</span>
              <div class="flex gap-0.5 rounded-lg border border-white/10 bg-zinc-950/80 p-0.5">
                <button
                  v-for="r in RATIOS"
                  :key="r"
                  type="button"
                  class="h-6 flex-1 rounded-md text-[11.5px] transition"
                  :class="ratio === r ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-500 hover:text-zinc-300'"
                  @click="ratio = r"
                >
                  {{ r }}
                </button>
              </div>
            </div>

            <label class="block">
              <span class="mb-1 block text-[11.5px] text-zinc-400">计划时长（秒）</span>
              <input
                v-model="duration"
                type="number"
                min="0"
                max="600"
                step="0.1"
                placeholder="留空表示不限"
                class="h-[32px] w-full rounded-lg border border-white/10 bg-zinc-950/80 px-2.5 text-[12.5px] text-zinc-100 outline-none transition placeholder:text-zinc-600 focus:border-violet-500/60"
              />
            </label>
          </div>

          <label class="mt-3 block">
            <span class="mb-1 block text-[11.5px] text-zinc-400">备注</span>
            <textarea
              v-model="note"
              rows="2"
              maxlength="500"
              placeholder="剪辑意图、转场、参考片等（可选）"
              class="w-full resize-y rounded-lg border border-white/10 bg-zinc-950/80 px-2.5 py-2 text-[12.5px] leading-relaxed text-zinc-100 outline-none transition placeholder:text-zinc-600 focus:border-violet-500/60"
            />
          </label>

          <p v-if="localError || error" class="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-2.5 py-2 text-[11.5px] text-rose-300">
            {{ localError || error }}
          </p>
        </div>

        <div class="flex shrink-0 justify-end gap-2 border-t border-white/[0.07] px-4 py-3">
          <button
            type="button"
            class="h-[30px] rounded-lg border border-white/10 bg-zinc-800/60 px-3 text-[12.5px] text-zinc-200 transition hover:bg-zinc-800"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            type="button"
            :disabled="submitting"
            class="h-[30px] rounded-lg bg-violet-600 px-3.5 text-[12.5px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:opacity-50"
            @click="submit"
          >
            {{ submitting ? '保存中…' : mode === 'edit' ? '保存' : '创建镜头' }}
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
