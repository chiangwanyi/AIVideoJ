export interface Project {
  id: number
  name: string
  description: string
  cover: string
  defaultRatio: string
  shotCount: number
  durationSec: number
  createdAt: string
  updatedAt: string
}

export type ProjectSort = 'updated' | 'created' | 'name'

/** 项目内的子模块。路由形如 #/p/<id>/resources，overview 是默认落地页。 */
export const PROJECT_TABS = ['overview', 'resources', 'shots', 'workflows', 'export'] as const
export type ProjectTab = (typeof PROJECT_TABS)[number]

export const RATIOS = ['16:9', '9:16', '1:1', '4:3'] as const
export type Ratio = (typeof RATIOS)[number]

export interface CreateProjectInput {
  name: string
  description?: string
  defaultRatio?: Ratio
}

export interface UpdateProjectInput {
  name?: string
  description?: string
  defaultRatio?: Ratio
}

/** 资源：项目下的输入文件，落在 data/resources/<projectId>/ */
export type ResourceKind = 'video' | 'audio' | 'text'

export interface Resource {
  id: number
  projectId: number
  name: string
  kind: ResourceKind
  ext: string
  mime: string
  size: number
  /** 后端拼好的取文件地址，支持 Range */
  url: string
  createdAt: string
}

export interface ResourceUploadResult {
  items: Resource[]
  errors: string[]
}
