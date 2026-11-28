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
