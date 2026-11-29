const FORCE_KEY = 'aivideoj-view'

/**
 * 手机首次落到桌面路由（#/ 或 #/p/3）时，自动切到移动端入口 #/m/...
 * 只在启动时判一次：用户自己点「桌面版」后就不再干扰。
 */
export function switchToMobileIfNeeded() {
  try {
    if (/^#\/m(\/|$)/.test(location.hash)) return
    if (localStorage.getItem(FORCE_KEY) === 'desktop') return

    const coarse = window.matchMedia('(pointer: coarse)').matches
    if (!coarse || window.innerWidth > 820) return

    location.replace(`#/m${location.hash.replace(/^#/, '')}`)
  } catch {
    // 隐私模式取不到 localStorage，继续用桌面入口即可
  }
}

/** 用户明确要桌面版：记住，别再把他弹回手机版 */
export function preferDesktop() {
  try {
    localStorage.setItem(FORCE_KEY, 'desktop')
  } catch {
    // 忽略
  }
}
