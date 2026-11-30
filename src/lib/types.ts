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

/**
 * 后端能力。部署环境决定：PC 上有 ffmpeg 能剪辑，APK 里不塞原生二进制，
 * 剪辑一律交给远端，前端据此隐藏入口。
 */
export interface Capabilities {
  editing: boolean
  /** 不能编辑时后端给的原因，直接展示，不要自己编 */
  editingReason?: string
}

/** 项目内的子模块。路由形如 #/p/<id>/resources，overview 是默认落地页。 */
export const PROJECT_TABS = ['overview', 'resources', 'shots', 'workflows', 'export'] as const
export type ProjectTab = (typeof PROJECT_TABS)[number]

export const RATIOS = ['16:9', '9:16', '1:1', '4:3'] as const
export type Ratio = (typeof RATIOS)[number]

/** 分镜类型：决定生成时走哪套模板、需要哪些输入素材。顺序即界面顺序。 */
export const SHOT_TYPES = ['I2VA', 'T2VA', 'Ref2VA'] as const
export type ShotType = (typeof SHOT_TYPES)[number]

export const SHOT_TYPE_META: Record<ShotType, { label: string; hint: string }> = {
  I2VA: { label: '图生视频', hint: '以一张首帧图起手，画面从这里长出来。生成前要给分镜挂首帧参考图。' },
  T2VA: { label: '文生视频', hint: '只靠提示词生成画面，不需要额外素材。适合空镜、氛围类分镜。' },
  Ref2VA: { label: '参考生视频', hint: '用参考图锁定人物与场景，再按提示词生成。角色连续性的主要手段。' },
}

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

/**
 * 素材：全局媒体库里的一个文件，不属于任何项目，落在 data/assets/。
 * 项目通过「引用」使用它 —— 所以项目里删资源只是解除引用，素材本体还在库里。
 */
export type AssetKind = 'video' | 'image' | 'audio' | 'text'

/** 素材出处。界面按它标来源，也决定要不要展开「生成元信息」。 */
export type AssetSource = 'upload' | 'text' | 'comfy' | 'edit' | 'prompt'

/**
 * 素材元信息。字段随来源变，不做强约束 —— 后端存的就是 JSON 原文，
 * 这里只把已知的字段写出来，方便取值时有提示。
 */
export interface AssetMeta {
  /** comfy：工作流名与实测参数；edit：剪辑动作与入出点 */
  source?: string
  workflow?: string
  promptId?: string
  prompt?: string
  negativePrompt?: string
  seed?: number
  width?: number
  height?: number
  aspectRatio?: string
  megapixels?: number
  enhancePrompt?: boolean
  elapsedMs?: number
  operation?: string
  fromAssetId?: number
  fromName?: string
  start?: number
  end?: number
  time?: number
  [key: string]: unknown
}

export interface Asset {
  id: number
  name: string
  kind: AssetKind
  ext: string
  mime: string
  size: number
  /** 后端拼好的取文件地址，支持 Range */
  url: string
  source: AssetSource | string
  meta: AssetMeta
  /** 被多少个项目引用：删素材前用它提示影响面 */
  refCount: number
  createdAt: string
}

export interface AssetUploadResult {
  items: Asset[]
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
  /** 成功后生成的素材（已自动引用进当前项目） */
  asset?: Asset
  createdAt: string
  finishedAt: string
}

/** 候选：同一个分镜的一次完整产出，指向一条视频资源。主版本是候选上的标志位。 */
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

/** 分镜：成片的最小单位，position 决定成片顺序（从 1 连续排列）。 */
export interface Shot {
  id: number
  projectId: number
  position: number
  name: string
  shotType: ShotType
  ratio: Ratio
  /** 计划时长；有了主版本后，项目总时长优先用候选的真实片长 */
  durationSec: number
  note: string
  /** 英文原始提示词：生成时直接喂模型 */
  promptEn: string
  /** 中文翻译：只给界面读，不参与生成 */
  promptZh: string
  /** 提示词同步出来的项目资源 ID（文本资源），0 表示还没同步 */
  promptResourceId: number
  takes: ShotTake[]
  /** 0 表示还没有主版本 */
  primaryTakeId: number
  createdAt: string
  updatedAt: string
}

