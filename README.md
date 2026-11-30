# AIVideoJ

AI 视频制作工作台。以「项目」为单位，本地 ComfyUI 为生成工具，负责素材管理、工作流调用、结果沉淀与成片合成。素材是全局库，项目只存引用。前端 Vue 3 + TypeScript + Tailwind CSS，后端 Go 标准库 + SQLite，包管理 pnpm。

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
| 媒体处理 | 外部 `ffmpeg` / `ffprobe`（视频截取、抽帧、提音频、胶片条） |

后端故意不引框架：接口还很薄，标准库路由够用；等真的要接模型 SDK、鉴权、任务队列时再决定是否上 gin/echo。
SQLite 驱动选纯 Go 的 `modernc.org/sqlite` 而不是 `mattn/go-sqlite3`，是为了不依赖 cgo —— 交叉编译和 CI 都省事。

## 目录结构

根目录就是 Node 项目本体（Vue + Vite），Go 只是挂在 `server/` 下的一个独立模块，不在 Node 侧参与构建。

```
AIVideoJ/                   # ← npm/pnpm 项目根，依赖装在根 node_modules
├── src/
│   ├── App.vue             # 壳 + 极简 hash 路由（#/ 工作台首页，#/settings/:section 设置分区，#/p/:id 项目内，#/p/:id/shots/:sid 分镜详情）
│   ├── views/
│   │   ├── ProjectListView.vue  # 首页「项目」模块：列表 / 新建 / 编辑 / 删除
│   │   ├── AssetLibraryView.vue # 首页「素材」模块：全局库，上传 / 新建文本 / 筛选 / 搜索 / 预览 / 删除
│   │   ├── ProjectView.vue      # 项目壳：侧栏子模块导航（概览 / 资源 / 分镜…）
│   │   ├── ProjectResources.vue # 资源子模块：从素材库引用 / 筛选 / 预览 / 移出
│   │   ├── ProjectShots.vue     # 分镜子模块：网格 / 拖拽排序 / 新建
│   │   ├── ShotDetail.vue       # 分镜详情页：参数 / 英文原文 / 美化断句 / 中文翻译
│   │   └── SettingsView.vue     # 设置页：按 #/settings/:section 渲染分区（大模型 / ComfyUI / Agent SKILL / 通用配置）
│   ├── components/
│   │   ├── WorkbenchNav.vue     # 工作台左侧边栏（项目 / 素材 / 大模型 / ComfyUI / Agent SKILL / 通用配置，同级切换）
│   │   ├── ProjectCard.vue      # 项目卡片
│   │   ├── ProjectDialog.vue    # 新建 / 编辑弹窗
│   │   ├── AssetCard.vue        # 素材卡片（首帧 / 缩略图 / 波形 / 类型占位 + 出处角标 + 引用数）
│   │   ├── AssetPreview.vue     # 视频 / 图片 / 音频 / 文本预览弹层 + 元信息（提示词 / 种子 / 参数）
│   │   ├── AssetPickerDialog.vue # 从素材库挑素材加进项目（多选、搜索、已加入置灰）
│   │   ├── ResourceEditor.vue   # 视频编辑器（时间轴 + 播放器 + 截取/抽帧/提音频）
│   │   ├── ResourceTimeline.vue # 时间轴本体：尺标 / 胶片条 / 入出点 / 播放头
│   │   ├── TimecodeField.vue    # 时间码输入框（00:03.480 ⇄ 秒）
│   │   ├── AssetTextDialog.vue  # 手写文本入库
│   │   ├── ShotCard.vue         # 分镜卡片（主版本首帧 / 状态 / 候选点）
│   │   ├── ShotDialog.vue       # 新建 / 编辑分镜
│   │   ├── BilingualPromptTable.vue # 中英逐句对照表（同一滚动容器 → 同步滚动；中文可 contenteditable 改）
│   │   ├── ThemeToggle.vue      # 深色 / 浅色主题切换按钮
│   │   ├── LlmConfigDialog.vue  # 接入 / 编辑大模型配置（服务商预设 + 表单校验）
│   │   ├── LlmCallLog.vue       # 调用日志（按类型 / 结果筛选、分页、清空）
│   │   ├── LlmUsagePanel.vue    # 用量统计（指标卡 / 每日趋势 / 按模型分布）
│   │   ├── ConfirmDialog.vue    # 二次确认
│   │   ├── ComfyPanel.vue       # ComfyUI「进程与监控」：启停 / 启动配置 / Windows 内存显存
│   │   └── ComfyT2IPanel.vue    # ComfyUI「文生图」：提示词 / 画幅 / 种子 / 排队轮询 / 历史出图
│   ├── lib/
│   │   ├── api.ts               # 后端请求封装（含 XHR 上传进度）
│   │   ├── types.ts             # Project / Asset 等类型
│   │   ├── resource.ts          # 素材类型、扩展名白名单
│   │   ├── cover.ts             # 封面色板
│   │   ├── theme.ts             # 主题状态（data-theme + localStorage 持久化）
│   │   ├── llm.ts               # 大模型服务商预设（地址 / 默认模型 / 是否需要 key）
│   │   ├── nav.ts               # 工作台导航与设置分区定义（侧边栏与路由共用）
│   │   ├── comfyTasks.ts        # 全站出图任务状态：轮询、完成提示、侧边栏角标
│   │   └── format.ts            # 相对时间 / 时长 / 文件体积格式化
│   ├── main.ts
│   └── style.css           # Tailwind 入口 + 主题语义色板
├── public/
├── index.html
├── vite.config.ts          # 已配 /api → 127.0.0.1:8080 代理
├── package.json
├── tsconfig.json / tsconfig.app.json / tsconfig.node.json
├── scripts/
│   └── dev.mjs             # pnpm dev 的编排：先起 Go，健康检查通过再起 Vite
├── design/                 # 设计原型与说明（静态 HTML，不参与构建）
├── skills/                 # 技能目录：<id>/SKILL.md，frontmatter 写 name/title/description/tags，正文当系统提示词
│   └── h3-prompt-zh/       # MiniMax H3 英文提示词 → 中文翻译（带 prompt-translate-zh 标签，分镜详情页的「译成中文」用它）
└── server/                     # ← Go 模块，自带 go.mod，与 Node 构建完全解耦
    ├── cmd/aivideoj/
    │   └── main.go             # 服务端入口（信号处理）
    └── internal/
        ├── app/                # 进程装配：Config / DefaultConfig / Start / 关闭
        │   ├── app.go
        │   └── config.go
        ├── api/                # HTTP 层：路由、参数解析、响应、错误映射
        │   ├── server.go       # Server 依赖集合 + New
        │   ├── router.go       # 路由表 + 静态托管（SPA 回落）
        │   ├── respond.go      # JSON / CORS / 日志 / 错误响应
        │   ├── auth.go         # 共享口令：登录页 / 签名 cookie / 失败限速（未配则不启用）
        │   ├── project.go      # 项目接口
        │   ├── asset.go        # 素材：上传 / 文本 / ComfyUI 产物入库 / 取文件（Range）/ 删除 + 项目引用增删
        │   ├── shot.go         # 分镜 CRUD / 排序 / 候选增删与主版本切换
        │   ├── edit.go         # 时间轴编辑：元数据 / 胶片条 / 截取 / 抽帧 / 提音频 / 任务查询
        │   ├── job.go          # 编辑任务内存队列（并发上限 / 进度 / 清理）
        │   ├── llm.go          # 模型配置 CRUD / 启用切换 / 连通性测试
        │   ├── llm_calls.go    # 调用日志写入 / 分页查询 / 用量聚合
        │   ├── skill.go        # 技能列表 / 正文 / 按 SKILL.md 跑一次模型
        │   ├── comfy.go        # 本地 ComfyUI：配置 / 启停 / Windows 资源监控接口
        │   ├── comfy_t2i.go    # 文生图：提交工作流 / 轮询状态 / 历史图与图片文件
        │   ├── caps.go         # 能力探测
        │   └── videos.go       # 早期内存任务演示（待被 ComfyUI 链路替换）
        ├── store/              # SQLite 持久层，只有这一层写 SQL
        │   ├── db.go           # 打开数据库 + 建表迁移
        │   ├── project.go      # Project 模型与增删改查
        │   ├── asset.go        # Asset 模型 + 扩展名白名单 + 素材目录约定 + 旧资源迁移（含文件搬运）
        │   ├── shot.go         # Shot / Take 模型 + 排序 / 主版本约束
        │   ├── llm.go          # LlmConfig 模型（全局配置，单条生效）
        │   ├── comfy.go        # ComfyUI 启动配置（单行表，存 Windows 路径）
        │   ├── comfy_image.go  # 文生图产物记录（图本体落 data/comfy/）
        │   └── comfy_job.go    # 文生图任务（状态持久化，后端自己推进）
        ├── media/              # ffprobe 元数据探测 + ffmpeg 调用（进度解析、错误提取）
        │   └── media.go
        ├── hostwin/            # WSL → Windows 桥接：找系统工具、路径翻译、进程启停、内存/显存
        │   ├── hostwin.go      # interop 探测 / Windows 工具定位 / 盘符路径翻译
        │   ├── comfy.go        # ComfyUI 进程管理（按端口认定运行态，无状态）
        │   └── stats.go        # Windows 物理内存（PowerShell）+ 显存（nvidia-smi），2s 缓存
        ├── comfy/              # ComfyUI HTTP 客户端 + 文生图工作流
        │   ├── client.go       # 地址探测（127.0.0.1 → 默认网关）/ prompt / queue / history / view
        │   ├── workflow.go     # 工作流模板 + 参数替换（提示词 / 负向 / 种子 / 画幅 / 优化开关）
        │   ├── service.go      # 提交 → 后台 watcher 盯进度 → 把图取回落盘（进程重启自动续跑）
        │   └── workflows/
        │       └── qwen_t2i.json # Qwen-Image 2.1 Turbo 文生图工作流（API 格式，go:embed）
        ├── skill/              # 扫描 skills/、解析 SKILL.md frontmatter（无第三方依赖）
        │   └── skill.go
        └── id/                 # 短随机标识（文件名后缀、任务 ID）
            └── id.go
```

