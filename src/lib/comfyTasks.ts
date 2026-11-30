import { reactive } from 'vue'
import { api } from './api'
import { toast } from './toast'
import type { ComfyJob } from './types'

/**
 * 全局出图任务状态。
 *
 * 任务本身活在后端（comfy_jobs 表 + watcher），这里只是全站共用的一份投影：
 * 侧边栏要显示「有几个任务在跑」，文生图页签要显示列表，切页/刷新都不该丢。
 * 轮询挂在 App 上，和具体页面解耦；完成时弹一条带跳转的提示。
 */
export const comfyTasks = reactive({
  jobs: [] as ComfyJob[],
  loaded: false,
})

const lastStatus = new Map<string, string>()
let started = false
let timer: number | undefined
let inflight = false

export function activeComfyJobs(): ComfyJob[] {
  return comfyTasks.jobs.filter((j) => j.status === 'queued' || j.status === 'running')
}

export function findComfyJob(promptId: string): ComfyJob | undefined {
  return comfyTasks.jobs.find((j) => j.promptId === promptId)
}

/** 拉一次列表。失败保持上一次数据 —— 后端重启/ComfyUI 忙时不该把界面清空。 */
export async function refreshComfyTasks(limit = 30): Promise<void> {
  if (inflight) return
  inflight = true
  try {
    const res = await api.comfyT2IJobs(limit)
    comfyTasks.jobs = res.items
    comfyTasks.loaded = true
    notifyTransitions()
  } catch {
    // 静默：轮询失败不是用户操作触发的，弹 toast 只会变成噪音
  } finally {
    inflight = false
  }
}

function notifyTransitions() {
  let done = 0
  for (const j of comfyTasks.jobs) {
    const before = lastStatus.get(j.promptId)
    if (before && before !== j.status) {
      if (j.status === 'done') done++
      if (j.status === 'failed') {
        toast(`文生图失败：${j.error || '未知原因'}`, 'error', {
          label: '去查看',
          run: gotoComfy,
        })
      }
    }
    lastStatus.set(j.promptId, j.status)
  }
  if (done > 0) {
    toast(done > 1 ? `${done} 张文生图已完成` : '文生图已完成', 'success', {
      label: '去看看',
      run: gotoComfy,
    })
  }
}

function gotoComfy() {
  if (!location.hash.startsWith('#/settings/comfyui')) location.hash = '#/settings/comfyui'
}

/**
 * 启动后台轮询：有任务在跑就 2.5s 一次，空闲时 8s 一次。
 * 用递归 setTimeout 而不是 setInterval —— 请求慢时不会堆积。
 */
export function startComfyTaskWatch() {
  if (started) return
  started = true
  void loop()
}

export function stopComfyTaskWatch() {
  started = false
  if (timer !== undefined) {
    window.clearTimeout(timer)
    timer = undefined
  }
}

async function loop() {
  if (!started) return
  if (!document.hidden) await refreshComfyTasks()
  if (!started) return
  const delay = activeComfyJobs().length > 0 ? 2500 : 8000
  timer = window.setTimeout(loop, delay)
}
