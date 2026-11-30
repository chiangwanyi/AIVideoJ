<script setup lang="ts">
import { computed } from 'vue'
import { formatBytes, formatRelative } from '../lib/format'
import { kindLabel } from '../lib/resource'
import type { Asset } from '../lib/types'

const props = defineProps<{ asset: Asset; editable?: boolean; actionLabel?: string }>()

const emit = defineEmits<{
  open: []
  remove: []
  edit: []
}>()

/** 音频没有封面，用一组稳定的假波形当视觉识别 —— 别让整个列表全是同款图标。 */
const bars = computed(() =>
  Array.from({ length: 30 }, (_, i) => {
    const seed = props.asset.id * 7919 + i * 104729
    return 18 + (seed % 62)
  }),
)

const extLabel = computed(() => props.asset.ext.replace('.', '').toUpperCase() || 'FILE')

/** 出处角标：上传是默认行为，标出来只是噪音，只标生成 / 剪辑这类非默认来源。 */
const sourceBadge = computed(() => {
  switch (props.asset.source) {
    case 'comfy':
      return 'ComfyUI'
    case 'edit':
      return '剪辑'
    case 'prompt':
      return '提示词'
    default:
      return ''
  }
})

/** 同一个组件在素材页是「删除」、在项目里是「移出」 —— 文案由调用方决定。 */
const removeLabel = computed(() => props.actionLabel ?? '从素材库删除')
</script>

<template>
  <article
    class="group overflow-hidden rounded-xl border border-line bg-panel/70 transition duration-150 hover:border-line-strong hover:shadow-[0_8px_24px_-14px_rgba(0,0,0,.9)]"
    :data-asset-id="asset.id"
    :data-asset-kind="asset.kind"
  >
    <div class="relative aspect-video cursor-pointer bg-canvas/70" @click="emit('open')">
      <!-- 视频：直接让浏览器解第一帧当封面，比伪造缩略图靠谱 -->
      <video
        v-if="asset.kind === 'video'"
        :src="`${asset.url}#t=0.1`"
        preload="metadata"
        muted
        playsinline
        class="size-full object-cover"
      />

      <!-- 图片：直接铺满当封面；透明 PNG 落在深底上还算能看 -->
      <img
        v-else-if="asset.kind === 'image'"
        :src="asset.url"
        :alt="asset.name"
        loading="lazy"
        class="size-full object-cover"
      />

      <!-- 音频：假波形 -->
      <div
        v-else-if="asset.kind === 'audio'"
        class="flex size-full items-end justify-center gap-[3px] px-4 pb-6 pt-6"
      >
        <i
          v-for="(h, i) in bars"
          :key="i"
          class="w-[3px] rounded-full bg-gradient-to-t from-violet-500/70 to-cyan-400/60"
          :style="{ height: `${h}%` }"
        />
      </div>

      <!-- 文本：类型大字 -->
      <div v-else class="grid size-full place-items-center">
        <div class="text-center">
          <p class="font-mono text-[26px] font-semibold tracking-tight text-fg-subtle">
            {{ extLabel }}
          </p>
          <svg
            class="mx-auto mt-1.5 text-fg-faint"
            width="18"
            height="18"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
          >
            <path d="M5 4h9l5 5v11H5zM14 4v5h5M8 13h8M8 16.5h5" />
          </svg>
        </div>
      </div>

      <div class="absolute left-2 top-2 flex items-center gap-1">
        <span
          class="rounded border border-white/15 bg-black/55 px-1.5 py-px text-[10px] text-white/85 backdrop-blur-sm"
        >
          {{ kindLabel(asset.kind) }}
        </span>
        <span
          v-if="sourceBadge"
          class="rounded border border-white/15 bg-violet-600/70 px-1.5 py-px text-[10px] text-white/90 backdrop-blur-sm"
        >
          {{ sourceBadge }}
        </span>
      </div>

      <!-- 视频 / 音频：播放提示；图片点开是大图，不需要播放符号 -->
      <div
        v-if="asset.kind === 'video' || asset.kind === 'audio'"
        class="pointer-events-none absolute inset-0 grid place-items-center opacity-0 transition group-hover:opacity-100"
      >
        <span class="grid size-9 place-items-center rounded-full border border-white/25 bg-black/55 backdrop-blur-sm">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" class="translate-x-px text-white">
            <path d="M8 5.5v13l11-6.5z" />
          </svg>
        </span>
      </div>

      <button
        v-if="asset.kind === 'video' && editable === true"
        type="button"
        class="hover-only absolute right-9 top-2 grid size-6 place-items-center rounded-md border border-white/15 bg-black/55 text-white/75 opacity-0 backdrop-blur-sm transition hover:bg-violet-600/90 hover:text-white focus-visible:opacity-100 group-hover:opacity-100"
        aria-label="编辑视频（时间轴）"
        title="编辑：截取 / 抽帧 / 提音频"
        @click.stop="emit('edit')"
      >
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 20h4L20 8l-4-4L4 16v4zM14 6l4 4" />
        </svg>
      </button>

      <button
        type="button"
        class="hover-only absolute right-2 top-2 grid size-6 place-items-center rounded-md border border-white/15 bg-black/55 text-white/75 opacity-0 backdrop-blur-sm transition hover:bg-rose-600/85 hover:text-white focus-visible:opacity-100 group-hover:opacity-100"
        :aria-label="removeLabel"
        :title="removeLabel"
        @click.stop="emit('remove')"
      >
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M5 7h14M10 7V5h4v2M8 7l.7 12h6.6L16 7M10.5 11v4.5M13.5 11v4.5" />
        </svg>
      </button>
    </div>

    <div class="px-3 pb-2.5 pt-2">
      <p :title="asset.name" class="truncate text-[12.5px] text-fg">{{ asset.name }}</p>
      <div class="mt-1 flex items-center gap-1.5 text-[10.5px] text-fg-subtle">
        <span class="font-mono">{{ formatBytes(asset.size) }}</span>
        <i class="h-2 w-px bg-soft-strong" />
        <span :title="new Date(asset.createdAt).toLocaleString('zh-CN')">
          {{ formatRelative(asset.createdAt) }}
        </span>
        <span
          v-if="asset.refCount > 0"
          class="ml-auto shrink-0 rounded bg-soft px-1 py-px text-[10px] text-fg-muted"
          :title="`被 ${asset.refCount} 个项目引用`"
        >
          {{ asset.refCount }} 处引用
        </span>
      </div>
    </div>
  </article>
</template>
