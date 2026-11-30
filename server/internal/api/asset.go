package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"aivideoj/server/internal/store"
)

const (
	maxAssetFileSize = 2 << 30 // 单文件 2 GiB
	maxAssetUpload   = 4 << 30 // 单次请求 4 GiB（多文件合计）
	maxTextAssetSize = 1 << 20 // 手写文本 1 MiB
)

// 素材（全局库）接口。
//
// 素材不挂项目：上传、文本、ComfyUI 产物都直接进库，项目那边只建引用。
// 所以「在项目里删资源」= 解除引用，文件还在素材库；只有 DELETE /api/assets/{id}
// 才真的删文件和记录。

// GET /api/assets?kind=&q=&limit=
func (s *Server) listAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := atoiDefault(q.Get("limit"), 200)
	items, err := s.assets.List(strings.TrimSpace(q.Get("kind")), strings.TrimSpace(q.Get("q")), limit)
	if err != nil {
		logServerError("查询素材列表", err)
		writeError(w, http.StatusInternalServerError, "读取素材列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/assets
// multipart/form-data，一个或多个文件字段；类型由扩展名判定，不走 Content-Type 猜。
func (s *Server) uploadAssets(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAssetUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "需要 multipart/form-data 上传")
		return
	}
	if _, err := s.assets.EnsureDir(); err != nil {
		logServerError("准备素材目录", err)
		writeError(w, http.StatusInternalServerError, "创建素材目录失败")
		return
	}

	items := make([]store.Asset, 0, 4)
	problems := make([]string, 0)

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			problems = append(problems, "读取上传内容失败: "+err.Error())
			break
		}
		if part.FileName() == "" {
			part.Close()
			continue
		}

		a, err := s.saveAssetPart(part, store.SourceUpload)
		part.Close()
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		items = append(items, a)
	}

	if len(items) == 0 {
		msg := "没有可保存的文件"
		if len(problems) > 0 {
			msg = strings.Join(problems, "；")
		}
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": items, "errors": problems})
}

func (s *Server) saveAssetPart(part *multipart.Part, source string) (store.Asset, error) {
	name := part.FileName()
	display := store.SanitizeFilename(name)
	if display == "" {
		return store.Asset{}, fmt.Errorf("「%s」文件名不合法", name)
	}

	ext := strings.ToLower(path.Ext(display))
	kind, ok := store.KindOf(ext)
	if !ok {
		return store.Asset{}, fmt.Errorf("「%s」不是支持的格式，只收视频 / 图片 / 音频 / 文本", display)
	}

	stored := store.StoredName(ext)
	full := s.assets.Path(stored)
	dst, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		logServerError("创建素材文件", err)
		return store.Asset{}, fmt.Errorf("「%s」写入磁盘失败", display)
	}

	// 多读 1 字节用来判断是否超限，避免 LimitReader 静默截断成半个视频。
	size, copyErr := io.Copy(dst, io.LimitReader(part, maxAssetFileSize+1))
	closeErr := dst.Close()

	if copyErr != nil {
		os.Remove(full)
		if strings.Contains(copyErr.Error(), "request body too large") {
			return store.Asset{}, fmt.Errorf("「%s」超过单次上传上限 4 GiB", display)
		}
		logServerError("写入素材文件", copyErr)
		return store.Asset{}, fmt.Errorf("「%s」写入磁盘失败", display)
	}
	if size > maxAssetFileSize {
		os.Remove(full)
		return store.Asset{}, fmt.Errorf("「%s」超过单文件上限 2 GiB", display)
	}
	if closeErr != nil {
		os.Remove(full)
		logServerError("写入素材文件", closeErr)
		return store.Asset{}, fmt.Errorf("「%s」写入磁盘失败", display)
	}
	if size == 0 {
		os.Remove(full)
		return store.Asset{}, fmt.Errorf("「%s」是空文件", display)
	}

	a, err := s.assets.Create(store.Asset{
		Name: display, Kind: kind, Ext: ext, MIME: store.MimeOf(ext, kind),
		Size: size, Source: source,
	}, stored)
	if err != nil {
		os.Remove(full)
		logServerError("保存素材记录", err)
		return store.Asset{}, fmt.Errorf("「%s」保存失败", display)
	}
	return a, nil
}

