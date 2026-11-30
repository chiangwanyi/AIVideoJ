import type {
  Capabilities,
  ComfyConfig,
  ComfyConfigResult,
  ComfyImage,
  ComfyStats,
  ComfyStatus,
  ComfyJob,
  ComfyT2IInput,
  ComfyT2IMeta,
  CreateProjectInput,
  EditJob,
  LlmCall,
  LlmCallPage,
  LlmConfig,
  LlmConfigInput,
  LlmTestResult,
  LlmUsage,
  MediaInfo,
  Project,
  ProjectSort,
  Resource,
  ResourceUploadResult,
  Shot,
  CreateShotInput,
  UpdateShotInput,
  UpdateProjectInput,
  Skill,
  SkillListResult,
  SkillRunResult,
} from './types'

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  if (init?.body) headers.set('Content-Type', 'application/json')

  const res = await fetch(url, { ...init, headers })

  if (res.status === 204) return undefined as T

  const text = await res.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      throw new ApiError(res.status, `响应不是合法 JSON: ${text.slice(0, 120)}`)
    }
  }

  if (!res.ok) {
    const msg =
      data && typeof data === 'object' && 'error' in data
        ? String((data as { error: unknown }).error)
        : `请求失败 ${res.status}`
    throw new ApiError(res.status, msg)
  }

  return data as T
}