分层是一条直线：`cmd → app → api → store`，`api → media`、`api → hostwin`、`store → id`，没有反向依赖。
规矩只有一条——`api` 里不写 SQL，`store` 里不碰 HTTP。

## 数据

SQLite 文件默认在 `data/aivideoj.db`（可用 `AIVIDEOJ_DB` 覆盖）。`pnpm dev` 会把路径固定在项目根的 `data/` 下，不会跟着 cwd 漂。

素材文件存在 `data/assets/`（可用 `AIVIDEOJ_ASSETS` 覆盖），默认跟着数据库文件所在目录走，扁平一层。库里只存元数据 + 出处的 `source` + 生成参数的 `meta`（JSON），不塞 BLOB —— 视频放在 SQLite 里会让备份和迁移都变成灾难，而且没法支持 Range 拖动进度条。磁盘文件名是 `时间戳-随机后缀.扩展名`，用户原名只作为展示名存库，避免同名覆盖和路径特殊字符问题。

项目与素材是多对多的 `project_assets` 引用表：删项目只清引用、不删素材；删素材会连带清掉所有项目里的引用和指向它的分镜候选。旧版把文件放在 `data/resources/<projectId>/`，启动时一次性搬进 `data/assets/` 并把 `resources` 表重建成 `assets`（ID 不变，分镜候选与提示词镜像照样指得对）；`AIVIDEOJ_RESOURCES` 现在只作为旧目录的迁移来源。

