<script setup lang="ts">
import { MOBILE_EDITING_DESC, MOBILE_EDITING_TITLE } from '../editing'

/**
 * 剪辑入口的兜底页。
 *
 * 移动端不开放剪辑，但深链（书签、历史记录、别处贴的地址）仍可能落进来。
 * 直接挂 MEditor 会让后端回一个「找不到 ffmpeg」——那是桌面端的措辞，
 * 放在手机上只会误导。这里只讲清楚「暂不开放」和去哪儿做。
 */
const props = defineProps<{ projectId: number }>()

function backHref() {
  return `#/m/p/${props.projectId}/resources`
}
</script>

<template>
  <div class="flex min-h-full flex-col">
    <header class="sticky top-0 z-20 border-b border-line bg-canvas/95 pt-[env(safe-area-inset-top)] backdrop-blur-md">
      <div class="flex h-14 items-center gap-2 px-3">
        <a
          :href="backHref()"
          class="grid size-9 place-items-center rounded-full text-fg-muted active:bg-soft"
          aria-label="返回"
        >
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M15 5l-7 7 7 7" />
          </svg>
        </a>
        <h1 class="min-w-0 flex-1 truncate text-[15px] font-semibold text-fg">编辑视频</h1>
      </div>
    </header>

    <div class="flex flex-1 items-start justify-center px-4 py-10">
      <div class="w-full max-w-sm">
        <div class="mx-auto grid size-14 place-items-center rounded-2xl border border-line bg-panel/70 text-fg-subtle">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 8v5" />
            <circle cx="12" cy="16.5" r="1" fill="currentColor" stroke="none" />
            <circle cx="12" cy="12" r="9" />
          </svg>
        </div>

        <h2 class="mt-4 text-center text-[16px] font-semibold text-fg">{{ MOBILE_EDITING_TITLE }}</h2>
        <p class="mt-2 text-center text-[12.5px] leading-relaxed text-fg-muted">{{ MOBILE_EDITING_DESC }}</p>

        <div class="mt-6 rounded-2xl border border-line bg-panel/50 p-4">
          <p class="text-[12px] font-medium text-fg-body">手机上照常可用</p>
          <ul class="mt-2 flex flex-col gap-1.5 text-[12px] leading-relaxed text-fg-subtle">
            <li>上传与管理资源、预览视频 / 图片 / 音频</li>
            <li>分镜编排与提词</li>
            <li>调用局域网 ComfyUI 与远程大模型</li>
          </ul>
        </div>

        <a
          :href="backHref()"
          class="mt-6 flex h-11 w-full items-center justify-center rounded-xl bg-violet-600 text-[14.5px] font-medium text-white active:bg-violet-500"
        >
          返回资源列表
        </a>
      </div>
    </div>
  </div>
</template>
