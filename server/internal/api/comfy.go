package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"aivideoj/server/internal/hostwin"
	"aivideoj/server/internal/store"
)

// 本地 ComfyUI 模块：启动 / 停止 / 重启 + Windows 侧内存、显存监控。
//
// 这一层只做参数校验和错误映射；真正的进程操作用 hostwin.Manager，配置落在 comfy_config 单行表。
// 后端在 WSL、ComfyUI 在 Windows，所以「启动」实际是借 WSL interop 拉起 Windows 进程。

type comfyConfigResponse struct {
	Config store.ComfyConfig `json:"config"`
	Env    hostwin.Env       `json:"env"`
}

func (s *Server) loadComfy() (store.ComfyConfig, error) {
	if s.comfyCfg == nil {
		return store.ComfyConfig{MainPy: "main.py", Port: 8188}, nil
	}
	return s.comfyCfg.Get()
}

func specOf(c store.ComfyConfig) hostwin.Config {
	return hostwin.Config{
		PythonExe: c.PythonExe,
		Dir:       c.Dir,
		MainPy:    c.MainPy,
		Args:      c.Args,
		Port:      c.Port,
	}
}

// GET /api/comfy/config
func (s *Server) getComfyConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.loadComfy()
	if err != nil {
		logServerError("读取 ComfyUI 配置", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, comfyConfigResponse{Config: cfg, Env: hostwin.Detect()})
}

// PUT /api/comfy/config
func (s *Server) updateComfyConfig(w http.ResponseWriter, r *http.Request) {
	var in store.ComfyConfig
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	in.PythonExe = strings.TrimSpace(in.PythonExe)
	in.Dir = strings.TrimSpace(in.Dir)
	in.MainPy = strings.TrimSpace(in.MainPy)
	in.Args = strings.TrimSpace(in.Args)
	if in.MainPy == "" {
		in.MainPy = "main.py"
	}
	if in.Port == 0 {
		in.Port = 8188
	}
	if in.Port < 1 || in.Port > 65535 {
		writeError(w, http.StatusBadRequest, "端口必须在 1-65535 之间")
		return
	}
	if s.comfyCfg == nil {
		writeError(w, http.StatusServiceUnavailable, "配置存储不可用")
		return
	}
	saved, err := s.comfyCfg.Save(in)
	if err != nil {
		logServerError("保存 ComfyUI 配置", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, comfyConfigResponse{Config: saved, Env: hostwin.Detect()})
}

// GET /api/comfy/status
func (s *Server) comfyStatus(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadComfy()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.comfy.Status(ctx, specOf(cfg)))
}

// POST /api/comfy/start
func (s *Server) comfyStart(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadComfy()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 冷启动要加载自定义节点，180s 是 hostwin 内部的上限，这里放宽到 210s 兜底。
	ctx, cancel := context.WithTimeout(r.Context(), 210*time.Second)
	defer cancel()

	st, err := s.comfy.Start(ctx, specOf(cfg))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, comfyActionResponse{Status: st, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, comfyActionResponse{Status: st})
}

// POST /api/comfy/stop
func (s *Server) comfyStop(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadComfy()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()

	st, err := s.comfy.Stop(ctx, specOf(cfg))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, comfyActionResponse{Status: st, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, comfyActionResponse{Status: st})
}

// POST /api/comfy/restart
func (s *Server) comfyRestart(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadComfy()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 400*time.Second)
	defer cancel()

	st, err := s.comfy.Restart(ctx, specOf(cfg))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, comfyActionResponse{Status: st, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, comfyActionResponse{Status: st})
}

// comfyActionResponse 让前端在同一次响应里拿到「最新状态 + 失败原因」，
// 不用失败后再补一次 /status。
type comfyActionResponse struct {
	Status hostwin.Status `json:"status"`
	Error  string         `json:"error,omitempty"`
}

// GET /api/comfy/stats —— Windows 物理内存 + 显存
func (s *Server) comfyStats(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, hostwin.StatsSnapshot(ctx))
}
