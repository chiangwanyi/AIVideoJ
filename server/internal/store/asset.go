package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"aivideoj/server/internal/id"
)

// 素材（Asset）是全局媒体库里的一个文件：视频 / 图片 / 音频 / 文本。
//
// 它不属于任何项目。项目要用的材料靠 project_assets 建「引用」进来，
// 所以在项目里删一条资源只是解除引用，素材本体只有素材页能删。
// 这样同一个片段可以被多个项目共用，也不会因为删项目把片子素材一起带走。
//
// 文件本体落在磁盘（默认 data/assets/），库里只存元数据：
//   - SQLite 塞 BLOB 会让库文件跟着视频一起膨胀，备份和迁移都难受；
//   - 走 http.ServeContent 能直接支持 Range，前端 <video> 才能拖进度条；
//   - 以后接 ffmpeg 合成，给的是路径而不是字节流。
type Asset struct {
	ID   int64  `json:"id"`
	Name string `json:"name"` // 展示名，保留用户原文件名
	Kind string `json:"kind"` // video | image | audio | text
	Ext  string `json:"ext"`
	MIME string `json:"mime"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
	// Source 记录这条素材哪来的：upload / text / comfy / edit / prompt。
	// 界面按它标出处，也决定要不要展示「生成元信息」。
	Source string `json:"source"`
	// Meta 是 JSON 原文：ComfyUI 的提示词 / 种子 / 采样参数、剪辑的入出点都塞这里。
	// 不做结构化列，是因为不同来源的字段差得太远，加列等于给自己挖坑。
	Meta json.RawMessage `json:"meta"`
	// RefCount 被多少个项目引用。删素材前要让人知道会连带影响几个项目。
	RefCount  int       `json:"refCount"`
	Stored    string    `json:"-"` // 磁盘上的实际文件名，不对外暴露
	CreatedAt time.Time `json:"createdAt"`
}

const (
	KindVideo = "video"
	KindImage = "image"
	KindAudio = "audio"
	KindText  = "text"
)

// 素材来源。字符串直接进库，别改已有的值。
const (
	SourceUpload = "upload" // 用户上传
	SourceText   = "text"   // 手写文本
	SourceComfy  = "comfy"  // ComfyUI 工作流产出
	SourceEdit   = "edit"   // 视频编辑器（截取 / 抽帧 / 提音频）
	SourcePrompt = "prompt" // 分镜提示词镜像
)

// 白名单制。不在这张表里的扩展名一律拒收，免得素材库变成垃圾桶。
// svg 故意不收：它会被以 image/svg+xml 内联返回，等于允许上传方在本站源下执行脚本。
var ExtKinds = map[string]string{
	".mp4":  KindVideo,
	".m4v":  KindVideo,
	".mov":  KindVideo,
	".webm": KindVideo,
	".mkv":  KindVideo,
	".avi":  KindVideo,
	".jpg":  KindImage,
	".jpeg": KindImage,
	".png":  KindImage,
	".webp": KindImage,
	".gif":  KindImage,
	".bmp":  KindImage,
	".avif": KindImage,
	".mp3":  KindAudio,
	".wav":  KindAudio,
	".m4a":  KindAudio,
	".aac":  KindAudio,
	".flac": KindAudio,
	".ogg":  KindAudio,
	".opus": KindAudio,
	".txt":  KindText,
	".md":   KindText,
	".json": KindText,
	".srt":  KindText,
	".vtt":  KindText,
	".csv":  KindText,
	".log":  KindText,
	".yaml": KindText,
	".yml":  KindText,
}

// 显式写 MIME，别指望运行环境的 /etc/mime.types 或 Windows 注册表给对。
// 文本一律带 charset，否则浏览器按 latin-1 解码中文会变乱码。
var ExtMIMEs = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".gif":  "image/gif",
	".bmp":  "image/bmp",
	".avif": "image/avif",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
	".flac": "audio/flac",
	".ogg":  "audio/ogg",
	".opus": "audio/ogg",
	".txt":  "text/plain; charset=utf-8",
	".md":   "text/plain; charset=utf-8",
	".json": "application/json; charset=utf-8",
	".srt":  "text/plain; charset=utf-8",
	".vtt":  "text/vtt; charset=utf-8",
	".csv":  "text/csv; charset=utf-8",
	".log":  "text/plain; charset=utf-8",
	".yaml": "text/plain; charset=utf-8",
	".yml":  "text/plain; charset=utf-8",
}

var ErrAssetNotFound = errors.New("素材不存在")

// AssetRoot 素材根目录：跟着数据库文件走，可用 AIVIDEOJ_ASSETS 覆盖。
// 不写死成 ./assets —— 数据库被指到别处时，素材也该跟着走，不然一半数据在两处。
func AssetRoot(dbFile string) string {
	if p := strings.TrimSpace(os.Getenv("AIVIDEOJ_ASSETS")); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(dbFile), "assets")
}

// LegacyResourceRoot 旧版「项目私有资源」目录，只在一次性迁移时读。
// 老库升级后文件会被搬进 AssetRoot，这个目录随之清空。
func LegacyResourceRoot(dbFile string) string {
	if p := strings.TrimSpace(os.Getenv("AIVIDEOJ_RESOURCES")); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(dbFile), "resources")
}

func KindOf(ext string) (string, bool) {
	k, ok := ExtKinds[ext]
	return k, ok
}

func MimeOf(ext, kind string) string {
	if m, ok := ExtMIMEs[ext]; ok {
		return m
	}
	if kind == KindText {
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

type AssetStore struct {
	db  *sql.DB
	dir string
}

func NewAssetStore(db *sql.DB, dir string) *AssetStore {
	return &AssetStore{db: db, dir: dir}
}

// Root 素材根目录。调用方需要往同级目录放缓存（胶片条）时用。
func (s *AssetStore) Root() string { return s.dir }

func (s *AssetStore) EnsureDir() (string, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", fmt.Errorf("创建素材目录: %w", err)
	}
	return s.dir, nil
}

func (s *AssetStore) Path(stored string) string {
	return filepath.Join(s.dir, stored)
}

const assetColumns = `a.id, a.name, a.kind, a.ext, a.mime, a.size, a.stored_name,
	a.source, a.meta, a.created_at,
	(SELECT COUNT(*) FROM project_assets pa WHERE pa.asset_id = a.id)`

// List 素材库列表。kind 为空表示不筛类型；q 在最常见的两个字段上做模糊匹配。
func (s *AssetStore) List(kind, q string, limit int) ([]Asset, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where := []string{"1 = 1"}
	args := []any{}
	if kind != "" {
		where = append(where, "a.kind = ?")
		args = append(args, kind)
	}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(a.name LIKE ? OR a.meta LIKE ?)")
		args = append(args, like, like)
	}
	args = append(args, limit)

	rows, err := s.db.Query(`
		SELECT `+assetColumns+` FROM assets a
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY a.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("查询素材列表: %w", err)
	}
	defer rows.Close()

	out := make([]Asset, 0, 16)
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListProject 一个项目引用到的素材，按引用时间倒序（最近加进来的在前）。
func (s *AssetStore) ListProject(projectID int64) ([]Asset, error) {
	rows, err := s.db.Query(`
		SELECT `+assetColumns+` FROM assets a
		JOIN project_assets pa ON pa.asset_id = a.id
		WHERE pa.project_id = ?
		ORDER BY pa.created_at DESC, a.id DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("查询项目资源: %w", err)
	}
	defer rows.Close()

	out := make([]Asset, 0, 16)
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *AssetStore) Get(assetID int64) (Asset, error) {
	row := s.db.QueryRow(`SELECT `+assetColumns+` FROM assets a WHERE a.id = ?`, assetID)
	a, err := scanAsset(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Asset{}, ErrAssetNotFound
	}
	return a, err
}

// Create 落一条素材记录。Meta 传空会存成 {}，前端就不用到处判空。
func (s *AssetStore) Create(a Asset, stored string) (Asset, error) {
	if a.Ext == "" {
		a.Ext = strings.ToLower(path.Ext(a.Name))
	}
	if a.MIME == "" {
		a.MIME = MimeOf(a.Ext, a.Kind)
	}
	if a.Source == "" {
		a.Source = SourceUpload
	}
	meta := "{}"
	if b := strings.TrimSpace(string(a.Meta)); b != "" && json.Valid([]byte(b)) {
		meta = b
	}

	now := time.Now().UTC()
	res, err := s.db.Exec(`
		INSERT INTO assets (name, kind, ext, mime, size, stored_name, source, meta, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Name, a.Kind, a.Ext, a.MIME, a.Size, stored, a.Source, meta, now.Format(timeLayout))
	if err != nil {
		return Asset{}, fmt.Errorf("保存素材记录: %w", err)
	}
	assetID, err := res.LastInsertId()
	if err != nil {
		return Asset{}, fmt.Errorf("读取素材 ID: %w", err)
	}
	return s.Get(assetID)
}

// RenameAndResize 改展示名与体积。提示词镜像内容变了、分镜改名了都要调它，
// 磁盘上的 stored_name 不动 —— 文件名只是内部标识，改它要连带搬文件，不值当。
func (s *AssetStore) RenameAndResize(assetID int64, name string, size int64) error {
	if _, err := s.db.Exec(
		`UPDATE assets SET name = ?, size = ? WHERE id = ?`, name, size, assetID); err != nil {
		return fmt.Errorf("更新素材信息: %w", err)
	}
	return nil
}

// Delete 删素材：记录 + 项目引用 + 分镜候选，然后删文件。
// 文件删不掉不算失败 —— 记录已经没了，留个孤儿文件比让用户对着「删不掉」的列表强。
func (s *AssetStore) Delete(assetID int64) (Asset, error) {
	a, err := s.Get(assetID)
	if err != nil {
		return Asset{}, err
	}
	// 候选行必须一起走。老库的外键指向 assets，理论上会级联；这里显式删一遍，
	// 免得索引/外键哪天被手工改过，留下指不到文件的候选。
	if _, err := s.db.Exec(`DELETE FROM takes WHERE resource_id = ?`, assetID); err != nil {
		return Asset{}, fmt.Errorf("删除素材的候选引用: %w", err)
	}
	if _, err := s.db.Exec(`DELETE FROM assets WHERE id = ?`, assetID); err != nil {
		return Asset{}, fmt.Errorf("删除素材: %w", err)
	}
	if err := os.Remove(s.Path(a.Stored)); err != nil && !errors.Is(err, os.ErrNotExist) {
		logServerError("删除素材文件 "+a.Stored, err)
	}
	return a, nil
}

/* ---------------- 项目引用 ---------------- */

// Link 把素材挂进项目，已引用过的跳过（不报错，重复点「加入」不该失败）。
func (s *AssetStore) Link(projectID int64, assetIDs []int64) error {
	now := time.Now().UTC().Format(timeLayout)
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("建立素材引用: %w", err)
	}
	defer tx.Rollback()

	for _, aid := range assetIDs {
		if aid <= 0 {
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO project_assets (project_id, asset_id, created_at)
			VALUES (?, ?, ?)
			ON CONFLICT(project_id, asset_id) DO NOTHING`, projectID, aid, now); err != nil {
			return fmt.Errorf("建立素材引用: %w", err)
		}
	}
	return tx.Commit()
}

// Unlink 解除引用，素材本体保留。
func (s *AssetStore) Unlink(projectID, assetID int64) error {
	if _, err := s.db.Exec(
		`DELETE FROM project_assets WHERE project_id = ? AND asset_id = ?`,
		projectID, assetID); err != nil {
		return fmt.Errorf("解除素材引用: %w", err)
	}
	return nil
}

func (s *AssetStore) IsLinked(projectID, assetID int64) (bool, error) {
	var n int
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM project_assets WHERE project_id = ? AND asset_id = ?`,
		projectID, assetID).Scan(&n); err != nil {
		return false, fmt.Errorf("查询素材引用: %w", err)
	}
	return n > 0, nil
}

// ProjectIDs 引用了这条素材的项目。删素材前先拿它，删完就没法回头查了。
func (s *AssetStore) ProjectIDs(assetID int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT project_id FROM project_assets WHERE asset_id = ?`, assetID)
	if err != nil {
		return nil, fmt.Errorf("查询素材引用项目: %w", err)
	}
	defer rows.Close()

	out := make([]int64, 0, 2)
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return nil, fmt.Errorf("查询素材引用项目: %w", err)
		}
		out = append(out, pid)
	}
	return out, rows.Err()
}

// DropTakes 项目解除引用后，反手指向这条素材的候选必须一起清掉 ——
// 候选指向的是「项目里能用的片子」，引用都没了就不该继续挂在那儿。
func (s *AssetStore) DropTakes(projectID, assetID int64) error {
	if _, err := s.db.Exec(`
		DELETE FROM takes
		WHERE resource_id = ?
		  AND shot_id IN (SELECT id FROM shots WHERE project_id = ?)`, assetID, projectID); err != nil {
		return fmt.Errorf("清理候选引用: %w", err)
	}
	return nil
}

// PurgeProject 项目被删时清掉它的引用。素材本体留在素材库里 ——
// 片子删了不代表素材没用，用户随时可能重开一个项目接着用。
func (s *AssetStore) PurgeProject(projectID int64) {
	if _, err := s.db.Exec(`DELETE FROM project_assets WHERE project_id = ?`, projectID); err != nil {
		logServerError("清空项目素材引用", err)
	}
}

func scanAsset(sc scanner) (Asset, error) {
	var (
		a       Asset
		meta    string
		created string
	)
	if err := sc.Scan(&a.ID, &a.Name, &a.Kind, &a.Ext, &a.MIME, &a.Size, &a.Stored,
		&a.Source, &meta, &created, &a.RefCount); err != nil {
		return Asset{}, err
	}
	a.Meta = normalizeMeta(meta)
	a.CreatedAt = parseTime(created)
	a.URL = fmt.Sprintf("/api/assets/%d/file", a.ID)
	return a, nil
}

// normalizeMeta 保证返回的一定是合法 JSON：库里存的东西可能被手工改坏，
// 一个坏字节就能让整个列表接口 500。
func normalizeMeta(s string) json.RawMessage {
	if b := strings.TrimSpace(s); b != "" && json.Valid([]byte(b)) {
		return json.RawMessage(b)
	}
	return json.RawMessage("{}")
}

// SanitizeFilename 只保留「一个文件名」：去掉路径成分、控制字符和首尾的点，
// 长度按 rune 截到 120。原始文件名会进数据库当展示名，所以不能让它带 ../ 之类的东西。
func SanitizeFilename(raw string) string {
	s := strings.ReplaceAll(raw, "\\", "/")
	s = path.Base(strings.TrimSpace(s))
	if s == "" || s == "." || s == "/" {
		return ""
	}

	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	s = b.String()

	ext := strings.ToLower(path.Ext(s))
	base := strings.Trim(strings.TrimSuffix(s, path.Ext(s)), ". ")
	if base == "" {
		base = "未命名"
	}
	if utf8.RuneCountInString(base) > 120 {
		base = string([]rune(base)[:120])
	}
	return base + ext
}

// StoredName 磁盘文件名：时间戳 + 随机后缀 + 原扩展名。
// 不用原文件名是为了避免同名覆盖、空格/中文/特殊符号带来的路径问题。
func StoredName(ext string) string {
	return time.Now().UTC().Format("20060102-150405") + "-" + id.Hex(4) + ext
}

// MoveLegacyFiles 把旧版 data/resources/<projectId>/* 搬进素材目录并清掉空目录。
//
// 只在老库升级时才会有活干；文件已经在素材目录里的会被跳过（幂等）。
// 同一个文件系统内 os.Rename 是原子的，跨设备才退化成复制 + 删源，
// 复制失败就把源文件留下 —— 宁可留一份多余的，也不能让用户素材凭空没了。
func MoveLegacyFiles(legacyRoot, assetRoot string) (int, error) {
	entries, err := os.ReadDir(legacyRoot)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取旧资源目录: %w", err)
	}
	if err := os.MkdirAll(assetRoot, 0o755); err != nil {
		return 0, fmt.Errorf("创建素材目录: %w", err)
	}

	moved := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue // 根目录下的散文件不属于任何项目，不动
		}
		dir := filepath.Join(legacyRoot, e.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			logServerError("读取旧资源目录 "+dir, err)
			continue
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			src := filepath.Join(dir, f.Name())
			dst := filepath.Join(assetRoot, f.Name())
			if _, err := os.Stat(dst); err == nil {
				continue // 同名已存在：素材目录里那份才是有效的，源文件留着
			}
			if err := moveFile(src, dst); err != nil {
				logServerError("迁移素材文件 "+f.Name(), err)
				continue
			}
			moved++
		}
		// 目录空了才删，避免把用户手工放进去的东西一起清掉
		if rest, err := os.ReadDir(dir); err == nil && len(rest) == 0 {
			_ = os.Remove(dir)
		}
	}
	return moved, nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// 跨文件系统（或目标被占用）时退回复制
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp-" + id.Hex(3)
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
