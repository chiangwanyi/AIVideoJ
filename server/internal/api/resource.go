package api

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"aivideoj/server/internal/store"
)

const (
	maxResourceFileSize = 2 << 30 // 单文件 2 GiB
	maxResourceUpload   = 4 << 30 // 单次请求 4 GiB（多文件合计）
	maxTextResourceSize = 1 << 20 // 手写文本 1 MiB
)

// GET /api/projects/{id}/resources
func (s *Server) listResources(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(pid); err != nil {
		handleStoreError(w, err)
		return
	}

	items, err := s.resources.List(pid)
	if err != nil {
		logServerError("查询资源列表", err)
		writeError(w, http.StatusInternalServerError, "读取资源列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects/{id}/resources
// multipart/form-data，一个或多个文件字段；类型由扩展名判定，不走 Content-Type 猜。
func (s *Server) uploadResources(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(pid); err != nil {
		handleStoreError(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxResourceUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "需要 multipart/form-data 上传")
		return
	}
	if _, err := s.resources.EnsureProjectDir(pid); err != nil {
		logServerError("准备资源目录", err)
		writeError(w, http.StatusInternalServerError, "创建资源目录失败")
		return
	}

	var items []store.Resource
	var problems []string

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

		res, err := s.saveResourcePart(pid, part)
		part.Close()
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		items = append(items, res)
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

func (s *Server) saveResourcePart(pid int64, part *multipart.Part) (store.Resource, error) {
	filename := part.FileName()
	display := store.SanitizeFilename(filename)
	if display == "" {
		return store.Resource{}, fmt.Errorf("「%s」文件名不合法", filename)
	}

	ext := strings.ToLower(path.Ext(display))
	kind, ok := store.KindOf(ext)
	if !ok {
		return store.Resource{}, fmt.Errorf("「%s」不是支持的格式，只收视频 / 图片 / 音频 / 文本", display)
	}

	stored := store.StoredName(ext)
	full := s.resources.FilePath(pid, stored)
	dst, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		logServerError("创建资源文件", err)
		return store.Resource{}, fmt.Errorf("「%s」写入磁盘失败", display)
	}

	// 多读 1 字节用来判断是否超限，避免 LimitReader 静默截断成半个视频。
	size, copyErr := io.Copy(dst, io.LimitReader(part, maxResourceFileSize+1))
	closeErr := dst.Close()

	if copyErr != nil {
		os.Remove(full)
		if strings.Contains(copyErr.Error(), "request body too large") {
			return store.Resource{}, fmt.Errorf("「%s」超过单次上传上限 4 GiB", display)
		}
		logServerError("写入资源文件", copyErr)
		return store.Resource{}, fmt.Errorf("「%s」写入磁盘失败", display)
	}
	if size > maxResourceFileSize {
		os.Remove(full)
		return store.Resource{}, fmt.Errorf("「%s」超过单文件上限 2 GiB", display)
	}
	if closeErr != nil {
		os.Remove(full)
		logServerError("写入资源文件", closeErr)
		return store.Resource{}, fmt.Errorf("「%s」写入磁盘失败", display)
	}
	if size == 0 {
		os.Remove(full)
		return store.Resource{}, fmt.Errorf("「%s」是空文件", display)
	}

	res, err := s.resources.Create(pid, display, kind, ext, store.MimeOf(ext, kind), stored, size)
	if err != nil {
		os.Remove(full)
		logServerError("保存资源记录", err)
		return store.Resource{}, fmt.Errorf("「%s」保存失败", display)
	}
	return res, nil
}

// POST /api/projects/{id}/resources/text
// 直接写一段文本进资源目录（不经过上传表单），body {name, content}。
func (s *Server) createTextResource(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(pid); err != nil {
		handleStoreError(w, err)
		return
	}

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
	if len(req.Content) > maxTextResourceSize {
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

	if _, err := s.resources.EnsureProjectDir(pid); err != nil {
		logServerError("准备资源目录", err)
		writeError(w, http.StatusInternalServerError, "创建资源目录失败")
		return
	}
	stored := store.StoredName(".txt")
	full := s.resources.FilePath(pid, stored)

	content := req.Content
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		logServerError("写入文本资源", err)
		writeError(w, http.StatusInternalServerError, "写入资源目录失败")
		return
	}

	res, err := s.resources.Create(pid, display, store.KindText, ".txt", store.MimeOf(".txt", store.KindText), stored, int64(len(content)))
	if err != nil {
		os.Remove(full)
		logServerError("保存资源记录", err)
		writeError(w, http.StatusInternalServerError, "保存资源记录失败")
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func kindIsText(ext string) bool {
	k, ok := store.KindOf(ext)
	return ok && k == store.KindText
}

// GET /api/projects/{id}/resources/{rid}/file
// 走 ServeContent：支持 Range，<video> 才能拖动进度条；?download=1 转成附件下载。
func (s *Server) serveResourceFile(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	rid, ok := pathInt(w, r, "rid", "资源 ID 不合法")
	if !ok {
		return
	}

	res, err := s.resources.Get(pid, rid)
	if err != nil {
		handleResourceError(w, err)
		return
	}

	f, err := os.Open(s.resources.FilePath(pid, res.Stored))
	if err != nil {
		logServerError("打开资源文件 "+res.Stored, err)
		writeError(w, http.StatusNotFound, "资源文件已丢失（可能被手工删掉了）")
		return
	}
	defer f.Close()

	disposition := "inline"
	if v := r.URL.Query().Get("download"); v == "1" || v == "true" {
		disposition = "attachment"
	}
	if cd := mime.FormatMediaType(disposition, map[string]string{"filename": res.Name}); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.Header().Set("Content-Type", res.MIME)
	w.Header().Set("Cache-Control", "private, max-age=300")

	http.ServeContent(w, r, res.Name, res.CreatedAt, f)
}

// DELETE /api/projects/{id}/resources/{rid}
func (s *Server) deleteResource(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	rid, ok := pathInt(w, r, "rid", "资源 ID 不合法")
	if !ok {
		return
	}

	if _, err := s.resources.Delete(pid, rid); err != nil {
		handleResourceError(w, err)
		return
	}
	// 引用这条资源的分镜候选已随外键级联删除，补一下各分镜的主版本。
	s.shots.Reconcile(pid)
	// 删掉的要是某个分镜的提示词镜像，顺手清掉那条分镜上的引用。
	s.shots.ClearPromptResourceRef(pid, rid)
	w.WriteHeader(http.StatusNoContent)
}

// pathInt 解析路径里的数字参数（资源 ID 之类，项目 ID 走 pathID 保持旧文案）。
func pathInt(w http.ResponseWriter, r *http.Request, key, errMsg string) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || v <= 0 {
		writeError(w, http.StatusBadRequest, errMsg)
		return 0, false
	}
	return v, true
}

func handleResourceError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrResourceNotFound) {
		writeError(w, http.StatusNotFound, "资源不存在")
		return
	}
	logServerError("资源操作", err)
	writeError(w, http.StatusInternalServerError, "服务端处理失败")
}
