<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { formatDuration, formatRelative } from '../lib/format'
import { SHOT_TYPE_META, type Resource, type Shot } from '../lib/types'

const props = defineProps<{
  open: boolean
  shot: Shot | null
  videos: Resource[]
  busy?: boolean
  error?: string
}>()

const emit = defineEmits<{
  close: []
  edit: []
  remove: []
  'add-take': [payload: { resourceId: number; seed: number | null; note: string }]
  'set-primary': [takeId: number]
  'remove-take': [takeId: number]
}>()

const form = reactive({ resourceId: '', seed: '', note: '' })
const seedError = computed(() =>
  form.seed.trim() && !/^\d+$/.test(form.seed.trim()) ? '种子只能是非负整数' : '',
)
const canAdd = computed(() => !!form.resourceId && !seedError.value)

watch(
  () => [props.open, props.shot?.id],
  () => {
    if (!props.open) return
    form.resourceId = ''
    form.seed = ''
    form.note = ''
  },
)

const primary = computed(() => props.shot?.takes.find((t) => t.isPrimary) ?? null)

const no = computed(() => (props.shot ? `SH${String(props.shot.position).padStart(2, '0')}` : ''))

/** 已经是该分镜候选的资源不再出现在下拉里，避免重复添加 */
const availableVideos = computed(() => {
  const used = new Set(props.shot?.takes.map((t) => t.resourceId) ?? [])
  return props.videos.filter((v) => !used.has(v.id))
})

const totalTakes = computed(() => props.shot?.takes.length ?? 0)