胶片条缓存落在 `data/cache/filmstrip/`，跟着 `data/` 一起被忽略，删掉只会让时间轴下次重新抽帧。

`data/` 已进 `.gitignore`。删掉它等于清空所有项目与素材，重启会自动重建空库。

## 主题

界面支持深色（默认）/ 浅色两套主题，左侧边栏底部的太阳 / 月亮按钮切换（窄屏时按钮在顶部品牌行右侧），选择存在 localStorage（键 `aivideoj-theme`）。`index.html` 里有一段内联脚本在首帧前写好 `data-theme`，避免深色页面闪白。

配色不写在组件里，全部收敛到 `src/style.css` 的语义令牌（`[data-theme]` 只切换变量值）：

| 用途 | 类名 |
| --- | --- |
| 页面底色 / 面板 / 抬升面 | `bg-canvas` `bg-panel` `bg-raised` |
| 半透明表面 | `bg-soft` `bg-soft-strong` |
| 描边 | `border-line` `border-line-strong` |
| 文字（亮 → 暗五档） | `text-fg` `text-fg-body` `text-fg-muted` `text-fg-subtle` `text-fg-faint` |
| 强调 | `text-brand` `text-danger` `text-success` `text-warning`，配套 `bg-*-soft` |

新增 UI 一律用这些语义类，**不要再写 `bg-zinc-900`、`border-white/10` 这类直接色值**，否则浅色主题下会漏掉。媒体上的叠加层是例外：压在视频 / 封面上的徽标、控制条必须固定写 `bg-black/xx` + `text-white/xx`，因为它们永远叠在画面上，不跟随主题表面。

## 移动端竖屏

界面按「桌面为主、手机可用」设计：窄屏全部退化成单列，横向不出现滚动条。断点用 Tailwind 默认值，`max-sm`（< 640px）算手机，`md`（768px）起侧边栏。

三条全局约定都写在 `src/style.css` 末尾，改手机端观感先看那里：

| 约定 | 作用 |
| --- | --- |
| `@media (max-width: 640px)` 块 | 表单控件字号强制 16px（iOS 聚焦时不会放大整页），`h-[26~30px]` 一类按钮抬到 34~36px，手指点得中 |
| `.hover-only` | 卡片右上角的「更多 / 编辑 / 删除」原本靠 `group-hover` 显形，触摸设备没有 hover，这里在 `(hover: none)` 下常显 |
| `.no-scrollbar` / `.scroll-fade-x` | 横向滚动的导航条隐藏滚动条，两端加渐变，避免「被切掉一半的字」看起来像排版坏了 |

各页面在窄屏的具体退化方式：

- 顶栏面包屑只留「项目名 / 当前页」，项目名截到 40vw；品牌文字在小屏收起，只留方块 logo。
- 项目内导航（概览 / 资源 / 分镜 / 工作流 / 合成导出）变成横向滑动的条；**待实现的子模块在窄屏直接不显示**，点了只有占位页，白占宽度。
- 素材页、项目资源页、分镜页的标题区与操作按钮分两行，按钮等宽铺满。
- 分镜卡片在窄屏底部多出「上移 / 下移」——HTML5 拖拽排序在触摸屏上不可用，手机只能靠这两个按钮调顺序。
- 弹窗窄屏贴到 4~6vh 顶部、高度用 `dvh`，键盘弹起时不会把内容顶出屏幕。
- 视频编辑器窄屏改纵向滚动：视频 34vh + 控制条 + 时间轴 + 操作面板依次排列。
- 中英对照表在 700px 以下已经是「英文在上、中文在下」的单列布局，见 `BilingualPromptTable.vue` 的 scoped 样式。

## 大模型接入

首页左侧边栏的「大模型」进入（`#/settings/llm`），项目页右上角的滑杆图标也指向这里（后者落回上次停留的分区）。

几个定性：

- **全局，不跟项目走。** 一把 key 全项目共用；按项目复制只会让换 key 变成体力活。表在 `llm_configs`，不挂 `project_id`。
- **只收 OpenAI 兼容协议**（`POST {baseUrl}/chat/completions`）。原生 Anthropic / Gemini 协议不兼容，硬塞进来只会在测试按钮上炸。服务商预设存在 `src/lib/llm.ts`，加新服务商就是加一条。
- **地址给到 `/v1` 就行**，也认直接粘贴完整的 `/v1/chat/completions` —— 后端会判断后缀，不重复拼。
- **同一时间只有一条生效**，`is_active` 由事务切换；新建的第一条自动生效。
- **key 存在本地 SQLite 里是明文**，接口永远不回传：只给 `hasKey` 和 `keyHint`（头三尾四）。编辑弹窗留空表示不改，要清空得勾「清除密钥」。代价是备份 `data/aivideoj.db` 等于备份密钥。
- **测试按钮**发一次最小 chat completion（`max_tokens: 16`，20s 超时），成功显示延迟和回复，失败把上游 `error.message` 原样带出来 —— 「401」不如「Incorrect API key provided」有用。
- 测试用未保存的值也行：`POST /api/llm/configs/{id}/test` 接受 `{ baseUrl, model, apiKey }` 覆盖，`apiKey` 传空则用库里存的。