export const api = {
  /** 后端能力：当前部署能不能剪辑 / 抽帧 / 拆音频 */
  getCapabilities(): Promise<Capabilities> {
    return request<Capabilities>('/api/capabilities')
  },

  async listProjects(sort: ProjectSort = 'updated'): Promise<Project[]> {
    const data = await request<{ items: Project[] }>(`/api/projects?sort=${sort}`)
    return data.items ?? []
  },

  getProject(id: number): Promise<Project> {
    return request<Project>(`/api/projects/${id}`)
  },

  createProject(input: CreateProjectInput): Promise<Project> {
    return request<Project>('/api/projects', {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  updateProject(id: number, patch: UpdateProjectInput): Promise<Project> {
    return request<Project>(`/api/projects/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    })
  },

  deleteProject(id: number): Promise<void> {
    return request<void>(`/api/projects/${id}`, { method: 'DELETE' })
  },

  /* ---------- 资源 ---------- */

  async listResources(projectId: number): Promise<Resource[]> {
    const data = await request<{ items: Resource[] }>(`/api/projects/${projectId}/resources`)
    return data.items ?? []
  },

  createTextResource(projectId: number, name: string, content: string): Promise<Resource> {
    return request<Resource>(`/api/projects/${projectId}/resources/text`, {
      method: 'POST',
      body: JSON.stringify({ name, content }),
    })
  },

  deleteResource(projectId: number, id: number): Promise<void> {
    return request<void>(`/api/projects/${projectId}/resources/${id}`, { method: 'DELETE' })
  },

  /* ---------- 视频编辑 ---------- */

  getResourceMedia(projectId: number, id: number): Promise<MediaInfo> {
    return request<MediaInfo>(`/api/projects/${projectId}/resources/${id}/media`)
  },

  clipResource(projectId: number, id: number, input: EditRangeInput): Promise<EditJob> {
    return request<EditJob>(`/api/projects/${projectId}/resources/${id}/clip`, {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  extractFrame(projectId: number, id: number, input: { time: number; name?: string }): Promise<EditJob> {
    return request<EditJob>(`/api/projects/${projectId}/resources/${id}/frame`, {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  extractAudio(projectId: number, id: number, input: EditRangeInput): Promise<EditJob> {
    return request<EditJob>(`/api/projects/${projectId}/resources/${id}/audio`, {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  getJob(id: string): Promise<EditJob> {
    return request<EditJob>(`/api/jobs/${id}`)
  },

  /* ---------- 分镜与候选 ---------- */

  async listShots(projectId: number): Promise<Shot[]> {
    const data = await request<{ items: Shot[] }>(`/api/projects/${projectId}/shots`)
    return data.items ?? []
  },

  createShot(projectId: number, input: CreateShotInput): Promise<Shot> {
    return request<Shot>(`/api/projects/${projectId}/shots`, {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  updateShot(projectId: number, shotId: number, patch: UpdateShotInput): Promise<Shot> {
    return request<Shot>(`/api/projects/${projectId}/shots/${shotId}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    })
  },

  deleteShot(projectId: number, shotId: number): Promise<void> {
    return request<void>(`/api/projects/${projectId}/shots/${shotId}`, { method: 'DELETE' })
  },

  async reorderShots(projectId: number, ids: number[]): Promise<Shot[]> {
    const data = await request<{ items: Shot[] }>(`/api/projects/${projectId}/shots/reorder`, {
      method: 'POST',
      body: JSON.stringify({ ids }),
    })
    return data.items ?? []
  },

  addShotTake(
    projectId: number,
    shotId: number,
    input: { resourceId: number; seed?: number | null; note?: string },
  ): Promise<Shot> {
    return request<Shot>(`/api/projects/${projectId}/shots/${shotId}/takes`, {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  deleteShotTake(projectId: number, shotId: number, takeId: number): Promise<Shot> {
    return request<Shot>(`/api/projects/${projectId}/shots/${shotId}/takes/${takeId}`, {
      method: 'DELETE',
    })
  },

  setPrimaryTake(projectId: number, shotId: number, takeId: number): Promise<Shot> {
    return request<Shot>(`/api/projects/${projectId}/shots/${shotId}/takes/${takeId}/primary`, {
      method: 'POST',
    })
  },

  /* ---------- 大模型接入配置（全局） ---------- */

  async listLlmConfigs(): Promise<LlmConfig[]> {
    const data = await request<{ items: LlmConfig[] }>('/api/llm/configs')
    return data.items ?? []
  },

  createLlmConfig(input: LlmConfigInput): Promise<LlmConfig> {
    return request<LlmConfig>('/api/llm/configs', {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  updateLlmConfig(id: number, patch: Partial<LlmConfigInput>): Promise<LlmConfig> {
    return request<LlmConfig>(`/api/llm/configs/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    })
  },

  deleteLlmConfig(id: number): Promise<void> {
    return request<void>(`/api/llm/configs/${id}`, { method: 'DELETE' })
  },

  activateLlmConfig(id: number): Promise<LlmConfig> {
    return request<LlmConfig>(`/api/llm/configs/${id}/activate`, { method: 'POST' })
  },

  /** 连通性测试。overrides 让编辑弹窗可以用未保存的地址 / 模型 / key 先试一次。 */
  testLlmConfig(id: number, overrides?: { baseUrl?: string; model?: string; apiKey?: string }): Promise<LlmTestResult> {
    return request<LlmTestResult>(`/api/llm/configs/${id}/test`, {
      method: 'POST',
      body: JSON.stringify(overrides ?? {}),
    })
  },

  /* ---------- 调用日志与用量 ---------- */

  listLlmCalls(opts: {
    kind?: string
    status?: string
    limit?: number
    offset?: number
  } = {}): Promise<LlmCallPage> {
    const q = new URLSearchParams()
    if (opts.kind) q.set('kind', opts.kind)
    if (opts.status) q.set('status', opts.status)
    if (opts.limit) q.set('limit', String(opts.limit))
    if (opts.offset) q.set('offset', String(opts.offset))
    const qs = q.toString()
    return request<LlmCallPage>(`/api/llm/calls${qs ? `?${qs}` : ''}`)
  },

  /** 单条完整记录：请求地址 / 请求头 / 请求体 / 上游响应。列表不带这些。 */
  getLlmCall(id: number): Promise<LlmCall> {
    return request<LlmCall>(`/api/llm/calls/${id}`)
  },

  clearLlmCalls(kind?: string): Promise<{ deleted: number }> {
    const qs = kind ? `?kind=${encodeURIComponent(kind)}` : ''
    return request<{ deleted: number }>(`/api/llm/calls${qs}`, { method: 'DELETE' })
  },

  llmUsage(days = 14): Promise<LlmUsage> {
    return request<LlmUsage>(`/api/llm/usage?days=${days}`)
  },

  /* ---------- 本地 ComfyUI（Windows 侧进程 + 资源监控） ---------- */

  getComfyConfig(): Promise<ComfyConfigResult> {
    return request<ComfyConfigResult>('/api/comfy/config')
  },

  saveComfyConfig(input: ComfyConfig): Promise<ComfyConfigResult> {
    return request<ComfyConfigResult>('/api/comfy/config', {
      method: 'PUT',
      body: JSON.stringify(input),
    })
  },

  comfyStatus(): Promise<ComfyStatus> {
    return request<ComfyStatus>('/api/comfy/status')
  },

  /** 启动要等 ComfyUI 真正监听端口才返回，冷启动最长约 90s */
  comfyStart(): Promise<{ status: ComfyStatus }> {
    return request<{ status: ComfyStatus }>('/api/comfy/start', { method: 'POST' })
  },

  comfyStop(): Promise<{ status: ComfyStatus }> {
    return request<{ status: ComfyStatus }>('/api/comfy/stop', { method: 'POST' })
  },

  comfyRestart(): Promise<{ status: ComfyStatus }> {
    return request<{ status: ComfyStatus }>('/api/comfy/restart', { method: 'POST' })
  },

  comfyStats(): Promise<ComfyStats> {
    return request<ComfyStats>('/api/comfy/stats')
  },

  /* ---------- ComfyUI 文生图 ---------- */

  comfyT2IMeta(): Promise<ComfyT2IMeta> {
    return request<ComfyT2IMeta>('/api/comfy/t2i/meta')
  },

  /** 提交后立刻返回任务记录；进度由后端自己推进 */
  comfyT2IGenerate(input: ComfyT2IInput): Promise<ComfyJob> {
    return request<ComfyJob>('/api/comfy/t2i', {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },

  /** 最近任务（含运行中）。前端定时拉这个，不关心页面在不在 */
  comfyT2IJobs(limit = 30): Promise<{ items: ComfyJob[] }> {
    return request<{ items: ComfyJob[] }>(`/api/comfy/t2i/jobs?limit=${limit}`)
  },

  comfyT2IStatus(promptId: string): Promise<ComfyJob> {
    return request<ComfyJob>(`/api/comfy/t2i/${encodeURIComponent(promptId)}`)
  },

  listComfyImages(limit = 40): Promise<{ items: ComfyImage[] }> {
    return request<{ items: ComfyImage[] }>(`/api/comfy/images?limit=${limit}`)
  },

  /* ---------- 技能（skills/<id>/SKILL.md） ---------- */

  listSkills(): Promise<SkillListResult> {
    return request<SkillListResult>('/api/skills')
  },

  getSkill(id: string): Promise<Skill> {
    return request<Skill>(`/api/skills/${encodeURIComponent(id)}`)
  },

  /** 把 input 喂给技能的 SKILL.md，用「大模型」里生效的配置跑一次，返回模型输出 */
  runSkill(id: string, input: string): Promise<SkillRunResult> {
    return request<SkillRunResult>(`/api/skills/${encodeURIComponent(id)}/run`, {
      method: 'POST',
      body: JSON.stringify({ input }),
    })
  },
}

export interface EditRangeInput {
  start: number
  end: number
  name?: string
}

/** 时间轴上的胶片条：一张横排雪碧图，由后端 ffmpeg 抽帧拼出来并缓存 */
export function filmstripURL(projectId: number, id: number, frames = 24, width = 160): string {
  return `/api/projects/${projectId}/resources/${id}/filmstrip?frames=${frames}&width=${width}`
}

export function resourceFileURL(projectId: number, id: number, download = false): string {
  return `/api/projects/${projectId}/resources/${id}/file${download ? '?download=1' : ''}`
}

/**
 * 上传走 XHR 而不是 fetch：fetch 没有上传进度事件，几百 MB 的视频传上去
 * 前端只能干等，用户会以为卡死了。
 */
export function uploadResources(
  projectId: number,
  files: File[],
  onProgress?: (percent: number) => void,
): Promise<ResourceUploadResult> {
  return new Promise((resolve, reject) => {
    const form = new FormData()
    for (const f of files) form.append('files', f, f.name)

    const xhr = new XMLHttpRequest()
    xhr.open('POST', `/api/projects/${projectId}/resources`)

    xhr.upload.addEventListener('progress', (e) => {
      if (e.lengthComputable) onProgress?.(Math.round((e.loaded / e.total) * 100))
    })

    xhr.addEventListener('load', () => {
      let data: unknown = null
      if (xhr.responseText) {
        try {
          data = JSON.parse(xhr.responseText)
        } catch {
          reject(new ApiError(xhr.status, '上传响应不是合法 JSON'))
          return
        }
      }

      if (xhr.status >= 200 && xhr.status < 300) {
        const d = (data ?? {}) as { items?: Resource[]; errors?: string[] }
        resolve({ items: d.items ?? [], errors: d.errors ?? [] })
        return
      }

      const msg =
        data && typeof data === 'object' && 'error' in data
          ? String((data as { error: unknown }).error)
          : `上传失败 ${xhr.status}`
      reject(new ApiError(xhr.status, msg))
    })

    xhr.addEventListener('error', () => reject(new ApiError(0, '上传失败：连不上后端')))
    xhr.addEventListener('abort', () => reject(new ApiError(0, '上传已取消')))

    xhr.send(form)
  })
}
