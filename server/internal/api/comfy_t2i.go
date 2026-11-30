package api

import (
	"context"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aivideoj/server/internal/comfy"
)

// 文生图：把 Qwen-Image 2.1 Turbo 工作流接到设置页的 ComfyUI 分区下。
//
// 前后端都按「提交 → promptId → 轮询」走，和 ffmpeg 任务同一套习惯：
// 生成一次要几十秒，同步等会把 HTTP 连接吊住，也没法显示排队位置。

// GET /api/comfy/t2i/meta —— 画幅选项、默认参数、ComfyUI 是否连得上
func (s *Server) comfyT2IMeta(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadComfy()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	out := struct {
		Reachable bool     `json:"reachable"`
		URL       string   `json:"url,omitempty"`
		Reason    string   `json:"reason,omitempty"`
		Aspects   []string `json:"aspects"`
		Defaults  struct {
			AspectRatio string  `json:"aspectRatio"`
			Megapixels  float64 `json:"megapixels"`
		} `json:"defaults"`
	}{
		Aspects: comfy.AspectRatios,
	}
	out.Defaults.AspectRatio = "3:4 (Portrait Standard)"
	out.Defaults.Megapixels = 1

	if base, err := s.comfyClient.Base(ctx, cfg.Port); err != nil {
		out.Reason = err.Error()
	} else {
		out.Reachable = true
		out.URL = base
		if opts, err := s.comfyClient.AspectOptions(ctx, cfg.Port); err == nil {
			out.Aspects = opts
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/comfy/t2i —— 排队一次生成
func (s *Server) comfyT2IGenerate(w http.ResponseWriter, r *http.Request) {
	var in comfy.Params
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	cfg, err := s.loadComfy()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.comfyT2I == nil {
		writeError(w, http.StatusServiceUnavailable, "出图服务未初始化")
		return
	}

	// 提交本身要等 ComfyUI 校验整张图，节点多的模板会慢一点
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	job, err := s.comfyT2I.Submit(ctx, cfg.Port, in)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// GET /api/comfy/t2i/{pid} —— 轮询状态；完成时返回落盘后的图片记录
func (s *Server) comfyT2IStatus(w http.ResponseWriter, r *http.Request) {
	pid := strings.TrimSpace(r.PathValue("pid"))
	if pid == "" {
		writeError(w, http.StatusBadRequest, "缺少 promptId")
		return
	}
	if s.comfyT2I == nil {
		writeError(w, http.StatusServiceUnavailable, "出图服务未初始化")
		return
	}

	// 只读数据库：进度由后端的 watcher 推进，这里不等 ComfyUI
	job, err := s.comfyT2I.Status(pid)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// GET /api/comfy/t2i/jobs?limit=30 —— 最近任务（含运行中的）
func (s *Server) comfyT2IJobs(w http.ResponseWriter, r *http.Request) {
	if s.comfyT2I == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	limit := 30
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	items, err := s.comfyT2I.ListJobs(limit)
	if err != nil {
		logServerError("读取出图任务", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /api/comfy/images?limit=40 —— 历史出图
func (s *Server) comfyImages(w http.ResponseWriter, r *http.Request) {
	if s.comfyT2I == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	limit := 40
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	items, err := s.comfyT2I.ListImages(limit)
	if err != nil {
		logServerError("读取出图记录", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /api/comfy/images/{id}/file —— 图片本体
func (s *Server) comfyImageFile(w http.ResponseWriter, r *http.Request) {
	if s.comfyT2I == nil {
		writeError(w, http.StatusServiceUnavailable, "出图服务未初始化")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "图片 id 不合法")
		return
	}
	img, err := s.comfyT2I.ImageStore().Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	f, err := s.comfyT2I.Open(img)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ct := mime.TypeByExtension(filepath.Ext(img.File)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	// 文件名带 promptId，内容不可变，可以长缓存
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
