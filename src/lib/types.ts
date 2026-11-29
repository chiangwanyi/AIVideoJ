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
export type ResourceKind = 'video' | 'image' | 'audio' | 'text'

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

/** 视频探测结果，时间轴排版与进度换算全靠它 */
export interface MediaInfo {
  duration: number
  width: number
  height: number
  fps: number
  videoCodec: string
  audioCodec: string
  hasAudio: boolean
  bitrate: number
  /** 容器里带的旋转角度，宽高已按它换算成显示尺寸 */
  rotation: number
}

export type EditJobKind = 'clip' | 'frame' | 'audio'
export type EditJobStatus = 'queued' | 'running' | 'done' | 'failed'

/** 编辑任务：ffmpeg 跑在后台，前端轮询进度 */
export interface EditJob {
  id: string
  kind: EditJobKind
  status: EditJobStatus
  /** 0~1 */
  progress: number
  message: string
  error: string
  /** 成功后生成的资源 */
  resource?: Resource
  createdAt: string
  finishedAt: string
}

/** 候选：同一个镜头的一次完整产出，指向一条视频资源。主版本是候选上的标志位。 */
export interface ShotTake {
  id: number
  shotId: number
  resourceId: number
  resourceName: string
  /** 取文件地址，支持 Range */
  url: string
  size: number
  seed: number | null
  note: string
  isPrimary: boolean
  durationSec: number
  createdAt: string
}

/** 镜头：成片的最小单位，position 决定成片顺序（从 1 连续排列）。 */
export interface Shot {
  id: number
  projectId: number
  position: number
  name: string
  prompt: string
  ratio: Ratio
  /** 计划时长；有了主版本后，项目总时长优先用候选的真实片长 */
  durationSec: number
  note: string
  takes: ShotTake[]
  /** 0 表示还没有主版本 */
  primaryTakeId: number
  createdAt: string
  updatedAt: string
}

export interface CreateShotInput {
  name: string
  prompt?: string
  ratio?: Ratio
  durationSec?: number
  note?: string
}

export type UpdateShotInput = Partial<CreateShotInput>