function addTake() {
  if (!canAdd.value) return
  const seed = form.seed.trim() ? Number(form.seed.trim()) : null
  emit('add-take', { resourceId: Number(form.resourceId), seed, note: form.note.trim() })
}
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="open" class="fixed inset-0 z-40 bg-canvas/70 backdrop-blur-[2px]" @click="emit('close')" />
    </Transition>

    <Transition name="fade">
      <div
        v-if="open && shot"
        class="fixed left-1/2 top-1/2 z-50 flex max-h-[88vh] w-[min(920px,94vw)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-line bg-panel shadow-[0_30px_80px_-20px_rgba(0,0,0,.95)]"
        role="dialog"
        aria-modal="true"
        @keydown.esc="emit('close')"
      >
        <div class="flex shrink-0 items-center gap-2 border-b border-line px-4 py-3">
          <span class="font-mono text-[11px] text-fg-subtle">{{ no }}</span>
          <h2 class="truncate text-[13px] font-medium text-fg">{{ shot.name }}</h2>
          <span
            class="shrink-0 rounded border px-1.5 py-px text-[10px]"
            :class="
              primary
                ? 'border-success/35 bg-success-soft text-success'
                : 'border-line bg-soft text-fg-muted'
            "
          >
            {{ primary ? '已出片' : '待生成' }}
          </span>

          <div class="ml-auto flex items-center gap-1">
            <button
              type="button"
              class="inline-flex h-[26px] items-center gap-1 rounded-md border border-line px-2 text-[11.5px] text-fg-body transition hover:bg-soft"
              @click="emit('edit')"
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M4 20h4L20 8l-4-4L4 16v4zM14 6l4 4" />
              </svg>
              编辑
            </button>
            <button
              type="button"
              class="inline-flex h-[26px] items-center gap-1 rounded-md border border-rose-500/25 px-2 text-[11.5px] text-danger transition hover:bg-rose-500/10"
              @click="emit('remove')"
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
                <path d="M5 7h14M10 7V5h4v2M8 7l.7 12h6.6L16 7" />
              </svg>
              删除
            </button>
            <button
              type="button"
              class="ml-1 grid size-6 place-items-center rounded-md text-fg-subtle transition hover:bg-soft hover:text-fg"
              aria-label="关闭"
              @click="emit('close')"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
                <path d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
          </div>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3.5">
          <p v-if="error" class="mb-3 rounded-lg border border-rose-500/30 bg-rose-500/[0.08] px-2.5 py-2 text-[11.5px] text-danger">
            {{ error }}
          </p>

          <div class="grid gap-4 md:grid-cols-[1.35fr_1fr]">
            <!-- 主版本预览 + 候选条 -->
            <div class="min-w-0">
              <div class="grid aspect-video place-items-center overflow-hidden rounded-lg border border-line bg-black">
                <video
                  v-if="primary"
                  :key="primary.id"
                  :src="primary.url"
                  controls
                  preload="metadata"
                  playsinline
                  class="size-full object-contain"
                />
                <div v-else class="text-center">
                  <p class="text-[12px] text-fg-muted">这个分镜还没有候选</p>
                  <p class="mt-1 text-[11px] text-fg-subtle">从右侧挑一条视频资源挂进来</p>
                </div>
              </div>

              <div v-if="shot.takes.length" class="mt-2">
                <p class="mb-1.5 text-[10.5px] text-fg-subtle">
                  候选 {{ totalTakes }} 个，点缩略图切换主版本；× 只移除候选，不删资源文件
                </p>
                <div class="flex gap-2 overflow-x-auto pb-1">
                  <div
                    v-for="(t, i) in shot.takes"
                    :key="t.id"
                    class="group/take relative shrink-0"
                  >
                    <button
                      type="button"
                      class="block h-[52px] w-[88px] overflow-hidden rounded-md border-2 bg-canvas transition"
                      :class="t.isPrimary ? 'border-violet-500' : 'border-line hover:border-line-strong'"
                      :title="`候选 ${i + 1}：${t.resourceName}`"
                      @click="!t.isPrimary && emit('set-primary', t.id)"
                    >
                      <video
                        :src="`${t.url}#t=0.1`"
                        preload="metadata"
                        muted
                        playsinline
                        draggable="false"
                        class="pointer-events-none size-full object-cover"
                      />
                      <span class="absolute bottom-0.5 left-0.5 rounded bg-black/65 px-1 font-mono text-[9px] text-white/85">
                        {{ i + 1 }}{{ t.isPrimary ? ' · 主' : '' }}
                      </span>
                    </button>
                    <button
                      type="button"
                      class="absolute -right-1 -top-1 grid size-4 place-items-center rounded-full border border-line-strong bg-raised text-fg-body opacity-0 transition hover:bg-rose-600 hover:text-white group-hover/take:opacity-100"
                      aria-label="移除候选"
                      title="移除候选（不影响资源文件）"
                      @click="emit('remove-take', t.id)"
                    >
                      <svg width="9" height="9" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">
                        <path d="M6 6l12 12M18 6L6 18" />
                      </svg>
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <!-- 参数与添加候选 -->
            <div class="min-w-0">
              <dl class="grid grid-cols-[64px_1fr] gap-x-2 gap-y-2 text-[11.5px]">
                <dt class="text-fg-subtle">类型</dt>
                <dd class="text-fg-body">
                  <span class="font-mono">{{ shot.shotType }}</span>
                  <span class="ml-1 text-fg-subtle">{{ SHOT_TYPE_META[shot.shotType]?.label ?? '' }}</span>
                </dd>
                <dt class="text-fg-subtle">比例</dt>
                <dd class="font-mono text-fg-body">{{ shot.ratio }}</dd>
                <dt class="text-fg-subtle">计划时长</dt>
                <dd class="font-mono text-fg-body">
                  {{ shot.durationSec > 0 ? `${Number(shot.durationSec.toFixed(1))}s` : '—' }}
                  <span v-if="primary" class="ml-1 text-fg-subtle">
                    （主版本 {{ formatDuration(Math.round(primary.durationSec)) }}）
                  </span>
                </dd>
                <dt class="text-fg-subtle">主版本</dt>
                <dd class="text-fg-body">
                  <span v-if="primary" :title="primary.resourceName" class="block truncate">{{ primary.resourceName }}</span>
                  <span v-else>未选择</span>
                </dd>
                <dt class="text-fg-subtle">种子</dt>
                <dd class="font-mono text-fg-body">{{ primary?.seed ?? '—' }}</dd>
                <dt class="text-fg-subtle">创建</dt>
                <dd class="text-fg-muted">{{ formatRelative(shot.createdAt) }}</dd>
              </dl>

              <div v-if="shot.note" class="mt-2 rounded-lg border border-line bg-canvas/50 px-2.5 py-2">
                <p class="text-[10.5px] text-fg-subtle">备注</p>
                <p class="mt-1 whitespace-pre-wrap break-words text-[11.5px] leading-relaxed text-fg-body">
                  {{ shot.note }}
                </p>
              </div>

              <!-- 添加候选 -->
              <div class="mt-3 rounded-lg border border-violet-500/20 bg-violet-500/[0.05] px-2.5 py-2.5">
                <p class="text-[11.5px] text-fg">添加候选</p>
                <p class="mt-0.5 text-[10.5px] text-fg-subtle">
                  从项目已有的视频里挑一条。生成链路要等工作流模块，现在先用编辑器截好的片段。
                </p>

                <template v-if="availableVideos.length">
                  <select
                    v-model="form.resourceId"
                    class="mt-2 h-[30px] w-full rounded-md border border-line bg-canvas/80 px-2 text-[12px] text-fg outline-none focus:border-violet-500/60"
                  >
                    <option value="">选择视频资源…</option>
                    <option v-for="v in availableVideos" :key="v.id" :value="String(v.id)">
                      {{ v.name }}
                    </option>
                  </select>

                  <div class="mt-1.5 flex gap-1.5">
                    <input
                      v-model="form.seed"
                      type="text"
                      inputmode="numeric"
                      placeholder="种子（可选）"
                      class="h-[30px] min-w-0 flex-1 rounded-md border border-line bg-canvas/80 px-2 font-mono text-[12px] text-fg outline-none placeholder:font-sans placeholder:text-fg-subtle focus:border-violet-500/60"
                    />
                    <input
                      v-model="form.note"
                      type="text"
                      maxlength="500"
                      placeholder="备注（可选）"
                      class="h-[30px] min-w-0 flex-[1.4] rounded-md border border-line bg-canvas/80 px-2 text-[12px] text-fg outline-none placeholder:text-fg-subtle focus:border-violet-500/60"
                    />
                  </div>

                  <p v-if="seedError" class="mt-1.5 text-[10.5px] text-danger">{{ seedError }}</p>

                  <button
                    type="button"
                    :disabled="busy || !canAdd"
                    class="mt-1.5 h-[30px] w-full rounded-md bg-violet-600 text-[12px] font-medium text-white transition hover:bg-violet-500 disabled:cursor-not-allowed disabled:bg-raised disabled:text-fg-subtle"
                    @click="addTake"
                  >
                    {{ busy ? '处理中…' : '添加为候选' }}
                  </button>
                </template>

                <p v-else-if="videos.length" class="mt-2 text-[11px] text-fg-muted">
                  项目里的视频都已经挂成这个分镜的候选了。
                </p>
                <a
                  v-else
                  :href="`#/p/${shot.projectId}/resources`"
                  class="mt-2 inline-flex h-[28px] items-center rounded-md border border-line px-2.5 text-[11.5px] text-fg-body transition hover:bg-soft"
                >
                  先去资源里上传视频
                </a>
              </div>
            </div>
          </div>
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