export interface CreateShotInput {
  name: string
  shotType?: ShotType
  ratio?: Ratio
  durationSec?: number
  note?: string
  promptEn?: string
  promptZh?: string
}

export type UpdateShotInput = Partial<CreateShotInput>

/* ---------- 大模型接入 ---------- */

/**
 * 一条 OpenAI 兼容接入配置（全局，不跟项目走）。
 * 明文 key 后端永远不回传：只有 hasKey 和 keyHint（头三尾四）。
 */
export interface LlmConfig {
  id: number
  name: string
  provider: string
  baseUrl: string
  model: string
  temperature: number
  maxTokens: number
  isActive: boolean
  hasKey: boolean
  keyHint: string
  createdAt: string
  updatedAt: string
}

export interface LlmConfigInput {
  name: string
  provider: string
  baseUrl: string
  /** 留空表示不改（编辑时后端保留原 key）；新建时为空就是无鉴权的本地模型 */
  apiKey?: string
  model: string
  temperature: number
  maxTokens: number
  /** 显式清空已存 key，只有用户点「清除密钥」才置 true */
  clearKey?: boolean
}

export interface LlmTestResult {
  ok: boolean
  latencyMs: number
  reply: string
  error: string
  endpoint: string
  model: string
  totalTokens: number
  promptTokens: number
}

/* ---------- 调用日志与用量统计 ---------- */

/** 调用类型：技能调用 / 连通性测试 / 其他直连调用 */
export type LlmCallKind = 'skill' | 'test' | 'chat'
export type LlmCallStatus = 'ok' | 'error'

/** 一次大模型调用的完整记录，配置信息是写入时的快照 */
export interface LlmCall {
  id: number
  configId: number
  configName: string
  provider: string
  model: string
  kind: LlmCallKind
  /** 技能 id 之类的来源标记 */
  source: string
  status: LlmCallStatus
  /** 上游 HTTP 状态；0 表示没连上 */
  httpStatus: number
  latencyMs: number
  temperature: number
  maxTokens: number
  promptTokens: number
  completionTokens: number
  totalTokens: number
  promptChars: number
  responseChars: number
  error: string
  createdAt: string
  /** 以下四项只在详情接口（GET /api/llm/calls/{id}）返回，列表里是 undefined */
  endpoint?: string
  /** 脱敏后的请求头 JSON，Authorization 只保留方案名 */
  requestHeaders?: string
  /** 实际发出的请求体（JSON，超过 64KB 会截断并带标记） */
  requestBody?: string
  /** 上游原始响应（同上） */
  responseBody?: string
}

export interface LlmCallPage {
  items: LlmCall[]
  total: number
  limit: number
  offset: number
}

export interface LlmUsageTotals {
  calls: number
  success: number
  failed: number
  avgLatencyMs: number
  maxLatencyMs: number
  promptTokens: number
  completionTokens: number
  totalTokens: number
  /** 同期连通性测试次数，不计入上面的调用量 */
  testCalls: number
  lastCallAt: string
}

export interface LlmUsageDay {
  /** 本地时区日期 YYYY-MM-DD */
  date: string
  calls: number
  failed: number
  tokens: number
}

export interface LlmUsageModel {
  model: string
  provider: string
  calls: number
  failed: number
  tokens: number
  avgLatencyMs: number
}

export interface LlmUsage {
  days: number
  totals: LlmUsageTotals
  daily: LlmUsageDay[]
  models: LlmUsageModel[]
}

/* ---------- 技能（skills/<id>/SKILL.md） ---------- */

