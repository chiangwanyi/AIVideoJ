import type { CSSProperties } from 'vue'

/**
 * 封面是色板 key，不是图片。
 * 真封面落地前的过渡方案：每个项目至少有一张能认的脸，且颜色由后端按创建顺序分配。
 * 顺序与 server/project.go 的 coverPalette 保持一致。
 */
const COVERS: Record<string, string> = {
  aurora:
    'radial-gradient(120% 110% at 26% 16%, rgba(34,211,238,.34), transparent 58%), linear-gradient(142deg,#0e2334 0%,#16303f 38%,#0a1017 100%)',
  jade:
    'radial-gradient(110% 100% at 38% 32%, rgba(52,211,153,.28), transparent 56%), linear-gradient(150deg,#0d2a24,#123a30 46%,#07110e)',
  ember:
    'radial-gradient(110% 100% at 52% 76%, rgba(251,146,60,.5), transparent 58%), linear-gradient(180deg,#2b1a12,#0d0a0e)',
  violet:
    'radial-gradient(110% 100% at 30% 30%, rgba(139,92,246,.42), transparent 56%), linear-gradient(160deg,#1a1030,#0a0a12)',
  steel:
    'radial-gradient(110% 100% at 72% 62%, rgba(148,163,184,.24), transparent 50%), linear-gradient(165deg,#1c2530,#0e1319)',
  dusk:
    'radial-gradient(110% 100% at 34% 44%, rgba(244,114,182,.36), transparent 56%), linear-gradient(200deg,#2a1020,#0d0a10)',
  amber:
    'radial-gradient(110% 100% at 60% 28%, rgba(251,191,36,.34), transparent 52%), linear-gradient(180deg,#211a0c,#0d0c0a)',
  ice:
    'radial-gradient(110% 100% at 45% 54%, rgba(96,165,250,.38), transparent 56%), linear-gradient(180deg,#0c1524,#080a10)',
}

export function coverStyle(key: string): CSSProperties {
  return { backgroundImage: COVERS[key] ?? COVERS.aurora }
}

export const COVER_KEYS = Object.keys(COVERS)
