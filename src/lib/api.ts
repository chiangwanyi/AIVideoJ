import type {
  CreateProjectInput,
  Project,
  ProjectSort,
  Resource,
  ResourceUploadResult,
  UpdateProjectInput,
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
