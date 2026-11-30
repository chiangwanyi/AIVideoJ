/**
 * 工作台级别的导航配置。
 *
 * 首页不再是「项目列表 + 右上角设置入口」，而是左侧边栏里一串同级模块：
 * 项目 / 大模型 / ComfyUI / Agent SKILL / 通用配置。
 * 设置类模块的路由统一走 #/settings/<section>，方便直接定位和刷新保持。
 */

export const SETTINGS_SECTIONS = [
  {
    key: 'llm',
    label: '大模型',
    description: 'OpenAI 兼容接口，全局生效',
    icon: 'M9 3v2M15 3v2M9 19v2M15 19v2M3 9h2M3 15h2M19 9h2M19 15h2M6 6h12v12H6z',
  },
  {
    key: 'comfyui',
    label: 'ComfyUI',
    description: '进程启停、资源监控与文生图',
    icon: 'M12 3l8 4.5-8 4.5-8-4.5L12 3zM4 12l8 4.5 8-4.5M4 16.5L12 21l8-4.5',
  },
  {
    key: 'skill',
    label: 'Agent SKILL',
    description: '写作与生成技能',
    icon: 'M13 2L4 14h7l-1 8 9-12h-7l1-8z',
  },
  {
    key: 'general',
    label: '通用配置',
    description: '界面、默认参数与数据',
    icon: 'M4 6h16M4 12h16M4 18h16M9 3.5v5M15 9.5v5M7 15.5v5',
  },
] as const

export type SettingsSection = (typeof SETTINGS_SECTIONS)[number]['key']

const SECTION_STORAGE_KEY = 'aivideoj.settings.section'

export function isSettingsSection(value: string | undefined | null): value is SettingsSection {
  return !!value && SETTINGS_SECTIONS.some((s) => s.key === value)
}

/** #/settings 没有带分区时用上次停留的分区，首次进入落到大模型 */
export function readStoredSection(): SettingsSection {
  const saved = localStorage.getItem(SECTION_STORAGE_KEY)
  return isSettingsSection(saved) ? saved : 'llm'
}

export function rememberSection(key: SettingsSection) {
  localStorage.setItem(SECTION_STORAGE_KEY, key)
}

export function settingsHref(key: SettingsSection): string {
  return `#/settings/${key}`
}

export interface WorkbenchNavItem {
  key: string
  label: string
  href: string
  icon: string
  pending?: boolean
}

export const WORKBENCH_NAV: WorkbenchNavItem[] = [
  {
    key: 'projects',
    label: '项目',
    href: '#/',
    icon: 'M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z',
  },
  {
    key: 'assets',
    label: '素材',
    href: '#/assets',
    icon: 'M4 5h7l2 2h7v12H4zM4 12l4-2 3 2 3-3 4 4',
  },
  ...SETTINGS_SECTIONS.map((s) => ({
    key: s.key,
    label: s.label,
    href: settingsHref(s.key),
    icon: s.icon,
    pending: s.key === 'general',
  })),
]
