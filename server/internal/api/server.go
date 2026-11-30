// Package api 是 HTTP 层：路由装配、请求解析、响应编码、错误到状态码的映射。
//
// 这一层不做 SQL，也不直接调 ffmpeg —— 持久化交给 store，媒体处理交给 media。
// Handler 只负责「校验输入 → 调下层 → 写响应」，这样换传输方式或换存储都不牵一发动全身。
package api

import (
	"aivideoj/server/internal/comfy"
	"aivideoj/server/internal/hostwin"
	"aivideoj/server/internal/skill"
	"aivideoj/server/internal/store"
)

// Server 是一组 handler 的依赖集合。字段全部私有，外部只能通过 New 构造，
// 免得有人半路塞一个零值 store 进来。
type Server struct {
	projects  *store.ProjectStore
	resources *store.ResourceStore
	shots     *store.ShotStore
	llm       *store.LlmStore
	llmCalls  *store.LlmCallStore
	skills    *skill.Registry
	comfyCfg  *store.ComfyStore
	comfy     *hostwin.Manager

	// 出图：comfyClient 负责找 ComfyUI 地址，comfyT2I 负责工作流与产物落盘。
	comfyClient *comfy.Client
	comfyT2I    *comfy.Service

	jobs  *jobStore  // ffmpeg 编辑任务（内存态，过期即清）
	tasks *taskStore // 早期演示用的内存任务，等 ComfyUI 接入后删除

	// auth 共享口令。nil 表示没配 AIVIDEOJ_PASSCODE，整层不启用。
	auth *passcode
}

// Options 是组装 Server 所需的依赖。所有 store 必须由调用方用同一个 *sql.DB 构造，
// 保证一个进程只有一套连接池。
type Options struct {
	Projects  *store.ProjectStore
	Resources *store.ResourceStore
	Shots     *store.ShotStore
	LLM       *store.LlmStore
	LLMCalls  *store.LlmCallStore
	Skills    *skill.Registry
	Comfy     *store.ComfyStore
	// ComfyImages 是文生图产物记录；ComfyDir 是图本体落盘目录（通常 <data>/comfy）。
	// 两者都为空时出图相关接口直接报「未初始化」，进程控制不受影响。
	ComfyImages *store.ComfyImageStore
	ComfyJobs   *store.ComfyJobStore
	ComfyDir    string
	// LogDir 服务端日志目录，ComfyUI 的启动输出落在 <LogDir>/comfyui.log。
	// 空表示不落盘。放在数据库同级的 logs/ 下，跟 data/ 一起被忽略。
	LogDir string
	// Passcode 访问口令（AIVIDEOJ_PASSCODE）。空表示不启用；
	// 非空时除了 /login、/logout、/api/health，全站都要先通过口令。
	Passcode string
}

func New(o Options) *Server {
	skills := o.Skills
	if skills == nil {
		skills = skill.NewRegistry(nil)
	}
	client := comfy.NewClient()
	s := &Server{
		comfyClient: client,
		projects:    o.Projects,
		resources:   o.Resources,
		shots:       o.Shots,
		llm:         o.LLM,
		llmCalls:    o.LLMCalls,
		skills:      skills,
		comfyCfg:    o.Comfy,
		comfy:       hostwin.NewManager(o.LogDir),
		jobs:        newJobStore(),
		tasks:       newTaskStore(),
		auth:        newPasscode(o.Passcode),
	}
	if o.ComfyImages != nil && o.ComfyJobs != nil {
		s.comfyT2I = comfy.NewService(client, o.ComfyJobs, o.ComfyImages, o.ComfyDir)
	}
	return s
}

// ResumeComfy 让上次没跑完的出图任务重新挂上后台跟踪。
// 放在 Handler 之前调用：任务状态自己会推进，不依赖有没有前端在轮询。
func (s *Server) ResumeComfy() {
	if s.comfyT2I == nil {
		return
	}
	cfg, err := s.loadComfy()
	if err != nil {
		return
	}
	s.comfyT2I.Resume(cfg.Port)
}
