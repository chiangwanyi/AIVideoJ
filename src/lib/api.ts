import type {
  CreateProjectInput,
  Project,
  ProjectSort,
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
}
