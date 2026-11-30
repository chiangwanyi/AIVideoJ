package api

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
)

// Handler 返回可以直接挂到 http.Server 上的处理器：业务路由 + 中间件 + 可选的静态前端。
// distDirs 为空表示不托管前端（嵌入式场景，前端在 APK 里由 WebView 自己加载）。
func (s *Server) Handler(distDirs []string) http.Handler {
	var h http.Handler = s.routes(distDirs)
	// 口令门必须在最里层（紧贴路由）：静态资源和 API 一起拦，漏一个都等于没拦。
	// 外层是 CORS 和日志——OPTIONS 预检不带 cookie，不能要求口令。
	if s.auth != nil {
		h = s.auth.middleware(h)
	}
	return withLog(withCORS(h))
}

// routes 装配全部接口。
func (s *Server) routes(distDirs []string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/capabilities", s.getCapabilities)

	// 项目
	mux.HandleFunc("GET /api/projects", s.listProjects)
	mux.HandleFunc("POST /api/projects", s.createProject)
	mux.HandleFunc("GET /api/projects/{id}", s.getProject)
	mux.HandleFunc("PATCH /api/projects/{id}", s.updateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.deleteProject)

	// 素材库（全局）：视频 / 图片 / 音频 / 文本都在这里，不属于任何项目
	mux.HandleFunc("GET /api/assets", s.listAssets)
	mux.HandleFunc("POST /api/assets", s.uploadAssets)
	mux.HandleFunc("POST /api/assets/text", s.createTextAsset)
	mux.HandleFunc("POST /api/assets/from-comfy", s.importComfyAssets)
	mux.HandleFunc("GET /api/assets/{aid}/file", s.serveAssetFile)
	mux.HandleFunc("DELETE /api/assets/{aid}", s.deleteAsset)

	// 项目资源 = 对素材的引用：只能加引用 / 解除引用，不能上传
	mux.HandleFunc("GET /api/projects/{id}/resources", s.listProjectResources)
	mux.HandleFunc("POST /api/projects/{id}/resources", s.linkProjectResources)
	mux.HandleFunc("DELETE /api/projects/{id}/resources/{rid}", s.unlinkProjectResource)
	// 兼容老地址：候选和编辑器历史上按「项目 + 资源 ID」拼文件地址，ID 就是素材 ID
	mux.HandleFunc("GET /api/projects/{id}/resources/{rid}/file", s.serveAssetFile)

	// 视频编辑（时间轴）：元数据 / 胶片条 / 截取 / 抽帧 / 提音频
	// 编辑对象是素材，产物会注册成新素材并自动引用进当前项目
	mux.HandleFunc("GET /api/projects/{id}/resources/{rid}/media", s.resourceMedia)
	mux.HandleFunc("GET /api/projects/{id}/resources/{rid}/filmstrip", s.resourceFilmstrip)
	mux.HandleFunc("POST /api/projects/{id}/resources/{rid}/clip", s.clipResource)
	mux.HandleFunc("POST /api/projects/{id}/resources/{rid}/frame", s.frameResource)
	mux.HandleFunc("POST /api/projects/{id}/resources/{rid}/audio", s.audioResource)
	mux.HandleFunc("GET /api/jobs/{jid}", s.getJob)

	// 分镜与候选：分镜排序即成片顺序，候选是同一分镜的多个版本
	mux.HandleFunc("GET /api/projects/{id}/shots", s.listShots)
	mux.HandleFunc("POST /api/projects/{id}/shots", s.createShot)
	mux.HandleFunc("POST /api/projects/{id}/shots/reorder", s.reorderShots)
	mux.HandleFunc("PATCH /api/projects/{id}/shots/{sid}", s.updateShot)
	mux.HandleFunc("DELETE /api/projects/{id}/shots/{sid}", s.deleteShot)
	mux.HandleFunc("POST /api/projects/{id}/shots/{sid}/takes", s.addShotTake)
	mux.HandleFunc("DELETE /api/projects/{id}/shots/{sid}/takes/{tid}", s.deleteShotTake)
	mux.HandleFunc("POST /api/projects/{id}/shots/{sid}/takes/{tid}/primary", s.setPrimaryTake)

	// 早期演示任务，等 ComfyUI 接入后替换
	mux.HandleFunc("GET /api/videos", s.listTasks)
	mux.HandleFunc("POST /api/videos", s.createTask)

	// 大模型接入配置：全局设置，不挂项目
	mux.HandleFunc("GET /api/llm/configs", s.listLlmConfigs)
	mux.HandleFunc("POST /api/llm/configs", s.createLlmConfig)
	mux.HandleFunc("PATCH /api/llm/configs/{lid}", s.updateLlmConfig)
	mux.HandleFunc("DELETE /api/llm/configs/{lid}", s.deleteLlmConfig)
	mux.HandleFunc("POST /api/llm/configs/{lid}/activate", s.activateLlmConfig)
	mux.HandleFunc("POST /api/llm/configs/{lid}/test", s.testLlmConfig)

	// 大模型调用日志与用量统计
	mux.HandleFunc("GET /api/llm/calls", s.listLlmCalls)
	mux.HandleFunc("GET /api/llm/calls/{cid}", s.getLlmCall)
	mux.HandleFunc("DELETE /api/llm/calls", s.clearLlmCalls)
	mux.HandleFunc("GET /api/llm/usage", s.llmUsage)

	// 技能：SKILL.md 当系统提示词，用生效的模型配置跑一次
	mux.HandleFunc("GET /api/skills", s.listSkills)
	mux.HandleFunc("GET /api/skills/{sid}", s.getSkill)
	mux.HandleFunc("POST /api/skills/{sid}/run", s.runSkill)

	// 本地 ComfyUI（跑在 Windows 侧）：配置 / 进程控制 / 资源监控
	mux.HandleFunc("GET /api/comfy/config", s.getComfyConfig)
	mux.HandleFunc("PUT /api/comfy/config", s.updateComfyConfig)
	mux.HandleFunc("GET /api/comfy/status", s.comfyStatus)
	mux.HandleFunc("GET /api/comfy/stats", s.comfyStats)
	mux.HandleFunc("POST /api/comfy/start", s.comfyStart)
	mux.HandleFunc("POST /api/comfy/stop", s.comfyStop)
	mux.HandleFunc("POST /api/comfy/restart", s.comfyRestart)

	// 文生图（Qwen-Image 2.1 Turbo）：提交工作流 / 轮询 / 历史图
	mux.HandleFunc("GET /api/comfy/t2i/meta", s.comfyT2IMeta)
	mux.HandleFunc("POST /api/comfy/t2i", s.comfyT2IGenerate)
	mux.HandleFunc("GET /api/comfy/t2i/jobs", s.comfyT2IJobs)
	mux.HandleFunc("GET /api/comfy/t2i/{pid}", s.comfyT2IStatus)
	mux.HandleFunc("GET /api/comfy/images", s.comfyImages)
	mux.HandleFunc("GET /api/comfy/images/{id}/file", s.comfyImageFile)

	// 生产模式下（前端已 build）由 Go 直接托管 dist；开发时前端走 Vite dev server。
	// 从项目根跑服务时是 ../dist，编译后在别处跑则可能是同级的 dist。
	for _, dir := range distDirs {
		if h, ok := spaHandler(dir); ok {
			mux.Handle("/", h)
			log.Printf("serving frontend from %s", dir)
			break
		}
	}
	return mux
}

// spaHandler 托管前端构建产物，未命中的路径回落到 index.html（前端路由友好）。
func spaHandler(root string) (http.Handler, bool) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, false
	}
	fs := http.FileServer(http.Dir(root))
	index := filepath.Join(root, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if _, err := os.Stat(filepath.Join(root, filepath.Clean(r.URL.Path))); err == nil {
				// 构建产物文件名带 hash，内容一变文件名就变，可以放心长缓存
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				fs.ServeHTTP(w, r)
				return
			}
		}
		// index.html 必须每次回源校验：否则重新构建后，手机浏览器还在用旧页面去请求旧 hash
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, index)
	}), true
}
