# AIVideoJ

AI 视频制作工作台。以「项目」为单位，本地 ComfyUI 为生成工具，负责资源管理、工作流调用、结果沉淀与成片合成。前端 Vue 3 + TypeScript + Tailwind CSS，后端 Go 标准库 + SQLite，包管理 pnpm。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 前端框架 | Vue 3.5（`<script setup>` + Composition API） |
| 构建 | Vite 8 |
| 语言 | TypeScript 6（`vue-tsc` 做类型检查） |
| 样式 | Tailwind CSS 4（`@tailwindcss/vite`，无 postcss 配置） |
| 包管理 | pnpm |
| 后端 | Go 1.26+，标准库 `net/http`（Go 1.22 增强路由） |
| 数据库 | SQLite（`modernc.org/sqlite`，纯 Go 实现，无需 cgo） |

后端故意不引框架：接口还很薄，标准库路由够用；等真的要接模型 SDK、鉴权、任务队列时再决定是否上 gin/echo。
SQLite 驱动选纯 Go 的 `modernc.org/sqlite` 而不是 `mattn/go-sqlite3`，是为了不依赖 cgo —— 交叉编译和 CI 都省事。

## 目录结构

根目录就是 Node 项目本体（Vue + Vite），Go 只是挂在 `server/` 下的一个独立模块，不在 Node 侧参与构建。

```
AIVideoJ/                   # ← npm/pnpm 项目根，依赖装在根 node_modules
├── src/
│   ├── App.vue             # 壳 + 极简 hash 路由（#/ 项目列表，#/p/:id 项目内）
│   ├── views/
│   │   ├── ProjectListView.vue  # 首页项目模块：列表 / 新建 / 编辑 / 删除
│   │   └── ProjectView.vue      # 项目内占位页（镜头/素材/工作流/合成待实现）
│   ├── components/
│   │   ├── ProjectCard.vue      # 项目卡片
│   │   ├── ProjectDialog.vue    # 新建 / 编辑弹窗
│   │   └── ConfirmDialog.vue    # 二次确认
│   ├── lib/
│   │   ├── api.ts               # 后端请求封装
│   │   ├── types.ts             # Project 等类型
│   │   ├── cover.ts             # 封面色板
│   │   └── format.ts            # 相对时间 / 时长格式化
│   ├── main.ts
│   └── style.css           # Tailwind 入口
├── public/
├── index.html
├── vite.config.ts          # 已配 /api → 127.0.0.1:8080 代理
├── package.json
├── tsconfig.json / tsconfig.app.json / tsconfig.node.json
├── scripts/
│   └── dev.mjs             # pnpm dev 的编排：先起 Go，健康检查通过再起 Vite
├── design/                 # 设计原型与说明（静态 HTML，不参与构建）
└── server/                 # ← Go 模块，自带 go.mod，与 Node 构建完全解耦
    ├── main.go             # 启动 / 路由装配 / 静态托管
    ├── db.go               # 打开 SQLite + 建表迁移
    ├── project.go          # Project 模型与 store（增删改查）
    ├── api_project.go      # 项目相关 HTTP handler
    ├── httpx.go            # JSON / CORS / 日志等中间件
    └── task.go             # 早期内存任务演示（待被 ComfyUI 链路替换）
```

## 数据

SQLite 文件默认在 `data/aivideoj.db`（可用 `AIVIDEOJ_DB` 覆盖）。`pnpm dev` 会把路径固定在项目根的 `data/` 下，不会跟着 cwd 漂。

`data/` 已进 `.gitignore`。删掉它等于清空所有项目，重启会自动重建空库。

## 启动

需要 Node 20+、pnpm、Go 1.26+（`modernc.org/sqlite` 要求）。**构建和运行请在 Linux / WSL2 / Git Bash 下进行**，不要用 cmd。

国内拉 Go 依赖需要代理，`proxy.golang.org` 直连不通时用：

```bash
GOPROXY=https://goproxy.cn,direct go mod download
```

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
| GET | `/api/projects?sort=updated\|created\|name` | 项目列表，返回 `{ items: [...] }` |
| POST | `/api/projects` | 新建项目，body `{ "name": "...", "description": "...", "defaultRatio": "16:9" }` |
| GET | `/api/projects/{id}` | 单个项目 |
| PATCH | `/api/projects/{id}` | 局部更新，未传的字段不改 |
| DELETE | `/api/projects/{id}` | 删除，返回 204 |
| GET | `/api/videos` | 早期演示任务列表（待删） |
| POST | `/api/videos` | 早期演示任务（待删） |

```bash
curl -X POST http://127.0.0.1:8080/api/projects \
  -H 'Content-Type: application/json' \
  -d '{"name":"雾港 · 赛博短片","description":"三幕结构概念片","defaultRatio":"16:9"}'
```

项目字段：`id / name / description / cover / defaultRatio / shotCount / durationSec / createdAt / updatedAt`。

- `cover` 是色板 key（`aurora`、`jade` …），不是图片路径 —— 真封面上线前先用颜色区分。
- `shotCount` / `durationSec` 目前恒为 0，镜头表还没建；前端按「>0 才显示」处理，接上镜头模块后不用改前端。
- 名称长度上限 80 字，描述 200 字，比例只接受 `16:9 / 9:16 / 1:1 / 4:3`，由后端强校验。

## 现状

已落地：**首页项目模块**（SQLite 存储 + 列表 / 新建 / 编辑 / 删除 / 排序）。

还没做，按依赖顺序：

1. **镜头（Shot）与候选（Take）** —— 建 `shots` / `takes` 表，接 ComfyUI 提交与 WS 进度；
2. **工作流模板** —— 导入 API 格式 JSON + 字段映射（把节点参数映射成「提示词 / 比例 / 时长」）；
3. **素材库** —— 上传、标签、被镜头引用；
4. **合成导出** —— 时间线排序 + ffmpeg 出片。

`/api/videos` 那套内存任务是最早期的脚手架，等镜头模块落地后删掉。
