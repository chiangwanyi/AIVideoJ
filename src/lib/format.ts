const pad = (n: number) => String(n).padStart(2, '0')

/** 列表里不显示精确时间戳，只显示「刚刚 / 今天 19:42 / 昨天 22:10 / 11 月 25 日」 */
export function formatRelative(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'

  const now = new Date()
  const diffSec = Math.floor((now.getTime() - d.getTime()) / 1000)

  if (diffSec < 0) return '刚刚'
  if (diffSec < 60) return '刚刚'
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`

  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  if (d.toDateString() === now.toDateString()) return `今天 ${hm}`

  const yest = new Date(now)
  yest.setDate(now.getDate() - 1)
  if (d.toDateString() === yest.toDateString()) return `昨天 ${hm}`

  if (d.getFullYear() === now.getFullYear()) {
    return `${d.getMonth() + 1} 月 ${d.getDate()} 日`
  }
  return `${d.getFullYear()}/${d.getMonth() + 1}/${d.getDate()}`
}

/** 秒 → m:ss，用于成片时长 */
export function formatDuration(sec: number): string {
  if (!sec || sec < 0) return '—'
  const m = Math.floor(sec / 60)
  const s = Math.round(sec % 60)
  return `${m}:${pad(s)}`
}

/** 字节 → 人能读的尺寸。资源卡片上只留两位有效数字，别写 1048576 字节 */export function formatBytes(bytes: number): string {
  if (!bytes || bytes < 0) return '—'
  if (bytes < 1024) return `${bytes} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let v = bytes / 1024
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v >= 10 ? Math.round(v) : v.toFixed(1)} ${units[i]}`
}

/** 秒 → 时间轴用的时间码：00:03.480 / 01:02:03.480。带毫秒，否则抽帧对不准。 */
export function formatTimecode(sec: number, withMs = true): string {
  if (!Number.isFinite(sec) || sec < 0) sec = 0
  const total = Math.round(sec * 1000)
  const h = Math.floor(total / 3600000)
  const m = Math.floor((total % 3600000) / 60000)
  const s = Math.floor((total % 60000) / 1000)
  const ms = total % 1000
  const head = h > 0 ? `${h}:${pad(m)}` : `${pad(m)}`
  return withMs ? `${head}:${pad(s)}.${String(ms).padStart(3, '0')}` : `${head}:${pad(s)}`
}

/**
 * 反向解析。手输时间码的常见写法都收：3、3.5、0:03、00:03.480、1:02:03,4（逗号当小数点）。
 * 解不出来返回 null，由调用方决定是回退原值还是报错。
 */
export function parseTimecode(input: string): number | null {
  const raw = input.trim().replace(',', '.')
  if (!raw) return null
  const parts = raw.split(':')
  if (parts.length > 3) return null

  let sec = 0
  for (const part of parts) {
    if (part === '') return null
    const n = Number(part)
    if (!Number.isFinite(n) || n < 0) return null
    sec = sec * 60 + n
  }
  return sec
}