**消费方**：`skills/<id>/SKILL.md` 当系统提示词跑的那次调用（`POST /api/skills/{sid}/run`），以及设置页的连通性测试。生成链路要等工作流模板落地。

### 调用日志与用量统计

同一个分区下的三个页签：**接入配置 / 调用日志 / 用量统计**。

- **每次调用都落一行** `llm_calls`（成功和失败都记）：配置快照（名称 / provider / model）、类型（`skill` / `test` / `chat`）、耗时、HTTP 状态、prompt / completion / total token、请求与回复字数、错误原文。
- **请求链路也存下来**：实际打到的 `endpoint`、请求头（`Authorization` 只留 `Bearer ***`，密钥绝不落日志表）、请求体、上游原始响应。展开某一条时才走 `GET /api/llm/calls/{id}` 取 —— 列表接口刻意不返回这些大字段。
- **体积上限 64KB**：响应体超限按字节截断并补 `…[已截断，原始长度 N 字节]`；请求体不这么干 —— 直接砍字节会得到半个 JSON，前端连 messages 都拆不出来。请求体超限时按消息收缩：**≤1KB 的消息原样保留**，只把超长消息按字节占比压缩，并在顶层加 `_note` 说明，保证 JSON 合法、结构完整。
- **统计口径固定在后端**：只算最近 N 天、**排除 `kind=test`**（连通性测试是诊断行为，不该污染用量），按本地时区补零出每日序列。前端只画图，不二次聚合。
- **`config_id` 是快照不是外键**：配置删了，历史记录照样在，`configName` 还能读。
- 服务端同时打一行结构化日志：`[llm] kind=skill source=translate cfg=1 model=... status=ok http=200 latency=1234ms tokens=120+30`，跑在终端里能直接跟着看。

## 本地 ComfyUI（进程 / 资源 / 文生图）

首页左侧边栏「ComfyUI」（`#/settings/comfyui`），分两个子页签：**进程与监控**、**文生图**。前者解决「ComfyUI 谁管、显卡还剩多少」，后者是第一条真正跑通的生成链路（Qwen-Image 2.1 Turbo，提示词直接出图）。

前提是这套组合：后端跑在 **WSL**，ComfyUI 装在同一台机器的 **Windows** 上。两边靠 WSL interop（在 WSL 里直接执行 Windows 的 `.exe`）打通，不往仓库里塞 Windows 专用二进制，也不用 WMI/Win32 API。

- **配置**（`comfy_config` 单行表）：Python 解释器、ComfyUI 目录、入口文件、附加参数、端口。路径填 **Windows 路径**（`D:\ComfyUI\...`），后端翻译成 `/mnt/d/...` 再执行。便携版解释器（`python_embeded`）自动补 `-s`，不然会把用户 site-packages 混进来。
- **运行态认定是"端口上谁在监听"**，不记自己启动的 PID。好处：后端重启后照样认得上一次拉起的 ComfyUI，用户手动启动的也能接管。
- **启动**：`exec` 直接跑 Windows 的 `python.exe`（cwd 设为 ComfyUI 目录），输出写到日志文件；等到端口真正监听才返回（这台的实测冷启动 71s，上限给到 180s），进程中途退出会带着日志尾巴直接报错。
- **停止 / 重启**：`taskkill /PID <pid> /T /F` 连子进程一起收掉，再等端口释放。ComfyUI 在 Windows 上没有优雅退出的钩子，发信号等于白等。
- **监控**：物理内存查 `Win32_OperatingSystem`（shell 出一次 PowerShell，约 0.3~1s），显存走 `nvidia-smi`（WSL 自带那份报的是整块卡的占用，含 Windows 侧进程，正是要看的数）。服务端 2s 缓存，前端 3s 轮询、页面隐藏时暂停。
- **不可用时给原因，不给按钮**：非 WSL、`/proc/version` 里没有 microsoft、盘符没挂载、interop 被关，一律 `supported=false` + 具体原因（`hostwin.Detect()`）。
- **注意**：ComfyUI 默认只监听 `127.0.0.1`，WSL 侧访问不到。附加参数里要加 `--listen 0.0.0.0`，之后从 WSL 走 **Windows 网关地址**访问（不是 localhost）：本机实测 `http://172.19.128.1:8188/system_stats` 返回 200，Windows 防火墙没拦。代价是同网段也能连上这个端口。
- **启动日志落盘**：输出写到 `<数据库目录>/logs/comfyui.log`（超过 2MB 自动清空），child 的 stdout 直接指向这个文件而不是管道 —— 后端重启不会把 BrokenPipe 甩给还在跑的 ComfyUI。状态接口返回的是这个文件的末尾 16KB。

### 文生图子页签

「文生图」把 ComfyUI 里的 `Qwen2.1-拆分-05-文生图` 工作流接进了项目：左边填提示词 / 负向 / 画幅 / 像素总量 / 种子 / 提示词优化开关，右边看出图，也能翻历史。

