# AIVideoJ · Web 设计说明（v0 草案）

原型：`design/prototype.html`（单文件静态页，直接浏览器打开，无需构建）

## 1. 产品定位判断

生成能力在 ComfyUI，AIVideoJ 不重复造。价值集中在三件 ComfyUI 自己不做的事：

1. **组织**：以项目为单位管理素材、镜头、参数、产出，跨会话可追溯。
2. **复用**：把 ComfyUI 工作流包装成「带参数表单的模板」，非节点党也能用。
3. **收口**：镜头有了之后，排序、配乐、导出成片。

所以 AIVideoJ 本质是一个 **本地优先的素材/任务管理器 + ComfyUI 客户端 + ffmpeg 封装**，不是又一个生成前端。

## 2. 页面地图

```
项目列表  #/
└── 项目  #/:pid/shots           镜头网格（默认落地页）
     ├── #/:pid/composer         生成镜头：选工作流 → 参数 → 提交
     ├── #/:pid/assets           素材库：图片/视频/音频/产出
     ├── #/:pid/workflows        工作流模板管理
     └── #/:pid/export           合成导出：时间线 + ffmpeg
全局：右侧任务队列抽屉（任何页面可开）
```

设计取舍：

- **落地页是镜头，不是表单。** 用户回到项目想先看"我做到哪了"，不是先看输入框。
- **生成是项目内动作**，不是全局动作。所有产出必须能挂回某个项目、某个镜头。
- **任务队列是全局常驻抽屉**，不占主区域。跑长任务时用户照样能改别的镜头。
- **不提供"素材库（全局）"页面。** 素材属于项目，跨项目复用用「引用」而不是「共享目录」，否则目录结构会被搞乱。

## 3. 数据模型

```ts
Project   { id, name, desc, cover, defaultRatio, defaultWorkflowId, dir }
Asset     { id, projectId, kind: image|video|audio|clip, path, thumb, meta, tags[] }
Workflow  { id, name, jsonPath, nodeCount, fieldMap, tag }   // fieldMap 把节点映射成用户可填项
Shot      { id, projectId, no, name, prompt, workflowId, params, seed,
            state: idle|queued|running|done|failed, dur, primaryTakeId }
Take      { id, shotId, seed, params, path, thumb, createdAt, rating }  // 一次抽卡 = 一条 Take
Timeline  { projectId, items: [{ shotId, takeId, in, out, transition }], audioId, out }
Task      { id, projectId, shotId?, workflowId, promptId, state, progress, startedAt }
```

**Shot / Take 分离是关键。** 一个镜头抽 5 次，产出 5 条 Take，共享同一个 prompt 与工作流，只有 seed/参数不同。谁做主版本是 Take 上的标志位，不是覆盖文件。做成"再生成就覆盖上一个视频"的产品，用户三天内就会开始骂人。

## 4. 状态机

```
Shot: idle → queued → running → done
                      ↘ failed → (retry) queued
Task: 由 ComfyUI 的 /prompt 返回 prompt_id，状态从 WS 事件推导
```

进度**不要轮询**。ComfyUI 有 `ws://127.0.0.1:8188/ws?clientId=`，推 `executing` / `progress` / `executed` 事件。Go 侧建一条 WS 长连接，转成 SSE 推给前端，前端 EventSource 订阅。

⚠️ 要处理的情况：ComfyUI 进程重启后队列丢失 → 启动时把 `running`/`queued` 的 Shot 标成 `failed`（原因：ComfyUI 不可达），别让 UI 永远转圈。

## 5. 与 ComfyUI 的对接点

| 动作 | 调用 |
| --- | --- |
| 提交生成 | `POST /prompt` body `{prompt: <API格式工作流>, client_id}` |
| 查队列 | `GET /queue` |
| 查历史 | `GET /history/{prompt_id}` |
| 中断 | `POST /interrupt` |
| 实时进度 | `WS /ws?clientId=xxx` |
| 取产物 | 工作流末端 SaveVideo/SaveImage 的 filename → `GET /view?filename=` |

**工作流导入后必须做字段映射**：把 `CLIPTextEncode.text` → 提示词、`EmptyLatentImage.width/height` → 比例、`KSampler.seed` → 种子。映射结果存 `Workflow.fieldMap`，之后生成页只渲染这几个字段。没有这一步，用户就得手工改 JSON。

## 6. API 草案（Go 侧）

```
GET    /api/projects
POST   /api/projects
GET    /api/projects/:id
GET    /api/projects/:id/shots
POST   /api/projects/:id/shots          # 创建镜头并投递到 ComfyUI
POST   /api/shots/:id/regenerate
GET    /api/projects/:id/assets
POST   /api/projects/:id/assets         # multipart 上传
GET    /api/workflows
POST   /api/workflows                   # 导入 JSON + fieldMap
GET    /api/comfy/status                # 连接状态 + 队列 + 显存
GET    /api/events                      # SSE：任务进度
POST   /api/projects/:id/export         # 调 ffmpeg 合成
```

## 7. 落地顺序（别一次做完）

1. **存储层先做对**：SQLite + 磁盘目录约定（`projects/<id>/{assets,shots,out}`）。这一步错了后面全要返工。
2. **ComfyUI 真实链路**：导一个能跑的文生视频工作流，打通 提交 → WS 进度 → 取产物 回写 Take。这是整个产品的命门，先验证它。
3. **工作流字段映射 UI**。做完第 2 步你会发现参数硬编码无法扩展。
4. **ffmpeg 合成**：镜头按序 concat，先不做转场。
5. 最后才是素材库标签、搜索、多项目切换这类体验层。

## 8. 原型里刻意没做的

- 多用户/权限：本地单机工具，不需要。
- 云端同步：先把本地跑通。
- 节点图编辑：ComfyUI 自带，不重复做。要改工作流就跳过去改。
- 视频预览的真实播放：原型用色块占位，落地时直接 `<video src>` 指向本地文件。
