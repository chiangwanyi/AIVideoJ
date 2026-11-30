package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"aivideoj/server/internal/id"
	"aivideoj/server/internal/media"
	"aivideoj/server/internal/store"
)

// 视频编辑器（时间轴）后端。
//
// 三条产出都走同一条路：ffmpeg 生成新文件 → 注册成一条**新**资源。
// 不覆盖原片：编辑是不可逆的，用户想回头看一眼原片是刚需；
// 而且资源是不可变对象，前面的分镜引用、工作流输入都指着它，改内容会连带炸。
//
// 产物统一 mp4(H.264/AAC) / jpg / m4a，不沿用源容器：
// mkv、avi 这类前端 <video> 放不了，剪完还得转一次，不如一次到位。

const (
	maxClipSeconds   = 3600.0 // 单次截取上限 1 小时，防手滑拉整个片子
	minClipSeconds   = 0.04   // 一帧级的最短截取
	maxJobMinutes    = 30     // 单个任务超时上限
	filmstripFrames  = 24
	filmstripTileW   = 160
	filmstripMinFr   = 4
	filmstripMaxFr   = 60
	filmstripMinW    = 60
	filmstripMaxW    = 480
	editedNameMaxLen = 80
)

/* ---------------- 元数据 ---------------- */

// GET /api/projects/{id}/resources/{rid}/media
func (s *Server) resourceMedia(w http.ResponseWriter, r *http.Request) {
	_, _, info, ok := s.mediaContext(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, info)
}

/* ---------------- 胶片条 ---------------- */

// GET /api/projects/{id}/resources/{rid}/filmstrip?frames=24&width=160
// 一张横排雪碧图。时间轴上铺背景用 —— 没有画面的时间轴看不出剪到哪，等于瞎剪。
func (s *Server) resourceFilmstrip(w http.ResponseWriter, r *http.Request) {
	res, _, info, ok := s.mediaContext(w, r)
	if !ok {
		return
	}
	if info.Duration <= 0 {
		writeError(w, http.StatusBadRequest, "读不出视频时长，无法生成胶片条")
		return
	}

	q := r.URL.Query()
	frames := clampInt(atoiDefault(q.Get("frames"), filmstripFrames), filmstripMinFr, filmstripMaxFr)
	tileW := clampInt(atoiDefault(q.Get("width"), filmstripTileW), filmstripMinW, filmstripMaxW)

	cacheDir := s.filmstripDir()
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		logServerError("创建胶片条缓存目录", err)
		writeError(w, http.StatusInternalServerError, "创建胶片条缓存目录失败")
		return
	}
	cache := filepath.Join(cacheDir, fmt.Sprintf("%s-%df-%dw.jpg",
		strings.TrimSuffix(res.Stored, path.Ext(res.Stored)), frames, tileW))

	if data, err := os.ReadFile(cache); err == nil {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			writeFilmstrip(w, data, cfg.Width/tileW)
			return
		}
	}

	// 帧数多要半帧，保证第一个 tile 是满的；-frames:v 1 只保留第一张完整雪碧图。
	fps := (float64(frames) + 0.5) / info.Duration
	tmp := cache + ".tmp-" + id.Hex(4) + ".jpg"
	defer os.Remove(tmp)

	// 每格统一成 16:9 带黑边，竖屏素材才不会把雪碧图拉成一条竖长条 ——
	// 时间轴上每格宽度必须一致，否则时间与像素的对应关系就废了。
	// 高度必须偶数：mjpeg 编码奇数高度会直接「Could not open encoder」。
	tileH := tileW * 9 / 16
	if tileH%2 != 0 {
		tileH++
	}
	vf := fmt.Sprintf(
		"fps=%.6f,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black,tile=%dx1",
		fps, tileW, tileH, tileW, tileH, frames,
	)

	args := []string{
		"-hide_banner", "-nostdin", "-y",
		"-i", s.assets.Path(res.Stored),
		"-vf", vf,
		// -update 1：image2 输出单张静态图必须带它，否则 ffmpeg 报
		// "filename does not contain an image sequence pattern" 并以 251 退出。
		"-frames:v", "1", "-update", "1", "-q:v", "5", "-an", "-pix_fmt", "yuvj420p", tmp,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if tail, err := media.RunFFmpeg(ctx, args, 0, nil); err != nil {
		// 胶片条只是锦上添花，失败不挡主流程，但 stderr 要留全，不然只有一句 exit status 没法查。
		logServerError("生成胶片条 "+err.Error(), errors.New(strings.TrimSpace(tail)))
		writeError(w, http.StatusInternalServerError, "生成胶片条失败，可能是这个编码不支持")
		return
	}

	data, err := os.ReadFile(tmp)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成胶片条失败")
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "胶片条不是合法图片")
		return
	}
	if err := os.MkdirAll(cacheDir, 0o755); err == nil {
		// 缓存写失败不算错，下次重算就是了。
		if err := os.WriteFile(cache, data, 0o644); err != nil {
			logServerError("写胶片条缓存", err)
		}
	}
	writeFilmstrip(w, data, cfg.Width/tileW)
}

