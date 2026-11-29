<script setup lang="ts">
import { computed } from 'vue'
import { theme, toggleTheme } from '../lib/theme'

const isDark = computed(() => theme.value === 'dark')
const label = computed(() => (isDark.value ? '切换到浅色主题' : '切换到深色主题'))
</script>

<template>
  <button
    type="button"
    class="grid size-[26px] place-items-center rounded-md border border-line bg-panel text-fg-muted transition hover:border-line-strong hover:bg-soft hover:text-fg"
    :title="label"
    :aria-label="label"
    @click="toggleTheme"
  >
    <svg
      v-if="isDark"
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <circle cx="12" cy="12" r="4" />
      <path
        d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"
      />
    </svg>
    <svg
      v-else
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <path d="M20 14.5A8.5 8.5 0 019.5 4a8.5 8.5 0 1010.5 10.5z" />
    </svg>
  </button>
</template>