- **工作流用导出后的 API 格式**（`server/internal/comfy/workflows/qwen_t2i.json`，`go:embed` 进二进制），不是 ComfyUI 界面里那份 UI 格式。导出时删掉了 Note / Label / rgthree Seed / easy showAnything 这些纯 UI 节点，提示词直连 `TextEncodeQwenImage21`。
- **只按节点 id 改参数**：`500` 提示词、`493` 负向、`484` 种子、`498` 画幅+像素、`486` 提示词优化开关。改模板必须同步 `workflow.go` 里的常量。
- **地址探测**：先试 `127.0.0.1:<端口>`，再试默认网关（WSL2 NAT 下的 Windows 宿主），成功缓存 30s。要指到别的机器用 `AIVIDEOJ_COMFY_URL=http://host:8188` 覆盖。
- **任务是后端的，不是页面的**：`POST /api/comfy/t2i` 提交后立刻在 `comfy_jobs` 落一行，并起一个 watcher 每 2s 问 ComfyUI，把 `queued / running / position / elapsed` 写回数据库；完成时把图从 `/view` 取回落 `<数据目录>/comfy/`、写 `comfy_images`，状态标 `done`。前端只读 `GET /api/comfy/t2i/jobs`，**切页、刷新浏览器、后端重启都不影响任务推进**（启动时 `ResumeComfy()` 会把没跑完的任务重新挂上 watcher；ComfyUI 若已重启、历史里查不到，几次之后判失败并写明原因）。
- **全站一个轮询**：轮询挂在 `App.vue`（`src/lib/comfyTasks.ts`），有任务时 2.5s、空闲 8s；侧边栏「ComfyUI」旁边显示在跑的任务数，完成/失败会弹带「去看看」的提示。文生图页签本身不再持有任何任务状态。
- 不依赖 ComfyUI 的 `/history` 做长期存储（它只在内存里，重启就没了）。
- **画幅下拉来自节点定义**（`/object_info`），ComfyUI 加了新比例这里自动多一项；连不上时用内置兜底列表。
- **提示词优化**走 ComfyUI 里的本地 Qwen3.5 改写（`ComfySwitchNode` 的 `switch`），关掉就严格按原文出图。开着单张约 35–60s，关掉 10–40s（本机实测）。

## 启动

需要 Node 20+、pnpm、Go 1.26+（`modernc.org/sqlite` 要求）。

> **平台限定：本项目只在 WSL2 / Linux / macOS 上编译和运行。** 不支持 Windows 原生环境（cmd、PowerShell、Git Bash、MSYS2 都算原生），也不提供 Windows 构建脚本或 `.exe` 产物。在 Windows 上请在 WSL2 里操作。