func writeFilmstrip(w http.ResponseWriter, data []byte, count int) {
	if count <= 0 {
		count = 1
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Frame-Count", strconv.Itoa(count))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) filmstripDir() string {
	// data/cache/filmstrip —— 放在资源根目录的兄弟位，跟着 data/ 一起被 gitignore。
	return filepath.Join(filepath.Dir(s.assets.Root()), "cache", "filmstrip")
}

/* ---------------- 出片：截取 / 抽帧 / 提音频 ---------------- */

// POST /api/projects/{id}/resources/{rid}/clip  {start, end, name?}
func (s *Server) clipResource(w http.ResponseWriter, r *http.Request) {
	res, pid, info, ok := s.mediaContext(w, r)
	if !ok {
		return
	}

	var req struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Name  string  `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	start, end, err := normalizeRange(req.Start, req.End, info.Duration)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if end-start > maxClipSeconds {
		writeError(w, http.StatusBadRequest, "单次截取最长 1 小时，更长的片子请直接上传")
		return
	}
	dur := end - start

	name := editDisplayName(req.Name, res, "片段", start, end, ".mp4")
	job, err := s.dispatchEdit(editSpec{
		asset:     res,
		projectID: pid,
		kind:      jobKindClip,
		outExt:    ".mp4",
		name:      name,
		expect:    dur,
		meta:      editMeta("clip", res, map[string]any{"start": start, "end": end}),
		build: func(src, out string) []string {
			return []string{
				"-hide_banner", "-nostdin", "-y",
				"-ss", media.FmtSec(start), "-i", src, "-t", media.FmtSec(dur),
				"-map", "0:v:0", "-map", "0:a:0?",
				// 重编码而不是 -c copy：copy 只能切在关键帧上，剪 3.2 秒能给你 5 秒。
				// veryfast + crf20 是速度与画质的折中，本地编辑够用。
				"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p",
				"-c:a", "aac", "-b:a", "192k", "-ac", "2",
				"-movflags", "+faststart",
				"-progress", "pipe:1", "-nostats", out,
			}
		},
	})
	if err != nil {
		s.editError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// POST /api/projects/{id}/resources/{rid}/frame  {time, name?}
func (s *Server) frameResource(w http.ResponseWriter, r *http.Request) {
	res, pid, info, ok := s.mediaContext(w, r)
	if !ok {
		return
	}

	var req struct {
		Time float64 `json:"time"`
		Name string  `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	t := req.Time
	if info.Duration > 0 {
		t = math.Min(math.Max(t, 0), math.Max(info.Duration-0.001, 0))
	}
	if t < 0 {
		t = 0
	}

	name := editDisplayName(req.Name, res, "帧", t, -1, ".jpg")
	job, err := s.dispatchEdit(editSpec{
		asset:     res,
		projectID: pid,
		kind:      jobKindFrame,
		outExt:    ".jpg",
		name:      name,
		expect:    0, // 单帧没有可比对的进度，前端直接用「处理中」
		meta:      editMeta("frame", res, map[string]any{"time": t}),
		build: func(src, out string) []string {
			return []string{
				"-hide_banner", "-nostdin", "-y",
				"-ss", media.FmtSec(t), "-i", src,
				"-frames:v", "1", "-q:v", "2", "-an",
				"-progress", "pipe:1", "-nostats", out,
			}
		},
	})
	if err != nil {
		s.editError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// POST /api/projects/{id}/resources/{rid}/audio  {start, end, name?}
func (s *Server) audioResource(w http.ResponseWriter, r *http.Request) {
	res, pid, info, ok := s.mediaContext(w, r)
	if !ok {
		return
	}
	if !info.HasAudio {
		writeError(w, http.StatusBadRequest, "这个视频没有音频轨，提取不出东西")
		return
	}

	var req struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Name  string  `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	start, end, err := normalizeRange(req.Start, req.End, info.Duration)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dur := end - start

	name := editDisplayName(req.Name, res, "音频", start, end, ".m4a")
	job, err := s.dispatchEdit(editSpec{
		asset:     res,
		projectID: pid,
		kind:      jobKindAudio,
		outExt:    ".m4a",
		name:      name,
		expect:    dur,
		meta:      editMeta("audio", res, map[string]any{"start": start, "end": end}),
		build: func(src, out string) []string {
			return []string{
				"-hide_banner", "-nostdin", "-y",
				"-ss", media.FmtSec(start), "-i", src, "-t", media.FmtSec(dur),
				"-vn", "-c:a", "aac", "-b:a", "192k",
				"-movflags", "+faststart",
				"-progress", "pipe:1", "-nostats", out,
			}
		},
	})
	if err != nil {
		s.editError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

/* ---------------- 任务调度 ---------------- */

type editSpec struct {
	asset     store.Asset
	projectID int64 // 产物要自动引用进这个项目，否则用户在产品里看不到它
	kind      string
	outExt    string
	name      string
	expect    float64 // 进度分母（秒）；0 表示无进度
	meta      map[string]any
	build     func(src, out string) []string
}

// editMeta 产物元信息：记清从哪条素材、用什么参数剪出来的，回头能复现。
func editMeta(kind string, src store.Asset, params map[string]any) map[string]any {
	out := map[string]any{"source": "edit", "operation": kind, "fromAssetId": src.ID, "fromName": src.Name}
	for k, v := range params {
		out[k] = v
	}
	return out
}

// dispatchEdit 起一个后台任务并立刻返回 job。产物落盘后才写资源记录，
// 中途失败就把半截文件删掉 —— 别在资源列表里留下一个放不出来的坏文件。
func (s *Server) dispatchEdit(spec editSpec) (Job, error) {
	if err := media.CheckFFmpeg(); err != nil {
		return Job{}, err
	}
	if _, err := s.assets.EnsureDir(); err != nil {
		return Job{}, err
	}

	src := s.assets.Path(spec.asset.Stored)
	stored := store.StoredName(spec.outExt)
	out := s.assets.Path(stored)

	job := s.jobs.add(spec.kind, "排队中")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), maxJobMinutes*time.Minute)
		defer cancel()

		if !s.jobs.acquire(ctx) {
			s.jobs.fail(job.ID, "任务已取消")
			return
		}
		defer s.jobs.release()

		s.jobs.start(job.ID)
		tail, err := media.RunFFmpeg(ctx, spec.build(src, out), spec.expect, func(p float64) {
			s.jobs.progress(job.ID, p)
		})
		if err != nil {
			os.Remove(out)
			s.jobs.fail(job.ID, media.FFmpegError(tail, err))
			return
		}

		created, err := s.registerEditedFile(spec, stored, out)
		if err != nil {
			os.Remove(out)
			s.jobs.fail(job.ID, err.Error())
			return
		}
		s.jobs.succeed(job.ID, created)
	}()

	return job, nil
}

func (s *Server) registerEditedFile(spec editSpec, stored, full string) (store.Asset, error) {
	st, err := os.Stat(full)
	if err != nil {
		return store.Asset{}, errors.New("产物文件没有生成")
	}
	if st.Size() == 0 {
		return store.Asset{}, errors.New("产物是空文件，这个时间点可能没有可用的帧或音轨")
	}
	kind, ok := store.KindOf(spec.outExt)
	if !ok {
		return store.Asset{}, fmt.Errorf("产物格式不在白名单里: %s", spec.outExt)
	}
	meta, _ := json.Marshal(spec.meta)
	a, err := s.assets.Create(store.Asset{
		Name: spec.name, Kind: kind, Ext: spec.outExt,
		MIME: store.MimeOf(spec.outExt, kind), Size: st.Size(),
		Source: store.SourceEdit, Meta: meta,
	}, stored)
	if err != nil {
		return store.Asset{}, errors.New("产物已生成，但写入素材记录失败")
	}
	if err := s.assets.Link(spec.projectID, []int64{a.ID}); err != nil {
		logServerError("引用编辑产物", err)
		return store.Asset{}, errors.New("产物已生成，但加入项目资源失败")
	}
	return a, nil
}

// GET /api/jobs/{jid}
func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobs.get(r.PathValue("jid"))
	if !ok {
		writeError(w, http.StatusNotFound, "任务不存在，可能已过期或服务重启过")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

/* ---------------- 辅助 ---------------- */

// mediaContext 取资源 + 探测媒体信息。非视频资源直接 400，编辑器只对视频开放。
func (s *Server) mediaContext(w http.ResponseWriter, r *http.Request) (store.Asset, int64, media.MediaInfo, bool) {
	pid, a, ok := s.videoAsset(w, r)
	if !ok {
		return store.Asset{}, 0, media.MediaInfo{}, false
	}
	info, err := media.ProbeMedia(s.assets.Path(a.Stored))
	if err != nil {
		if errors.Is(err, media.ErrNoFFmpeg) {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return a, pid, media.MediaInfo{}, false
		}
		logServerError("探测媒体信息", err)
		writeError(w, http.StatusUnprocessableEntity, "读不出这个视频的信息，文件可能损坏或编码不支持")
		return a, pid, media.MediaInfo{}, false
	}
	return a, pid, info, true
}

// videoAsset 取「项目引用到的视频素材」。编辑器只对项目资源里的视频开放，
// 光在素材库里躺着的不算 —— 产物要引用进项目，得有项目上下文。
func (s *Server) videoAsset(w http.ResponseWriter, r *http.Request) (int64, store.Asset, bool) {
	pid, ok := pathID(w, r)
	if !ok {
		return 0, store.Asset{}, false
	}
	rid, ok := pathInt(w, r, "rid", "资源 ID 不合法")
	if !ok {
		return 0, store.Asset{}, false
	}
	a, err := s.assets.Get(rid)
	if err != nil {
		handleAssetError(w, err)
		return 0, store.Asset{}, false
	}
	if linked, err := s.assets.IsLinked(pid, a.ID); err != nil {
		logServerError("查询素材引用", err)
		writeError(w, http.StatusInternalServerError, "校验素材引用失败")
		return 0, store.Asset{}, false
	} else if !linked {
		writeError(w, http.StatusBadRequest, "这条素材还没加入项目")
		return 0, store.Asset{}, false
	}
	if a.Kind != store.KindVideo {
		writeError(w, http.StatusBadRequest, "只有视频素材能进编辑器")
		return 0, store.Asset{}, false
	}
	return pid, a, true
}

func (s *Server) editError(w http.ResponseWriter, err error) {
	if errors.Is(err, media.ErrNoFFmpeg) {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	logServerError("提交编辑任务", err)
	writeError(w, http.StatusInternalServerError, "提交任务失败: "+err.Error())
}

// normalizeRange 把前端传来的入出点夹到片长内。宁可按片长截断，也不因为
// 差 0.01 秒就报错 —— 时间轴的像素换算天生带误差，硬卡会天天弹失败。
func normalizeRange(start, end, duration float64) (float64, float64, error) {
	if duration <= 0 {
		return 0, 0, errors.New("读不出视频时长，没法按范围截取")
	}
	if start < 0 {
		start = 0
	}
	if end <= 0 || end > duration {
		end = duration
	}
	if start > duration {
		start = duration
	}
	if end-start < minClipSeconds {
		return 0, 0, fmt.Errorf("截取范围太短，至少 %.2f 秒", minClipSeconds)
	}
	return start, end, nil
}

// editDisplayName 生成产物展示名：用户填了就用用户的（清洗掉路径与非法字符），
// 没填就用「原片名 · 片段 00m03s-00m09s」。文件名里不能出现冒号，
// 否则下载到 Windows 上会直接失败，所以时间码用 m/s 写法而不是 00:00:03。
func editDisplayName(raw string, res store.Asset, tag string, start, end float64, ext string) string {
	if v := reqName(raw, ext); v != "" {
		return v + ext
	}
	base := nameBase(res)
	span := tcName(start)
	if end >= 0 {
		span += "-" + tcName(end)
	}
	return fmt.Sprintf("%s · %s %s%s", base, tag, span, ext)
}

// reqName 清洗用户输入的名字：去扩展名、去路径、替换文件系统非法字符、截断。
// 只剥「已知格式」的扩展名 —— 否则「1.5倍速片段」会被当成 ext=".5倍速片段" 砍成「1」。
func reqName(raw, ext string) string {
	s := store.SanitizeFilename(strings.TrimSpace(raw))
	if e := path.Ext(s); e != "" {
		_, known := store.ExtKinds[strings.ToLower(e)]
		if known || strings.EqualFold(e, ext) {
			s = strings.TrimSuffix(s, e)
		}
	}
	s = strings.TrimSuffix(s, ".")
	s = unsafeNameChars.ReplaceAllString(s, "-")
	s = strings.Trim(strings.TrimSpace(s), ". ")
	if s == "未命名" {
		return ""
	}
	if utf8.RuneCountInString(s) > editedNameMaxLen {
		s = string([]rune(s)[:editedNameMaxLen])
	}
	return s
}

// Windows 不允许 \ / : * ? " < > |，而资源名直接进下载文件名，所以这里一并清掉。
var unsafeNameChars = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f\x7f]`)

func nameBase(res store.Asset) string {
	base := strings.TrimSpace(strings.TrimSuffix(res.Name, path.Ext(res.Name)))
	if base == "" {
		base = strings.TrimSpace(res.Name)
	}
	if base == "" {
		base = "视频"
	}
	if utf8.RuneCountInString(base) > 60 {
		base = string([]rune(base)[:60])
	}
	return base
}

// tcName 秒 → 00m03s480。带毫秒是为了抽帧能区分同一秒里的不同帧。
func tcName(sec float64) string {
	if sec < 0 || math.IsNaN(sec) {
		sec = 0
	}
	total := int(math.Round(sec * 1000))
	h := total / 3600000
	m := (total % 3600000) / 60000
	s := (total % 60000) / 1000
	ms := total % 1000

	out := fmt.Sprintf("%02dm%02ds", m, s)
	if h > 0 {
		out = fmt.Sprintf("%dh%s", h, out)
	}
	if ms > 0 {
		out += fmt.Sprintf("%03d", ms)
	}
	return out
}

func atoiDefault(s string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return v
	}
	return def
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
