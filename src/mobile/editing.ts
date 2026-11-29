/**
 * 移动端视频剪辑的开关。
 *
 * APK 里不带 ffmpeg，也不打算把剪辑逻辑搬到 Kotlin，所以移动端先不开放
 * 时间轴截取 / 抽帧 / 提音频。但入口**不删** —— 点进去给一句明确说明，
 * 比让按钮凭空消失好：用户知道是「暂不开放」，不是「这个功能不存在」。
 *
 * 将来要开放（内置 ffmpeg，或接远端转码），把这里改成 true 即可。
 * 后端的 `/api/capabilities` 能力探测仍然生效，届时不会绕过它。
 */
export const MOBILE_EDITING_ENABLED = false

export const MOBILE_EDITING_TITLE = '移动端暂不开放'

export const MOBILE_EDITING_DESC =
  '视频剪辑依赖 ffmpeg，APK 里没有内置。请到桌面端做时间轴截取、抽帧和提音频。'

export const MOBILE_EDITING_HINT = '时间轴截取 / 抽帧 / 提音频'
