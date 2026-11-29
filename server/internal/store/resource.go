package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"aivideoj/server/internal/id"
)

// 资源是挂在项目下的一份输入文件：视频 / 图片 / 音频 / 文本。
//
// 文件本体落在磁盘（默认 data/resources/<projectId>/），库里只存元数据。
// 理由很直接：
//   - SQLite 塞 BLOB 会让库文件跟着视频一起膨胀，备份和迁移都难受；
//   - 走 http.ServeContent 能直接支持 Range，前端 <video> 才能拖进度条；
//   - 以后接 ffmpeg 合成，给的是路径而不是字节流。
type Resource struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId"`
	Name      string    `json:"name"` // 展示名，保留用户原文件名
	Kind      string    `json:"kind"` // video | image | audio | text
	Ext       string    `json:"ext"`
	MIME      string    `json:"mime"`
	Size      int64     `json:"size"`
	URL       string    `json:"url"`
	Stored    string    `json:"-"` // 磁盘上的实际文件名，不对外暴露
	CreatedAt time.Time `json:"createdAt"`
}

const (
	KindVideo = "video"
	KindImage = "image"
	KindAudio = "audio"
	KindText  = "text"
)

// 白名单制。不在这张表里的扩展名一律拒收，免得项目目录变成垃圾桶。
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

var ErrResourceNotFound = errors.New("资源不存在")

// ResourceRoot 资源根目录：跟着数据库文件走，可用 AIVIDEOJ_RESOURCES 覆盖。
// 不写死成 ./resources —— 数据库被指到别处时，资源也该跟着走，不然一半数据在两处。
func ResourceRoot(dbFile string) string {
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

type ResourceStore struct {
	db  *sql.DB
	dir string
}

func NewResourceStore(db *sql.DB, dir string) *ResourceStore {
	return &ResourceStore{db: db, dir: dir}
}

// Root 资源根目录。调用方需要往同级目录放缓存（胶片条）时用。
func (s *ResourceStore) Root() string { return s.dir }

func (s *ResourceStore) projectDir(projectID int64) string {
	return filepath.Join(s.dir, strconv.FormatInt(projectID, 10))
}

func (s *ResourceStore) EnsureProjectDir(projectID int64) (string, error) {
	dir := s.projectDir(projectID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建资源目录: %w", err)
	}
	return dir, nil
}

func (s *ResourceStore) FilePath(projectID int64, stored string) string {
	return filepath.Join(s.projectDir(projectID), stored)
}

const resourceColumns = `id, project_id, name, kind, ext, mime, size, stored_name, created_at`

func (s *ResourceStore) List(projectID int64) ([]Resource, error) {
	rows, err := s.db.Query(`
		SELECT `+resourceColumns+` FROM resources
		WHERE project_id = ? ORDER BY created_at DESC, id DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("查询资源列表: %w", err)
	}
	defer rows.Close()

	out := make([]Resource, 0, 16)
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *ResourceStore) Get(projectID, id int64) (Resource, error) {
	row := s.db.QueryRow(`
		SELECT `+resourceColumns+` FROM resources WHERE project_id = ? AND id = ?`,
		projectID, id)
	r, err := scanResource(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Resource{}, ErrResourceNotFound
	}
	return r, err
}

func (s *ResourceStore) Create(projectID int64, name, kind, ext, mime, stored string, size int64) (Resource, error) {
	now := time.Now().UTC()
	res, err := s.db.Exec(`
		INSERT INTO resources (project_id, name, kind, ext, mime, size, stored_name, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, name, kind, ext, mime, size, stored, now.Format(timeLayout))
	if err != nil {
		return Resource{}, fmt.Errorf("保存资源记录: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Resource{}, fmt.Errorf("读取资源 ID: %w", err)
	}
	return s.Get(projectID, id)
}

// RenameAndResize 改展示名与体积。提示词镜像内容变了、分镜改名了都要调它，
// 磁盘上的 stored_name 不动 —— 文件名只是内部标识，改它要连带搬文件，不值当。
func (s *ResourceStore) RenameAndResize(projectID, id int64, name string, size int64) error {
	if _, err := s.db.Exec(
		`UPDATE resources SET name = ?, size = ? WHERE project_id = ? AND id = ?`,
		name, size, projectID, id); err != nil {
		return fmt.Errorf("更新资源信息: %w", err)
	}
	return nil
}

// delete 删记录顺带删文件。文件删不掉不算失败 —— 记录已经没了，
// 留个孤儿文件比让用户对着「删不掉」的列表强。
func (s *ResourceStore) Delete(projectID, id int64) (Resource, error) {
	r, err := s.Get(projectID, id)
	if err != nil {
		return Resource{}, err
	}
	if _, err := s.db.Exec(`DELETE FROM resources WHERE project_id = ? AND id = ?`, projectID, id); err != nil {
		return Resource{}, fmt.Errorf("删除资源: %w", err)
	}
	if err := os.Remove(s.FilePath(projectID, r.Stored)); err != nil && !errors.Is(err, os.ErrNotExist) {
		logServerError("删除资源文件 "+r.Stored, err)
	}
	return r, nil
}

// purge 在项目被删除时清空它的资源目录（行由外键级联删掉）。
func (s *ResourceStore) Purge(projectID int64) {
	if _, err := s.db.Exec(`DELETE FROM resources WHERE project_id = ?`, projectID); err != nil {
		logServerError("清空项目资源记录", err)
	}
	if err := os.RemoveAll(s.projectDir(projectID)); err != nil {
		logServerError("删除项目资源目录", err)
	}
}

func scanResource(sc scanner) (Resource, error) {
	var r Resource
	var created string
	if err := sc.Scan(&r.ID, &r.ProjectID, &r.Name, &r.Kind, &r.Ext, &r.MIME, &r.Size, &r.Stored, &created); err != nil {
		return Resource{}, err
	}
	r.CreatedAt = parseTime(created)
	r.URL = fmt.Sprintf("/api/projects/%d/resources/%d/file", r.ProjectID, r.ID)
	return r, nil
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
