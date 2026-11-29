import { reactive } from 'vue'

export type ToastKind = 'success' | 'error' | 'info'
export type ToastAction = { label: string; run: () => void }

export interface ToastItem {
  id: number
  kind: ToastKind
  text: string
  action?: ToastAction
}

export const toasts = reactive<ToastItem[]>([])
let seq = 0

/** 气泡提示：成功 3.2s 自动消失，错误留 6s 好让用户点“重试” */
export function toast(text: string, kind: ToastKind = 'info', action?: ToastAction) {
  if (!text) return
  const id = ++seq
  toasts.push({ id, kind, text, action })
  setTimeout(() => closeToast(id), kind === 'error' ? 6000 : 3200)
}

export function closeToast(id: number) {
  const i = toasts.findIndex((t) => t.id === id)
  if (i >= 0) toasts.splice(i, 1)
}