视频编辑功能另外需要 `ffmpeg` 与 `ffprobe` 在 PATH 上；装在别处时用 `AIVIDEOJ_FFMPEG` / `AIVIDEOJ_FFPROBE` 指路径。没装也能启动，只是打开编辑器会明确报「找不到 ffmpeg」。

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
pnpm run go:build        # 产出 server/bin/aivideoj（go build ./cmd/aivideoj）
```

`server` 启动时会自动查找 `../dist` 或 `dist`，找到就用 Go 直接托管前端（含 SPA 回落到 index.html）；找不到只提供 API。

端口用环境变量覆盖：

```bash
PORT=9000 ./bin/aivideoj
```

## 临时公网访问（Cloudflare 快速隧道）

手机 5G 上想看一眼这份界面时，用 Cloudflare 快速隧道把 8080 挂出去，不需要域名也不需要账号：

```bash
pnpm run build          # 隧道只转发一个端口，Go 得能托管 dist
pnpm dev:server         # 后端 8080（含 /api 与 dist）
./scripts/tunnel.sh start   # 打印 https://xxx.trycloudflare.com
./scripts/tunnel.sh url     # 忘了地址再取一次
./scripts/tunnel.sh stop    # 用完关掉，域名立即作废
```

脚本用 `systemd-run --user` 把 `cloudflared` 挂在用户级 unit（默认 `aivideoj-tunnel.service`）上，关掉终端不断线；端口用 `PORT=` 覆盖，unit 名用 `CF_UNIT=` 覆盖。隧道重启后域名会变，`url` 重新取一次。

**这个隧道前面没有别人替你挡人**。要么配口令，要么只在自己盯着的时候开、用完立刻 `stop`。

### 访问口令

```bash
AIVIDEOJ_PASSCODE='你的口令' pnpm dev:server    # 或 AIVIDEOJ_PASSCODE=... ./server/bin/aivideoj
```

- 配了之后除 `/login`、`/logout`、`/api/health` 外全站都要先过口令；登录状态放在签名 cookie 里，7 天有效。改口令等于让所有已登录的会话失效。
- 不配就完全和以前一样，本地开发不用天天输。
- 同一来源失败 10 次锁 10 分钟（按 `CF-Connecting-IP` 计数，经隧道进来时就是真实客户端 IP）。
- `./scripts/tunnel.sh start` 会顺手探一下这层门开没开，没开会直接警告。
- **它不是账号体系**：口令只有一个，谁拿到都能进，进去都是同一个人，没有身份区分，也没有操作审计。要「某个人能进、另一个人不能」，得上 Cloudflare Access（需要自有域名 + 命名隧道）或真正的登录系统。
- 忘记登出时访问 `/logout` 清掉本地会话。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |
| GET | `/api/capabilities` | 当前部署的能力，返回 `{ editing, editingReason? }`；没有 ffmpeg 时 `editing:false`，前端据此隐藏编辑入口 |
| GET | `/api/projects?sort=updated\|created\|name` | 项目列表，返回 `{ items: [...] }` |
| POST | `/api/projects` | 新建项目，body `{ "name": "...", "description": "...", "defaultRatio": "16:9" }` |
| GET | `/api/projects/{id}` | 单个项目 |
| PATCH | `/api/projects/{id}` | 局部更新，未传的字段不改 |
| DELETE | `/api/projects/{id}` | 删除，返回 204 |
| GET | `/api/projects/{id}/shots` | 分镜列表（含候选），返回 `{ items: [...] }` |
| POST | `/api/projects/{id}/shots` | 新建分镜，body `{ name, shotType?, ratio?, durationSec?, note? }` |
| PATCH | `/api/projects/{id}/shots/{sid}` | 局部更新分镜，未传的字段不改 |
| DELETE | `/api/projects/{id}/shots/{sid}` | 删除分镜及其候选记录，返回 204 |
| POST | `/api/projects/{id}/shots/reorder` | 排序，body `{ "ids": [3,1,2] }`（必须与当前集合完全一致） |
| POST | `/api/projects/{id}/shots/{sid}/takes` | 挂候选，body `{ resourceId, seed?, note? }`；`resourceId` 是素材 ID 且必须已引用进本项目；第一条自动成为主版本 |
| DELETE | `/api/projects/{id}/shots/{sid}/takes/{tid}` | 移除候选（不动素材文件） |
| POST | `/api/projects/{id}/shots/{sid}/takes/{tid}/primary` | 切换主版本 |
| GET | `/api/assets?kind=&q=&limit=` | 素材库列表（全局），`kind` 可选 `video/image/audio/text`，`q` 搜名称与提示词 |
| POST | `/api/assets` | multipart 上传进素材库，可一次多文件；返回 `{ items, errors }` |
| POST | `/api/assets/text` | 直接写入一段文本素材，body `{ "name": "...", "content": "..." }` |
| POST | `/api/assets/from-comfy` | 把出图产物另存进素材库，body `{ "imageIds": [1,2] }`；提示词 / 种子 / 尺寸 / 耗时整份写进 `meta` |
| GET | `/api/assets/{aid}/file` | 取文件本体，支持 Range；`?download=1` 转附件下载 |
| DELETE | `/api/assets/{aid}` | 真删素材（记录 + 磁盘文件 + 各项目引用 + 分镜候选），返回 204 |
| GET | `/api/projects/{id}/resources` | 本项目引用到的素材，返回 `{ items: [...] }` |
| POST | `/api/projects/{id}/resources` | 建引用，body `{ "assetIds": [3,5] }`；返回项目当前完整列表 |
| GET | `/api/projects/{id}/resources/{rid}/file` | 兼容老地址，等同于 `/api/assets/{rid}/file` |
| DELETE | `/api/projects/{id}/resources/{rid}` | 只解除引用（素材本体留在素材库），返回 204 |
| GET | `/api/projects/{id}/resources/{rid}/media` | 视频元数据 `{duration,width,height,fps,videoCodec,audioCodec,hasAudio,rotation}` |
| GET | `/api/projects/{id}/resources/{rid}/filmstrip?frames=24&width=160` | 时间轴胶片条（横排雪碧图 JPEG，带 `X-Frame-Count`，磁盘缓存） |
| POST | `/api/projects/{id}/resources/{rid}/clip` | 截取片段，body `{start,end,name?}` → `202 {job}` |
| POST | `/api/projects/{id}/resources/{rid}/frame` | 抽单帧，body `{time,name?}` → `202 {job}` |
| POST | `/api/projects/{id}/resources/{rid}/audio` | 提取音频，body `{start,end,name?}` → `202 {job}` |
| GET | `/api/jobs/{jid}` | 编辑任务状态 `{status,progress,error,asset}`；`asset` 是产物素材，已自动引用进当前项目 |
| GET | `/api/llm/configs` | 大模型接入配置列表，`{ items: [...] }`，生效的排最前 |
| POST | `/api/llm/configs` | 新增配置，body `{ name, provider, baseUrl, apiKey, model, temperature, maxTokens }`；第一条自动生效 |
| PATCH | `/api/llm/configs/{lid}` | 局部更新；`apiKey` 为空表示不改，`clearKey: true` 才清空 |
| DELETE | `/api/llm/configs/{lid}` | 删除配置，返回 204 |
| POST | `/api/llm/configs/{lid}/activate` | 切换生效配置（全局唯一），返回该配置 |
| POST | `/api/llm/configs/{lid}/test` | 连通性测试，可传 `{ baseUrl?, model?, apiKey? }` 覆盖；返回 `{ ok, latencyMs, reply, error, endpoint, model, totalTokens, promptTokens }` |
| GET | `/api/llm/calls` | 调用日志，`?kind=skill\|test\|chat&status=ok\|error&limit=50&offset=0`，返回 `{ items, total, limit, offset }`；**不含**请求/响应体 |
| GET | `/api/llm/calls/{cid}` | 单条完整记录，额外含 `endpoint` / `requestHeaders`（脱敏）/ `requestBody` / `responseBody` |
| DELETE | `/api/llm/calls` | 清空调用日志，`?kind=` 可只清一类；返回 `{ deleted }` |
| GET | `/api/llm/usage` | 用量统计，`?days=7\|14\|30`（1~90），返回 `{ days, totals, daily, models }`，口径排除 `kind=test` |
| GET | `/api/skills` | 扫描技能目录，返回 `{ items, dir }`；`dir` 是实际扫的绝对路径 |
| GET | `/api/skills/{sid}` | 单个技能，含 `body`（SKILL.md 去掉 frontmatter 的正文） |
| POST | `/api/skills/{sid}/run` | 把 SKILL.md 正文当 system、body `{ "input": "..." }` 当 user，用**生效中**的模型配置跑一次，返回 `{ text, model, latencyMs, skill }`；没有生效配置时 400，上游报错原话以 502 返回 |
| GET | `/api/videos` | 早期演示任务列表（待删） |
| POST | `/api/videos` | 早期演示任务（待删） |

```bash
curl -X POST http://127.0.0.1:8080/api/projects \
  -H 'Content-Type: application/json' \
  -d '{"name":"雾港 · 赛博短片","description":"三幕结构概念片","defaultRatio":"16:9"}'
