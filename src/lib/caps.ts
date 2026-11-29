import { api } from './api'
import type { Capabilities } from './types'

/**
 * 能力探测只做一次：同一会话里 ffmpeg 不会中途装上。
 *
 * 请求失败时按「能编辑」处理 —— 那是桌面端的常态，网络抖一下不该把功能藏掉；
 * 真不能编辑时后端会再给一次明确的 503，编辑器里已经能显示原因。
 */
let pending: Promise<Capabilities> | null = null

export function loadCapabilities(): Promise<Capabilities> {
  pending ??= api.getCapabilities().catch((): Capabilities => ({ editing: true }))
  return pending
}