// POST /api/assets/text {name, content}
// 直接写一段文本进素材库（不经过上传表单）。
func (s *Server) createTextAsset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeError(w, http.StatusBadRequest, "文本内容不能为空")
		return
	}
	if len(req.Content) > maxTextAssetSize {
		writeError(w, http.StatusBadRequest, "文本不能超过 1 MB，更大的内容请直接上传文件")
		return
	}

	base := strings.TrimSpace(req.Name)
	if ext := path.Ext(base); ext != "" && kindIsText(strings.ToLower(ext)) {
		base = strings.TrimSuffix(base, ext)
	}
	base = strings.Trim(base, ". ")
	if base == "" {
		base = "未命名文本"
	}
	if utf8.RuneCountInString(base) > 80 {
		writeError(w, http.StatusBadRequest, "文本名称不能超过 80 字")
		return
	}
	display := base + ".txt"

	if _, err := s.assets.EnsureDir(); err != nil {
		logServerError("准备素材目录", err)
		writeError(w, http.StatusInternalServerError, "创建素材目录失败")
		return
	}
	stored := store.StoredName(".txt")
	full := s.assets.Path(stored)

	content := req.Content
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		logServerError("写入文本素材", err)
		writeError(w, http.StatusInternalServerError, "写入素材目录失败")
		return
	}

	a, err := s.assets.Create(store.Asset{
		Name: display, Kind: store.KindText, Ext: ".txt",
		MIME: store.MimeOf(".txt", store.KindText), Size: int64(len(content)),
		Source: store.SourceText,
	}, stored)
	if err != nil {
		os.Remove(full)
		logServerError("保存素材记录", err)
		writeError(w, http.StatusInternalServerError, "保存素材记录失败")
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func kindIsText(ext string) bool {
	k, ok := store.KindOf(ext)
	return ok && k == store.KindText
}

// POST /api/assets/from-comfy {imageIds: [...]} —— 一键把出图产物存进素材库。
//
// 复制而不是移动：ComfyUI 的历史面板还要能看那批图，素材库只是另存一份。
// 元信息整份带过来（提示词、负向词、种子、尺寸、画幅、像素总量、耗时），
// 以后要复现同一张图不用回头翻 ComfyUI。
// 扩展名决定 kind —— 将来接上视频 / 音频工作流，这个接口不用改就能用。
func (s *Server) importComfyAssets(w http.ResponseWriter, r *http.Request) {
	if s.comfyT2I == nil {
		writeError(w, http.StatusServiceUnavailable, "出图服务未初始化")
		return
	}
	var req struct {
		ImageIDs []int64 `json:"imageIds"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if len(req.ImageIDs) == 0 {
		writeError(w, http.StatusBadRequest, "没有选中要保存的图")
		return
	}
	if _, err := s.assets.EnsureDir(); err != nil {
		logServerError("准备素材目录", err)
		writeError(w, http.StatusInternalServerError, "创建素材目录失败")
		return
	}

	items := make([]store.Asset, 0, len(req.ImageIDs))
	problems := make([]string, 0)

	for _, imageID := range req.ImageIDs {
		a, err := s.saveComfyAsset(imageID)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		items = append(items, a)
	}

	if len(items) == 0 {
		msg := "没有存进去的图"
		if len(problems) > 0 {
			msg = strings.Join(problems, "；")
		}
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": items, "errors": problems})
}

func (s *Server) saveComfyAsset(imageID int64) (store.Asset, error) {
	img, err := s.comfyT2I.ImageStore().Get(imageID)
	if err != nil {
		return store.Asset{}, fmt.Errorf("出图记录 #%d 不存在", imageID)
	}
	ext := strings.ToLower(filepath.Ext(img.File))
	kind, ok := store.KindOf(ext)
	if !ok {
		return store.Asset{}, fmt.Errorf("产物格式 %s 不在白名单里", ext)
	}

	src, err := s.comfyT2I.Open(img)
	if err != nil {
		return store.Asset{}, fmt.Errorf("产物文件已丢失（#%d）", imageID)
	}
	defer src.Close()

	stored := store.StoredName(ext)
	full := s.assets.Path(stored)
	dst, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		logServerError("创建素材文件", err)
		return store.Asset{}, errors.New("写入素材目录失败")
	}
	size, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || size == 0 {
		os.Remove(full)
		logServerError("复制出图产物", errors.Join(copyErr, closeErr))
		return store.Asset{}, errors.New("复制产物失败")
	}

	meta, _ := json.Marshal(map[string]any{
		"source":         "comfyui",
		"workflow":       "qwen-image-t2i",
		"promptId":       img.PromptID,
		"prompt":         img.Prompt,
		"negativePrompt": img.NegativePrompt,
		"seed":           img.Seed,
		"width":          img.Width,
		"height":         img.Height,
		"aspectRatio":    img.AspectRatio,
		"megapixels":     img.Megapixels,
		"enhancePrompt":  img.EnhancePrompt,
		"elapsedMs":      img.ElapsedMs,
	})

	a, err := s.assets.Create(store.Asset{
		Name: comfyAssetName(img.Prompt, img.Seed, ext), Kind: kind, Ext: ext,
		MIME: store.MimeOf(ext, kind), Size: size, Source: store.SourceComfy,
		Meta: meta,
	}, stored)
	if err != nil {
		os.Remove(full)
		logServerError("保存素材记录", err)
		return store.Asset{}, errors.New("保存素材记录失败")
	}
	return a, nil
}

// comfyAssetName 用提示词前几十字当名字：素材列表里一眼能认出是哪张图。
// 文件名里不能有路径分隔符和 Windows 非法字符，交给 SanitizeFilename 处理。
func comfyAssetName(prompt string, seed int64, ext string) string {
	base := strings.Join(strings.Fields(prompt), " ")
	if base == "" {
		base = "comfy"
	}
	if utf8.RuneCountInString(base) > 24 {
		base = string([]rune(base)[:24])
	}
	name := store.SanitizeFilename(fmt.Sprintf("%s_seed%d", base, seed))
	if strings.HasSuffix(strings.ToLower(name), ext) {
		return name
	}
	return name + ext
}

// GET /api/assets/{aid}/file
// 走 ServeContent：支持 Range，<video> 才能拖动进度条；?download=1 转成附件下载。
func (s *Server) serveAssetFile(w http.ResponseWriter, r *http.Request) {
	aid, ok := pathInt(w, r, "aid", "素材 ID 不合法")
	if !ok {
		return
	}
	a, err := s.assets.Get(aid)
	if err != nil {
		handleAssetError(w, err)
		return
	}

	f, err := os.Open(s.assets.Path(a.Stored))
	if err != nil {
		logServerError("打开素材文件 "+a.Stored, err)
		writeError(w, http.StatusNotFound, "素材文件已丢失（可能被手工删掉了）")
		return
	}
	defer f.Close()

	disposition := "inline"
	if v := r.URL.Query().Get("download"); v == "1" || v == "true" {
		disposition = "attachment"
	}
	if cd := mime.FormatMediaType(disposition, map[string]string{"filename": a.Name}); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("Cache-Control", "private, max-age=300")

	http.ServeContent(w, r, a.Name, a.CreatedAt, f)
}

// DELETE /api/assets/{aid} —— 真删（记录 + 文件 + 各项目引用 + 分镜候选）。
func (s *Server) deleteAsset(w http.ResponseWriter, r *http.Request) {
	aid, ok := pathInt(w, r, "aid", "素材 ID 不合法")
	if !ok {
		return
	}
	// 先记下哪些项目受影响：删完就查不到引用了
	pids, err := s.assets.ProjectIDs(aid)
	if err != nil {
		logServerError("查询素材引用项目", err)
		writeError(w, http.StatusInternalServerError, "读取素材引用失败")
		return
	}
	if _, err := s.assets.Delete(aid); err != nil {
		handleAssetError(w, err)
		return
	}
	// 候选随素材一起删了，各项目的主版本要重挑
	for _, pid := range pids {
		s.shots.Reconcile(pid)
		s.shots.ClearPromptResourceRef(pid, aid)
	}
	w.WriteHeader(http.StatusNoContent)
}

/* ---------------- 项目侧的引用 ---------------- */

// GET /api/projects/{id}/resources —— 项目引用到的素材（形状与素材库一致）
func (s *Server) listProjectResources(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(pid); err != nil {
		handleStoreError(w, err)
		return
	}
	items, err := s.assets.ListProject(pid)
	if err != nil {
		logServerError("查询项目资源", err)
		writeError(w, http.StatusInternalServerError, "读取资源列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects/{id}/resources {assetIds: [...]}
// 只建引用，不搬文件：项目资源从这里开始只有「引用」这一种来源。
func (s *Server) linkProjectResources(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(pid); err != nil {
		handleStoreError(w, err)
		return
	}
	var req struct {
		AssetIDs []int64 `json:"assetIds"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if len(req.AssetIDs) == 0 {
		writeError(w, http.StatusBadRequest, "请选择要加入项目的素材")
		return
	}
	if err := s.assets.Link(pid, req.AssetIDs); err != nil {
		logServerError("建立素材引用", err)
		writeError(w, http.StatusInternalServerError, "建立引用失败")
		return
	}
	items, err := s.assets.ListProject(pid)
	if err != nil {
		logServerError("查询项目资源", err)
		writeError(w, http.StatusInternalServerError, "读取资源列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// DELETE /api/projects/{id}/resources/{aid} —— 只解除引用，素材本体留在素材库
func (s *Server) unlinkProjectResource(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	aid, ok := pathInt(w, r, "rid", "资源 ID 不合法")
	if !ok {
		return
	}
	if _, err := s.assets.Get(aid); err != nil {
		handleAssetError(w, err)
		return
	}
	if err := s.assets.Unlink(pid, aid); err != nil {
		logServerError("解除素材引用", err)
		writeError(w, http.StatusInternalServerError, "解除引用失败")
		return
	}
	// 引用没了，引用它的候选也该失效；顺手补各分镜的主版本
	if err := s.assets.DropTakes(pid, aid); err != nil {
		logServerError("清理候选引用", err)
	}
	s.shots.Reconcile(pid)
	s.shots.ClearPromptResourceRef(pid, aid)
	w.WriteHeader(http.StatusNoContent)
}

func handleAssetError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrAssetNotFound) {
		writeError(w, http.StatusNotFound, "素材不存在")
		return
	}
	logServerError("素材操作", err)
	writeError(w, http.StatusInternalServerError, "服务端处理失败")
}

// pathInt 解析路径里的数字参数（素材 / 候选 ID 之类，项目 ID 走 pathID 保持旧文案）。
func pathInt(w http.ResponseWriter, r *http.Request, key, errMsg string) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || v <= 0 {
		writeError(w, http.StatusBadRequest, errMsg)
		return 0, false
	}
	return v, true
}