```

项目字段：`id / name / description / cover / defaultRatio / shotCount / durationSec / createdAt / updatedAt`。

- `cover` 是色板 key（`aurora`、`jade` …），不是图片路径 —— 真封面上线前先用颜色区分。
- `shotCount` / `durationSec` 由分镜表现算：时长优先用主版本候选的真实片长，没有候选或探测不到时回退到分镜的计划时长。
- 名称长度上限 80 字，描述 200 字，比例只接受 `16:9 / 9:16 / 1:1 / 4:3`，由后端强校验。

分镜字段：`id / projectId / position / name / shotType / ratio / durationSec / note / promptEn / promptZh / promptResourceId / takes / primaryTakeId / createdAt / updatedAt`。

- `position` 从 1 连续排列，即成片顺序；拖拽卡片会整体重排。
- `shotType` 取 `I2VA / T2VA / Ref2VA`，非法值回落 `T2VA`：I2VA 要挂首帧参考图、T2VA 不需要额外素材、Ref2VA 用参考图锁人物与场景。它只决定生成走哪套模板，不承载画面描述。
- 候选（Take）字段：`id / shotId / resourceId / resourceName / url / size / seed / note / isPrimary / durationSec / createdAt`。
- 一个分镜同时只能有一个主版本，由 `takes(shot_id) WHERE is_primary = 1` 的部分唯一索引在库层兜住，不靠应用层自觉。
- 候选指向素材 ID；素材被删除、或被从项目里移出引用时候选一起消失，后端会自动给失去主版本的分镜补一条最新的。
- 这一版候选只能从项目已引用的视频素材里挑（例如编辑器截出来的片段）。ComfyUI 生成链路要等工作流模板模块，表里预留了 `seed`。
- 提示词分 `promptEn`（直接喂模型的英文原文）与 `promptZh`（只给界面读的中文翻译），两者都有就写、都没有就留空。
- `promptResourceId` 指向一份 `kind=text` 的素材：分镜保存提示词时，后端把中英两份一起写成 `提示词-SH01 <分镜名>.md` 进素材库，并自动引用进该项目。这份文件**只有一个写入方**（`ShotStore.syncPromptResource`），内容随分镜改名、翻译、改词一起更新；在项目里移出它，下次保存会自动重建，删分镜则连素材一起清掉。

素材字段：`id / name / kind / ext / mime / size / url / source / meta / refCount / createdAt`，`kind` 为 `video | image | audio | text`，`source` 为 `upload | text | comfy | edit | prompt`，`meta` 是来源相关的 JSON（ComfyUI：`prompt / negativePrompt / seed / width / height / aspectRatio / megapixels / enhancePrompt / elapsedMs / promptId / workflow`；剪辑：`operation / fromAssetId / start / end / time`）。

- 类型由**扩展名**判定，不看请求头的 Content-Type。白名单：视频 `mp4 m4v mov webm mkv avi`，图片 `jpg jpeg png webp gif bmp avif`，音频 `mp3 wav m4a aac flac ogg opus`，文本 `txt md json srt vtt csv log yaml yml`。不支持的格式整批拒收并在 `errors` 里逐条说明，不影响同批其它文件。
- 不收 `svg`：文件是按 `Content-Type` 内联返回的，SVG 能在本站源下执行脚本，等于给上传方开了个 XSS 口子。
- 上限：单文件 2 GiB，单次请求合计 4 GiB，手写文本 1 MiB。
- 上传是流式的（`MultipartReader` 直接拷到磁盘），不把整个视频读进内存。
- 删项目只级联删 `project_assets` 引用和分镜，素材本体留在素材库；删素材才会删磁盘文件。

### 本地 ComfyUI

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/comfy/config` | 启动配置 + 当前机器能否控制 Windows（`env.supported/reason`） |
| PUT | `/api/comfy/config` | 整体覆盖五个字段；端口 1-65535 |
| GET | `/api/comfy/status` | `supported / configured / port / running / pid / process / logTail / lastError`，1.5s 缓存 |
| GET | `/api/comfy/stats` | Windows 内存 `{totalMB,usedMB,freeMB,percent}` + 每张卡 `{name,totalMB,usedMB,percent,utilPercent,tempC}`，2s 缓存 |
| POST | `/api/comfy/start` | 等到端口监听才返回，失败响应体是 `{status,error}`（HTTP 400） |
| POST | `/api/comfy/stop` | 按端口找到进程树 `taskkill /T /F`，等端口释放 |
| POST | `/api/comfy/restart` | 先停后起；没在跑时等同启动 |
| GET | `/api/comfy/t2i/meta` | `reachable / url / reason` + 画幅选项（取自 `/object_info`）+ 默认参数 |
| POST | `/api/comfy/t2i` | 提交工作流，返回 `{promptId, seed}`；提示词为空或参数越界返回 400 |
| GET | `/api/comfy/t2i/jobs` | 最近任务（含运行中），每条带 `status / position / elapsedMs / error / images` |
| GET | `/api/comfy/t2i/{pid}` | 单个任务；只读数据库，不等 ComfyUI |
| GET | `/api/comfy/images` | 历史出图记录（默认 40 条，上限 200） |
| GET | `/api/comfy/images/{id}/file` | 图片本体（immutable 长缓存，支持 Range） |

