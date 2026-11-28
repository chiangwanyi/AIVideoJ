import type { ResourceKind } from './types'

/** 子模块叫「资源」，内部按能力分三类。顺序就是筛选栏顺序。 */
export const RESOURCE_KINDS: { key: ResourceKind; label: string }[] = [
  { key: 'video', label: '视频' },
  { key: 'audio', label: '音频' },
  { key: 'text', label: '文本' },
]

/** 与 server/resource.go 的 extKinds 保持一致。改这里记得同步后端。 */
export const RESOURCE_EXT: Record<ResourceKind, string[]> = {
  video: ['mp4', 'm4v', 'mov', 'webm', 'mkv', 'avi'],
  audio: ['mp3', 'wav', 'm4a', 'aac', 'flac', 'ogg', 'opus'],
  text: ['txt', 'md', 'json', 'srt', 'vtt', 'csv', 'log', 'yaml', 'yml'],
}

export const ACCEPT_ATTR = Object.values(RESOURCE_EXT)
  .flat()
  .map((e) => `.${e}`)
  .join(',')

export function kindLabel(kind: string): string {
  return RESOURCE_KINDS.find((k) => k.key === kind)?.label ?? kind
}
