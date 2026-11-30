<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { LLM_PROVIDERS, providerPreset } from '../lib/llm'
import type { LlmConfig, LlmConfigInput } from '../lib/types'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  config?: LlmConfig | null
  submitting?: boolean
  error?: string
}>()

const emit = defineEmits<{ close: []; submit: [payload: LlmConfigInput] }>()

const name = ref('')
const provider = ref('deepseek')
const baseUrl = ref('')
const apiKey = ref('')
const model = ref('')
const temperature = ref('0.7')
const maxTokens = ref('2048')
const clearKey = ref(false)
const localError = ref('')
const nameInput = ref<HTMLInputElement | null>(null)

const isEdit = () => props.mode === 'edit'
const preset = computed(() => providerPreset(provider.value))
const needsKey = computed(() => preset.value?.needsKey ?? true)

const keyPlaceholder = computed(() => {
  if (isEdit() && props.config?.hasKey) return `已保存 ${props.config.keyHint}，留空不修改`
  return needsKey.value ? '粘贴 API Key' : '本地模型可留空'
})

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    if (props.mode === 'edit' && props.config) {
      name.value = props.config.name
      provider.value = props.config.provider
      baseUrl.value = props.config.baseUrl
      model.value = props.config.model
      temperature.value = String(props.config.temperature)
      maxTokens.value = String(props.config.maxTokens)
      apiKey.value = ''
      clearKey.value = false
    } else {
      const first = LLM_PROVIDERS[0]
      name.value = ''
      provider.value = first.key
      baseUrl.value = first.baseUrl
      model.value = first.model
      temperature.value = '0.7'
      maxTokens.value = '2048'
      apiKey.value = ''
      clearKey.value = false
    }
    localError.value = ''
    await nextTick()
    nameInput.value?.focus()
  },
)

/** 切服务商时把地址和模型带过去，但别覆盖用户手填的内容 */
function onProviderChange() {
  const p = providerPreset(provider.value)
  if (!p) return
  const prev = LLM_PROVIDERS.find((x) => x.baseUrl && x.baseUrl === baseUrl.value)
  const untouched = !baseUrl.value.trim() || prev !== undefined
  if (untouched) {
    baseUrl.value = p.baseUrl
    if (!model.value.trim() || LLM_PROVIDERS.some((x) => x.model === model.value)) {
      model.value = p.model
    }
  }
  if (!name.value.trim()) name.value = p.key === 'custom' ? '' : p.label
}

function submit() {
  const n = name.value.trim()
  if (!n) {
    localError.value = '配置名称不能为空'
    return
  }
  const url = baseUrl.value.trim()
  if (!/^https?:\/\//i.test(url)) {
    localError.value = '接口地址必须以 http:// 或 https:// 开头'
    return
  }
  const m = model.value.trim()
  if (!m) {
    localError.value = '模型名不能为空'
    return
  }
  const temp = Number(temperature.value)
  if (!Number.isFinite(temp) || temp < 0 || temp > 2) {
    localError.value = 'temperature 需在 0 ~ 2 之间'
    return
  }
  const mt = Number(maxTokens.value)
  if (!Number.isInteger(mt) || mt < 0 || mt > 32768) {
    localError.value = 'maxTokens 需为 0 ~ 32768 的整数'
    return
  }
  localError.value = ''
  emit('submit', {
    name: n,
    provider: provider.value,
    baseUrl: url,
    model: m,
    temperature: temp,
    maxTokens: mt,
    ...(apiKey.value.trim() ? { apiKey: apiKey.value.trim() } : {}),
    ...(clearKey.value ? { clearKey: true } : {}),
  })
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
        class="fixed left-1/2 top-1/2 z-50 max-h-[90dvh] w-[min(520px,94vw)] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-xl border border-line bg-panel shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)] max-sm:top-[4vh] max-sm:translate-y-0"
        role="dialog"
        aria-modal="true"
        @keydown.esc="emit('close')"
      >
        <div class="flex items-center gap-2 border-b border-line px-4 py-3">
          <h2 class="text-[13px] font-medium text-fg">{{ isEdit() ? '编辑模型配置' : '接入大模型' }}</h2>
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
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">服务商</span>
            <select
              v-model="provider"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12.5px] text-fg outline-none transition focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
              @change="onProviderChange"
            >
              <option v-for="p in LLM_PROVIDERS" :key="p.key" :value="p.key">{{ p.label }}</option>
            </select>
            <span v-if="preset?.hint" class="mt-1 block text-[10.5px] text-fg-subtle">{{ preset.hint }}</span>
          </label>

          <label class="block">
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">
              配置名称 <span class="text-brand">*</span>
            </span>
            <input
              ref="nameInput"
              v-model="name"
              maxlength="60"
              placeholder="例：DeepSeek 主力 / Kimi 备用"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 text-[12.5px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
            />
          </label>

          <label class="block">
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">
              接口地址 <span class="text-brand">*</span>
            </span>
            <input
              v-model="baseUrl"
              spellcheck="false"
              placeholder="https://api.deepseek.com/v1"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 font-mono text-[12px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
            />
            <span class="mt-1 block text-[10.5px] text-fg-subtle">
              给到 /v1 就行，也接受直接贴完整的 /chat/completions
            </span>
          </label>

          <label class="block">
            <span class="mb-1.5 block text-[11.5px] text-fg-muted">
              API Key
              <span v-if="!needsKey" class="text-fg-subtle">（本地模型通常不需要）</span>
            </span>
            <input
              v-model="apiKey"
              type="password"
              autocomplete="off"
              spellcheck="false"
              :disabled="clearKey"
              :placeholder="keyPlaceholder"
              class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 font-mono text-[12px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15 disabled:opacity-50"
            />
            <label v-if="isEdit() && config?.hasKey" class="mt-1 flex items-center gap-1.5 text-[10.5px] text-fg-subtle">
              <input v-model="clearKey" type="checkbox" class="size-3 accent-violet-500" />
              清除已保存的密钥（变成无鉴权调用）
            </label>
          </label>

          <div class="grid grid-cols-2 gap-2.5">
            <label class="block">
              <span class="mb-1.5 block text-[11.5px] text-fg-muted">模型名 <span class="text-brand">*</span></span>
              <input
                v-model="model"
                spellcheck="false"
                placeholder="deepseek-chat"
                class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 font-mono text-[12px] text-fg outline-none transition placeholder:text-fg-subtle focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
              />
            </label>
            <div class="grid grid-cols-2 gap-2.5">
              <label class="block">
                <span class="mb-1.5 block text-[11.5px] text-fg-muted">temperature</span>
                <input
                  v-model="temperature"
                  inputmode="decimal"
                  class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 font-mono text-[12px] text-fg outline-none transition focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
                />
              </label>
              <label class="block">
                <span class="mb-1.5 block text-[11.5px] text-fg-muted">maxTokens</span>
                <input
                  v-model="maxTokens"
                  inputmode="numeric"
                  class="w-full rounded-lg border border-line bg-canvas px-2.5 py-2 font-mono text-[12px] text-fg outline-none transition focus:border-violet-500/60 focus:ring-2 focus:ring-violet-500/15"
                />
              </label>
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
              {{ submitting ? '保存中…' : isEdit() ? '保存' : '添加配置' }}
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
