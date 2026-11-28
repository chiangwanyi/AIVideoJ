# AIVideoJ

AI 视频生成工作台。前端 Vue 3 + TypeScript + Tailwind CSS，后端 Go 标准库，包管理 pnpm。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 前端框架 | Vue 3.5（`<script setup>` + Composition API） |
| 构建 | Vite 8 |
| 语言 | TypeScript 6（`vue-tsc` 做类型检查） |
| 样式 | Tailwind CSS 4（`@tailwindcss/vite`，无 postcss 配置） |
| 包管理 | pnpm |
| 后端 | Go 1.24+，标准库 `net/http`（Go 1.22 增强路由），零第三方依赖 |

后端故意不引框架：当前只有 3 个接口，标准库足够；等真的要接模型 SDK、鉴权、数据库时再决定是否上 gin/echo。

## 目录结构

根目录就是 Node 项目本体（Vue + Vite），Go 只是挂在 `server/` 下的一个独立模块，不在 Node 侧参与构建。

```
AIVideoJ/                   # ← npm/pnpm 项目根，依赖装在根 node_modules
├── src/
│   ├── App.vue             # 工作台页面（提交任务 + 任务列表）
│   ├── main.ts
│   └── style.css           # Tailwind 入口
├── public/
├── index.html
├── vite.config.ts          # 已配 /api → 127.0.0.1:8080 代理
├── package.json
├── tsconfig.json / tsconfig.app.json / tsconfig.node.json
├── scripts/
│   └── dev.mjs             # pnpm dev 的编排：先起 Go，健康检查通过再起 Vite
└── server/                 # ← Go 模块，自带 go.mod，与 Node 构建完全解耦
    ├── main.go             # 路由 / 内存任务存储 / 静态托管
    └── go.mod
```

## 启动

需要 Node 20+、pnpm、Go 1.24+。**构建和运行请在 Linux / WSL2 / Git Bash 下进行**，不要用 cmd。

```bash
pnpm install
pnpm dev
```

`pnpm dev` 由 `scripts/dev.mjs` 编排：先 `go run` 起后端，轮询 `/api/health` 通过后才启动 Vite，然后打开 http://localhost:5173。后端 30s 内没起来就直接报错退出，不会让你对着一个假装正常的页面调接口。

只想起一半：

```bash
pnpm dev:server    # 只起 Go，监听 :8080
pnpm dev:web       # 只起 Vite，监听 :5173
```

前端所有 `/api` 请求由 Vite 代理到 8080，无需处理 CORS。

## 生产构建

```bash
pnpm run build           # 产出 dist/
pnpm run go:build        # 产出 server/bin/aivideoj
```

`server` 启动时会自动查找 `../dist` 或 `dist`，找到就用 Go 直接托管前端（含 SPA 回落到 index.html）；找不到只提供 API。

端口用环境变量覆盖：

```bash
PORT=9000 ./bin/aivideoj
```

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |
| GET | `/api/videos` | 任务列表（最新在前） |
| POST | `/api/videos` | 创建任务，body `{ "prompt": "...", "ratio": "16:9", "duration": 5 }` |

```bash
curl -X POST http://127.0.0.1:8080/api/videos \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"黄昏海边公路，敞篷车驶过，低角度跟随"}'
```

任务存内存，进程重启即清空。`fakeProgress` 会在 2s / 6s 后把状态从 `queued` 推到 `running` → `done`，纯粹为了前端联调，接真实生成链路时删掉它、改成投递到队列。

## 下一步该做的

1. 把 `createTask` 里的占位逻辑换成真实的模型调用（异步 + 任务表持久化）。
2. 任务状态改成 SSE 或 WebSocket 推送，别让前端轮询。
3. 加 SQLite 或 Postgres 存任务与产物文件，配对象存储。