## 现状

已落地：

1. **首页项目模块** —— SQLite 存储 + 列表 / 新建 / 编辑 / 删除 / 排序；
2. **首页「素材」模块** —— 全局素材库：上传视频 / 图片 / 音频 / 文本、手写文本、按类型筛选、按名称或提示词搜索、在线预览（视频可拖进度条、图片按原比例看大图）、下载、删除；ComfyUI 出图可一键「保存到素材」并带上提示词 / 种子 / 参数；路由 `#/assets`；
3. **项目内「资源」子模块** —— 只能从素材库引用（多选弹窗，已加入的置灰），按类型筛选、预览、下载；删除只解除引用，素材本体不动；路由 `#/p/<id>/resources`；
4. **项目内「分镜」子模块** —— 分镜 CRUD、拖拽排序、候选版本管理（挂资源 / 切换主版本 / 移除候选）、计划时长与成片时长统计；路由 `#/p/<id>/shots`；
   分镜详情是**独立页面**（`#/p/<id>/shots/<sid>`）而不是弹窗：顶部一条参数卡（类型 / 比例 / 计划时长 / 创建 / 提示词资源）；详情页不再挂候选（T2VA 本来就没有候选，其余类型的成片片段统一在「资源」里管）；类型为 `T2VA` 时下面是**两个 Tab**的提示词区 —— Tab1「英文原文」是可编辑的 textarea（直接喂模型的那一份，保留原始换行）；Tab2「中英对照」不用 textarea，而是 `components/BilingualPromptTable.vue` 画的逐句对照表：英文按句号切句一句一行，右边同一行就是这句的中文，中文单元格 `contenteditable(plaintext-only)` 可点进去直接改（回车不加行、粘贴落成纯文本、按原行号原位回写）。两侧共用**同一个滚动容器**，所以同步滚动是布局的副产品、零误差；句数与行数不一致时表头会打黄条告警（错位比缺译更难发现）。原文与译文都**自动保存**（停止输入 700ms 落库，页面显示保存状态），译文翻完立即入库；
5. **视频编辑器** —— 资源页视频卡片上的铅笔图标进入，PR 式时间轴（尺标 / 胶片条 / 播放头 / 可拖入出点 / 逐帧步进 / 范围循环），三条产出：截取片段、抽取单帧、提取音频；
6. **设置分区** —— 首页左侧边栏里「项目 / 素材 / 大模型 / ComfyUI / Agent SKILL / 通用配置」并列同级，路由 `#/settings/:section`：
   - **大模型**：配置多条 OpenAI 兼容接入（DeepSeek / 通义 / Kimi / 智谱 / OpenAI / Ollama / 自定义中转），支持连通性测试、切换生效配置、带着旧 key 编辑；
   - **ComfyUI**：两个子页签 —— 进程与监控（启停 / 内存显存）、文生图（Qwen-Image 2.1 Turbo 提示词出图 + 历史）；
   - **通用配置**：目前只有分区与规划条目，后端接口未接。

编辑器的几个约定：

- **产物一律是新素材，原片不动，并自动引用进当前项目。** 编辑不可逆，用户要能回头看一眼原片；而且素材是不可变对象，分镜引用和工作流输入都指着它。
- **产物统一编码**：片段 `mp4(H.264/AAC)`、音频 `m4a(AAC)`、帧 `jpg`。不沿用源容器 —— mkv/avi 前端 `<video>` 放不了，剪完还得再转一次。
- **重编码而非 `-c copy`**：copy 只能切在关键帧上，剪 3.2 秒可能给你 5 秒。代价是慢一点，换来的是帧级准确。
- 截取和提音频共用同一组入出点，抽帧用播放头位置；时间码可以手输（`00:03.480`、`3.5`、`0:03` 都认）。
- 任务走异步 + 轮询（`/api/jobs/{id}`），同时最多两个 ffmpeg，队列里的显示「排队中」。

还没做，按依赖顺序：

1. **工作流模板** —— 导入 API 格式 JSON + 字段映射（把节点参数映射成「提示词 / 比例 / 时长」）；
2. **生成链路** —— 分镜参数 + 模板 → ComfyUI `/prompt` 提交 → WS 进度 → 产物自动落成一条候选；
3. **合成导出** —— 按分镜顺序取主版本 + ffmpeg 出片。

分镜模块的边界：编排与候选管理已经可用，但「生成」按钮不存在 —— 没有工作流模板就没有可提交的参数，硬编码一个默认工作流只会制造假功能。

编辑器的后续（按需要再做）：多段入出点拼一条时间线、转场、字幕轨、把时间轴缩放做进来。
`/api/videos` 那套内存任务是最早期的脚手架，等生成链路落地后删掉。