/**
 * 技能：正文就是给大模型的系统提示词。列表接口不返回 body，
 * 只有拿详情时才有 —— 免得几百行提示词塞进列表响应。
 */
export interface Skill {
  id: string
  name: string
  title: string
  description: string
  tags: string[]
  /** SKILL.md 的绝对路径，设置页显示出来方便直接去改 */
  path: string
  size: number
  updatedAt: string
  body?: string
}

export interface SkillListResult {
  items: Skill[]
  /** 实际扫描的目录，空字符串表示没找到技能目录 */
  dir: string
}

export interface SkillRunResult {
  text: string
  model: string
  latencyMs: number
  skill: string
  promptTokens: number
  totalTokens: number
}

/* ---------- 本地 ComfyUI（进程控制 + 资源监控） ---------- */

/** 启动配置。路径填 Windows 路径（D:/ComfyUI/...），后端会翻译成 /mnt/d/... 再执行。 */
export interface ComfyConfig {
  pythonExe: string
  dir: string
  mainPy: string
  args: string
  port: number
  updatedAt?: string
}

/** 后端（WSL）到 Windows 的互通能力。supported=false 时整块功能不可用。 */
export interface ComfyEnv {
  supported: boolean
  reason?: string
  windowsDir?: string
}

export interface ComfyStatus {
  supported: boolean
  reason?: string
  configured: boolean
  port: number
  running: boolean
  pid: number
  process: string
  /** 最近一次启动/停止输出的尾巴，出错时靠它定位 */
  logTail: string
  lastError: string
}

export interface ComfyMemory {
  totalMB: number
  usedMB: number
  freeMB: number
  percent: number
}

export interface ComfyGpu {
  index: number
  name: string
  totalMB: number
  usedMB: number
  freeMB: number
  percent: number
  utilPercent: number
  tempC: number
}

export interface ComfyStats {
  supported: boolean
  reason?: string
  memory: ComfyMemory | null
  gpus: ComfyGpu[]
  memoryError?: string
  gpuError?: string
  at?: string
}

export interface ComfyConfigResult {
  config: ComfyConfig
  env: ComfyEnv
}

/* ---------- ComfyUI 文生图（Qwen-Image 2.1 Turbo） ---------- */

/** 文生图可调项与能力探测结果 */
export interface ComfyT2IMeta {
  reachable: boolean
  url?: string
  reason?: string
  /** 画幅选项来自 ComfyUI 的 ResolutionSelector 节点，连不上时是兜底列表 */
  aspects: string[]
  defaults: {
    aspectRatio: string
    megapixels: number
  }
}

export interface ComfyT2IInput {
  prompt: string
  negativePrompt: string
  aspectRatio: string
  megapixels: number
  seed: number
  /** 打开后先让模型把中文描述改写成英文长段落再出图 */
  enhancePrompt: boolean
}

/** 一张已落盘的出图。file 不对外暴露，图片走 /api/comfy/images/<id>/file */
export interface ComfyImage {
  id: number
  promptId: string
  prompt: string
  negativePrompt: string
  seed: number
  width: number
  height: number
  aspectRatio: string
  megapixels: number
  enhancePrompt: boolean
  elapsedMs: number
  createdAt: string
}

export type ComfyT2IState = 'queued' | 'running' | 'done' | 'failed'

/**
 * 一次文生图任务。状态由后端 watcher 推进，前端只读 ——
 * 所以切页、刷新浏览器都不会丢任务，回来还能接着看进度和结果。
 */
export interface ComfyJob {
  promptId: string
  status: ComfyT2IState
  prompt: string
  negativePrompt: string
  seed: number
  aspectRatio: string
  megapixels: number
  enhancePrompt: boolean
  /** queued 时前面还有几个任务 */
  position: number
  elapsedMs: number
  error: string
  createdAt: string
  updatedAt: string
  images: ComfyImage[]
}
