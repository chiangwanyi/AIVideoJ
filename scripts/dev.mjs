#!/usr/bin/env node
/**
 * 开发环境编排：先起 Go 后端，等 /api/health 通过，再起 Vite。
 * 任一进程退出即清理另一个，避免 8080/5173 变成孤儿端口。
 *
 * 注意：`go run` 不会把信号转发给它编译出的子进程，所以子进程必须单独开进程组
 * （detached），退出时按进程组整组终止。
 */
import { spawn, spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const serverDir = path.join(root, 'server')
const viteBin = path.join(root, 'node_modules', 'vite', 'bin', 'vite.js')
const port = process.env.PORT ?? '8080'
const healthUrl = `http://127.0.0.1:${port}/api/health`
// SQLite 落库位置固定在项目根的 data/ 下，不跟着 cwd 漂（server/ 里跑 go run 时 cwd 是 server）
const dbPath = process.env.AIVIDEOJ_DB ?? path.join(root, 'data', 'aivideoj.db')

const children = []
let shuttingDown = false

const log = (...args) => console.error('[dev]', ...args)

function run(command, args, options = {}) {
  const child = spawn(command, args, {
    cwd: root,
    stdio: 'inherit',
    // POSIX 下单独开进程组：go run 的子进程不随父进程退出，必须整组杀
    detached: process.platform !== 'win32',
    env: { ...process.env, PORT: port, AIVIDEOJ_DB: dbPath },
    ...options,
  })
  children.push(child)
  return child
}

function signalGroup(child, sig) {
  if (!child || child.exitCode !== null) return
  if (process.platform === 'win32') {
    spawnSync('taskkill', ['/pid', String(child.pid), '/T', '/F'], { stdio: 'ignore' })
    return
  }
  try {
    process.kill(-child.pid, sig)
  } catch {
    try {
      child.kill(sig)
    } catch {
      // 已经退出了
    }
  }
}

function shutdown(code = 0) {
  if (shuttingDown) {
    process.exit(code)
  }
  shuttingDown = true
  log('正在停止…')
  for (const child of children) signalGroup(child, 'SIGTERM')
  // 800ms 后兜底强杀，避免残留端口
  setTimeout(() => {
    for (const child of children) signalGroup(child, 'SIGKILL')
    process.exit(code)
  }, 800)
}

async function waitForHealth(timeoutMs = 30_000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(healthUrl, { signal: AbortSignal.timeout(1000) })
      if (res.ok) return true
    } catch {
      // 还没起来，继续等
    }
    await new Promise((resolve) => setTimeout(resolve, 300))
  }
  return false
}

process.on('SIGINT', () => shutdown(0))
process.on('SIGTERM', () => shutdown(0))
process.on('SIGHUP', () => shutdown(0))

log(`启动 Go 后端 http://127.0.0.1:${port} …`)
const server = run('go', ['run', './cmd/aivideoj'], { cwd: serverDir })
server.on('error', (err) => {
  log('无法执行 go，确认 Go 已安装并在 PATH 中：', err.message)
  shutdown(1)
})
server.on('exit', (code) => {
  if (shuttingDown) return
  log(`Go 后端已退出（code=${code}），前端一并停止`)
  shutdown(code ?? 1)
})

if (!(await waitForHealth())) {
  log('等待后端健康检查超时（30s），放弃启动前端。先单独跑 `pnpm run dev:server` 看报错。')
  shutdown(1)
}

log('后端就绪，启动 Vite …')
const web = existsSync(viteBin)
  ? run(process.execPath, [viteBin])
  : run('pnpm', ['exec', 'vite'])
web.on('exit', (code) => {
  if (shuttingDown) return
  shutdown(code ?? 0)
})
