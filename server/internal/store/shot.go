package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// 分镜（Shot）是成片的最小编排单位，候选（Take）是同一分镜的多次产出。
//
// 为什么拆成两张表而不是「一个分镜一个视频」：
//   - 一次生成不满意就覆盖上一个文件，用户几天内就会骂人；
//   - 同一个分镜的多次抽卡只在 seed 和少量参数上不同，共享分镜参数更省事；
//   - 主版本是候选上的标志位，切换不动文件，导出时才按分镜顺序取主版本。
//
// 这一版还没有 ComfyUI 生成链路（工作流模板模块未落地），候选只能从
// 已有视频资源里挑（例如视频编辑器截出来的片段）。表结构按生成链路预留了 seed/note，
// 接上工作流后只是多一条「生成完成后自动落一条 Take」的路径。
type Shot struct {
	ID          int64   `json:"id"`
	ProjectID   int64   `json:"projectId"`
	Position    int     `json:"position"`
	Name        string  `json:"name"`
	ShotType    string  `json:"shotType"` // 生成模板类型，决定接哪套工作流
	Ratio       string  `json:"ratio"`
	DurationSec float64 `json:"durationSec"` // 计划时长，候选缺失时用于估算成片长度
	Note        string  `json:"note"`
	PromptEN    string  `json:"promptEn"` // 英文原始提示词，生成时直接喂模型
	PromptZH    string  `json:"promptZh"` // 中文翻译，只用于界面阅读
	// PromptResourceID 指向素材库里那份提示词文本（assets.kind = text）。
	// 提示词既是分镜字段，也是可以浏览 / 下载 / 备份的项目资产，两处内容由
	// syncPromptResource 单点写入，不允许别处改这份文件。
	PromptResourceID int64     `json:"promptResourceId"`
	Takes            []Take    `json:"takes"`
	PrimaryTakeID    int64     `json:"primaryTakeId"` // 0 表示还没选主版本
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type Take struct {
	ID           int64     `json:"id"`
	ShotID       int64     `json:"shotId"`
	ResourceID   int64     `json:"resourceId"`
	ResourceName string    `json:"resourceName"`
	URL          string    `json:"url"`
	Size         int64     `json:"size"`
	Seed         *int64    `json:"seed"`
	Note         string    `json:"note"`
	IsPrimary    bool      `json:"isPrimary"`
	DurationSec  float64   `json:"durationSec"`
	CreatedAt    time.Time `json:"createdAt"`
}

var (
	ErrShotNotFound = errors.New("分镜不存在")
	ErrTakeNotFound = errors.New("候选不存在")
)

// ShotInputError 只表示「用户输入不合法」，和数据库/系统错误区分开，
// 前者回 400 并原样告诉用户，后者回 500 不泄漏内部信息。
type ShotInputError struct{ msg string }

func (e ShotInputError) Error() string { return e.msg }

func badShotInput(format string, args ...any) error {
	return ShotInputError{msg: fmt.Sprintf(format, args...)}
}

const (
	shotNameMaxLen   = 80
	shotNoteMaxLen   = 500
	shotPromptMaxLen = 4000
	shotDurationMax  = 600
)

// 分镜类型：决定生成时用哪套模板、需要哪些输入素材。
//
//	I2VA   首帧图起手（图生视频），必须有首帧参考图
//	T2VA   纯文生视频，不需要额外素材
//	Ref2VA 参考素材打底（人物/场景参考），再按提示词生成
//
// 这一版只落库和展示，接工作流后按它选模板。
const defaultShotType = "T2VA"

// 大小写容忍：前端传 Ref2VA，curl 手抖传 ref2va，都落到同一个规范值。
var shotTypes = map[string]string{
	"I2VA":   "I2VA",
	"T2VA":   "T2VA",
	"REF2VA": "Ref2VA",
}

type ShotStore struct {
	db  *sql.DB
	res *AssetStore // 提示词镜像要落素材库，没有它就不写素材（单测/裁剪场景）
}

func NewShotStore(db *sql.DB, res *AssetStore) *ShotStore {
	return &ShotStore{db: db, res: res}
}

const takeColumns = `
	t.id, t.shot_id, s.project_id, t.resource_id, r.name, r.size, t.seed, t.note,
	t.is_primary, t.duration_sec, t.created_at`

// list 返回项目下的分镜（按 position 升序），候选一起带上。
// 分镜数量在本地单机工具里不会大到需要分页，一次取全比让前端多次请求简单。
func (s *ShotStore) List(projectID int64) ([]Shot, error) {
	rows, err := s.db.Query(`
		SELECT id, project_id, position, name, shot_type, ratio, duration_sec, note,
		       prompt_en, prompt_zh, prompt_resource_id, created_at, updated_at
		FROM shots WHERE project_id = ? ORDER BY position ASC, id ASC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("查询分镜列表: %w", err)
	}
	defer rows.Close()

	shots := make([]Shot, 0, 16)
	index := make(map[int64]int, 16)
	for rows.Next() {
		sh, err := scanShot(rows)
		if err != nil {
			return nil, err
		}
		shots = append(shots, sh)
		index[sh.ID] = len(shots) - 1
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	takes, err := s.takesForProject(projectID)
	if err != nil {
		return nil, err
	}
	for _, t := range takes {
		i, ok := index[t.ShotID]
		if !ok {
			continue
		}
		shots[i].Takes = append(shots[i].Takes, t)
		if t.IsPrimary {
			shots[i].PrimaryTakeID = t.ID
		}
	}
	return shots, nil
}

func (s *ShotStore) takesForProject(projectID int64) ([]Take, error) {
	rows, err := s.db.Query(`
		SELECT `+takeColumns+`
		FROM takes t
		JOIN assets r ON r.id = t.resource_id
		JOIN shots s ON s.id = t.shot_id
		WHERE s.project_id = ?
		ORDER BY t.created_at ASC, t.id ASC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("查询候选列表: %w", err)
	}
	defer rows.Close()

	out := make([]Take, 0, 32)
	for rows.Next() {
		t, err := scanTake(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *ShotStore) Get(projectID, shotID int64) (Shot, error) {
	row := s.db.QueryRow(`
		SELECT id, project_id, position, name, shot_type, ratio, duration_sec, note,
		       prompt_en, prompt_zh, prompt_resource_id, created_at, updated_at
		FROM shots WHERE project_id = ? AND id = ?`, projectID, shotID)
	sh, err := scanShot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Shot{}, ErrShotNotFound
	}
	if err != nil {
		return Shot{}, err
	}

	rows, err := s.db.Query(`
		SELECT `+takeColumns+`
		FROM takes t
		JOIN assets r ON r.id = t.resource_id
		JOIN shots s ON s.id = t.shot_id
		WHERE t.shot_id = ? ORDER BY t.created_at ASC, t.id ASC`, shotID)
	if err != nil {
		return Shot{}, fmt.Errorf("查询候选: %w", err)
	}
	defer rows.Close()

	sh.Takes = make([]Take, 0, 4)
	for rows.Next() {
		t, err := scanTake(rows)
		if err != nil {
			return Shot{}, err
		}
		sh.Takes = append(sh.Takes, t)
		if t.IsPrimary {
			sh.PrimaryTakeID = t.ID
		}
	}
	return sh, rows.Err()
}

type ShotInput struct {
	Name        string  `json:"name"`
	ShotType    string  `json:"shotType"`
	Ratio       string  `json:"ratio"`
	DurationSec float64 `json:"durationSec"`
	Note        string  `json:"note"`
	PromptEN    string  `json:"promptEn"`
	PromptZH    string  `json:"promptZh"`
}

func (s *ShotStore) Create(projectID int64, in ShotInput, defaultRatio string) (Shot, error) {
	in, err := normalizeShotInput(in, defaultRatio)
	if err != nil {
		return Shot{}, err
	}

	var pos int
	if err := s.db.QueryRow(
		`SELECT COALESCE(MAX(position), 0) + 1 FROM shots WHERE project_id = ?`, projectID,
	).Scan(&pos); err != nil {
		return Shot{}, fmt.Errorf("计算分镜序号: %w", err)
	}

	now := time.Now().UTC().Format(timeLayout)
	res, err := s.db.Exec(`
		INSERT INTO shots (project_id, position, name, shot_type, ratio, duration_sec, note,
		                   prompt_en, prompt_zh, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, pos, in.Name, in.ShotType, in.Ratio, in.DurationSec, in.Note,
		in.PromptEN, in.PromptZH, now, now)
	if err != nil {
		return Shot{}, fmt.Errorf("创建分镜: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Shot{}, fmt.Errorf("读取分镜 ID: %w", err)
	}
	s.touchProject(projectID)

	sh, err := s.Get(projectID, id)
	if err != nil {
		return Shot{}, err
	}
	return s.withPromptResource(projectID, sh), nil
}

// ShotPatch 是「未提供 = 不改」的语义，用指针区分空字符串和没传。
type ShotPatch struct {
	Name        *string  `json:"name"`
	ShotType    *string  `json:"shotType"`
	Ratio       *string  `json:"ratio"`
	DurationSec *float64 `json:"durationSec"`
	Note        *string  `json:"note"`
	PromptEN    *string  `json:"promptEn"`
	PromptZH    *string  `json:"promptZh"`
}

func (s *ShotStore) Update(projectID, shotID int64, p ShotPatch) (Shot, error) {
	cur, err := s.Get(projectID, shotID)
	if err != nil {
		return Shot{}, err
	}

	in := ShotInput{
		Name:        cur.Name,
		ShotType:    cur.ShotType,
		Ratio:       cur.Ratio,
		DurationSec: cur.DurationSec,
		Note:        cur.Note,
		PromptEN:    cur.PromptEN,
		PromptZH:    cur.PromptZH,
	}
	if p.Name != nil {
		in.Name = *p.Name
	}
	if p.ShotType != nil {
		in.ShotType = *p.ShotType
	}
	if p.Ratio != nil {
		in.Ratio = *p.Ratio
	}
	if p.DurationSec != nil {
		in.DurationSec = *p.DurationSec
	}
	if p.Note != nil {
		in.Note = *p.Note
	}
	if p.PromptEN != nil {
		in.PromptEN = *p.PromptEN
	}
	if p.PromptZH != nil {
		in.PromptZH = *p.PromptZH
	}
	in, err = normalizeShotInput(in, cur.Ratio)
	if err != nil {
		return Shot{}, err
	}

	if _, err := s.db.Exec(`
		UPDATE shots SET name = ?, shot_type = ?, ratio = ?, duration_sec = ?, note = ?,
		                 prompt_en = ?, prompt_zh = ?, updated_at = ?
		WHERE project_id = ? AND id = ?`,
		in.Name, in.ShotType, in.Ratio, in.DurationSec, in.Note, in.PromptEN, in.PromptZH,
		time.Now().UTC().Format(timeLayout), projectID, shotID); err != nil {
		return Shot{}, fmt.Errorf("更新分镜: %w", err)
	}
	s.touchProject(projectID)

	sh, err := s.Get(projectID, shotID)
	if err != nil {
		return Shot{}, err
	}
	return s.withPromptResource(projectID, sh), nil
}

// withPromptResource 把提示词镜像到项目资源里，并把资源 ID 回填进返回值。
// 失败只记日志：提示词已经进库了，一份镜像写不下去不该让整次保存报错。
func (s *ShotStore) withPromptResource(projectID int64, sh Shot) Shot {
	rid, err := s.syncPromptResource(projectID, sh)
	if err != nil {
		logServerError("同步分镜提示词资源", err)
	}
	if rid > 0 {
		sh.PromptResourceID = rid
	}
	return sh
}

// syncPromptResource 让素材库里那份提示词文本跟分镜字段保持一致。
//
// 单点写入：只有这里能改这个文件，界面上那份文本资源是只读快照（没开编辑接口），
// 所以不存在两边各改一半的问题。文件内容不含时间戳，内容没变就不重写磁盘。
func (s *ShotStore) syncPromptResource(projectID int64, sh Shot) (int64, error) {
	if s.res == nil {
		return 0, nil
	}
	content := promptFileContent(sh)
	name := promptResourceName(sh)

	if sh.PromptResourceID > 0 {
		cur, err := s.res.Get(sh.PromptResourceID)
		if err == nil {
			full := s.res.Path(cur.Stored)
			old, readErr := os.ReadFile(full)
			changed := readErr != nil || string(old) != content
			if changed {
				if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
					return cur.ID, fmt.Errorf("写入提示词素材: %w", err)
				}
			}
			// 分镜改名 / 换位置后，素材名也得跟着走，否则资源列表里对不上号。
			if changed || cur.Name != name || cur.Size != int64(len(content)) {
				if err := s.res.RenameAndResize(cur.ID, name, int64(len(content))); err != nil {
					return cur.ID, err
				}
			}
			return cur.ID, nil
		}
		if !errors.Is(err, ErrAssetNotFound) {
			return sh.PromptResourceID, err
		}
		// 素材被人在素材页删了：下面重建一份，不让分镜指着一个不存在的 ID。
	}

	dir, err := s.res.EnsureDir()
	if err != nil {
		return 0, err
	}
	stored := StoredName(".md")
	full := filepath.Join(dir, stored)
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return 0, fmt.Errorf("写入提示词素材: %w", err)
	}
	res, err := s.res.Create(Asset{
		Name: name, Kind: KindText, Ext: ".md", MIME: MimeOf(".md", KindText),
		Size: int64(len(content)), Source: SourcePrompt,
	}, stored)
	if err != nil {
		_ = os.Remove(full)
		return 0, err
	}
	// 提示词文本也是素材，得挂进项目引用，否则项目资源页看不到它
	if err := s.res.Link(projectID, []int64{res.ID}); err != nil {
		return res.ID, err
	}
	if _, err := s.db.Exec(
		`UPDATE shots SET prompt_resource_id = ? WHERE project_id = ? AND id = ?`,
		res.ID, projectID, sh.ID); err != nil {
		return res.ID, fmt.Errorf("回填提示词资源 ID: %w", err)
	}
	return res.ID, nil
}

// ClearPromptResourceRef 在提示词资源被单独删除后清掉分镜上的引用。
// 不清也能用（下次保存会重建），但留着悬空 ID 会让「已同步到资源」显示一个死链接。
func (s *ShotStore) ClearPromptResourceRef(projectID, resourceID int64) {
	if _, err := s.db.Exec(
		`UPDATE shots SET prompt_resource_id = 0 WHERE project_id = ? AND prompt_resource_id = ?`,
		projectID, resourceID); err != nil {
		logServerError("清理提示词资源引用", err)
	}
}

// promptResourceName 是资源列表里显示的文件名：一眼能看出属于哪个分镜。
func promptResourceName(sh Shot) string {
	base := SanitizeFilename(fmt.Sprintf("提示词-SH%02d %s", sh.Position, sh.Name))
	base = strings.TrimSuffix(base, path.Ext(base))
	return base + ".md"
}

// promptFileContent 是镜像文件正文。英文原文原样保留（生成时直接喂模型），
// 中文翻译放在后面方便对照阅读；两边都为空时也给个空壳，别生成 0 字节文件。
func promptFileContent(sh Shot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 提示词 · SH%02d %s\n\n", sh.Position, sh.Name)
	fmt.Fprintf(&b, "> 类型 %s · 比例 %s\n\n", sh.ShotType, sh.Ratio)

	b.WriteString("## 英文提示词\n\n")
	if strings.TrimSpace(sh.PromptEN) == "" {
		b.WriteString("（空）\n")
	} else {
		b.WriteString(sh.PromptEN + "\n")
	}

	b.WriteString("\n## 中文翻译\n\n")
	if strings.TrimSpace(sh.PromptZH) == "" {
		b.WriteString("（空）\n")
	} else {
		b.WriteString(sh.PromptZH + "\n")
	}
	return b.String()
}

func (s *ShotStore) Delete(projectID, shotID int64) error {
	// 先记下提示词资源 ID：分镜没了，它那份提示词文本也不该留在资源里当孤儿。
	var promptResID int64
	if err := s.db.QueryRow(
		`SELECT prompt_resource_id FROM shots WHERE project_id = ? AND id = ?`, projectID, shotID,
	).Scan(&promptResID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("查询分镜: %w", err)
	}

	res, err := s.db.Exec(`DELETE FROM shots WHERE project_id = ? AND id = ?`, projectID, shotID)
	if err != nil {
		return fmt.Errorf("删除分镜: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("删除分镜: %w", err)
	}
	if n == 0 {
		return ErrShotNotFound
	}
	if promptResID > 0 && s.res != nil {
		if _, err := s.res.Delete(promptResID); err != nil && !errors.Is(err, ErrAssetNotFound) {
			logServerError("删除分镜提示词资源", err)
		}
	}
	if err := s.compact(projectID); err != nil {
		return err
	}
	s.touchProject(projectID)
	return nil
}

// reorder 接受完整的分镜 ID 顺序。要求集合完全一致，
// 免得前端拿着过期列表把别的分镜挤掉。
func (s *ShotStore) Reorder(projectID int64, ids []int64) error {
	cur, err := s.List(projectID)
	if err != nil {
		return err
	}
	if len(ids) != len(cur) {
		return badShotInput("分镜顺序与当前列表不一致，请刷新后重试")
	}
	want := make(map[int64]bool, len(cur))
	for _, sh := range cur {
		want[sh.ID] = true
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if !want[id] || seen[id] {
			return badShotInput("分镜顺序与当前列表不一致，请刷新后重试")
		}
		seen[id] = true
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("更新分镜顺序: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(timeLayout)
	for i, id := range ids {
		if _, err := tx.Exec(
			`UPDATE shots SET position = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
			i+1, now, projectID, id); err != nil {
			return fmt.Errorf("更新分镜顺序: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("更新分镜顺序: %w", err)
	}
	s.touchProject(projectID)
	return nil
}

// compact 把 position 重排成 1..n。删分镜后不重排的话，界面会出现 SH03 后面直接 SH07。
func (s *ShotStore) compact(projectID int64) error {
	rows, err := s.db.Query(
		`SELECT id FROM shots WHERE project_id = ? ORDER BY position ASC, id ASC`, projectID)
	if err != nil {
		return fmt.Errorf("重排分镜序号: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0, 16)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for i, id := range ids {
		if _, err := s.db.Exec(`UPDATE shots SET position = ? WHERE id = ?`, i+1, id); err != nil {
			return fmt.Errorf("重排分镜序号: %w", err)
		}
	}
	return nil
}

// addTake 把一条视频资源挂成分镜的候选。第一条自动成为主版本。
func (s *ShotStore) AddTake(projectID, shotID, resourceID int64, seed *int64, note string, durationSec float64) (Shot, error) {
	if _, err := s.Get(projectID, shotID); err != nil {
		return Shot{}, err
	}

	var kind string
	if err := s.db.QueryRow(
		`SELECT kind FROM assets WHERE id = ?`, resourceID,
	).Scan(&kind); errors.Is(err, sql.ErrNoRows) {
		return Shot{}, ErrAssetNotFound
	} else if err != nil {
		return Shot{}, fmt.Errorf("查询素材: %w", err)
	}
	if kind != KindVideo {
		return Shot{}, badShotInput("只有视频素材能作为分镜候选")
	}

	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > shotNoteMaxLen {
		return Shot{}, badShotInput("候选备注不能超过 %d 字", shotNoteMaxLen)
	}
	if durationSec < 0 || durationSec > 24*3600 {
		durationSec = 0
	}

	var dup int
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM takes WHERE shot_id = ? AND resource_id = ?`, shotID, resourceID,
	).Scan(&dup); err != nil {
		return Shot{}, fmt.Errorf("检查重复候选: %w", err)
	}
	if dup > 0 {
		return Shot{}, badShotInput("这个视频已经是该分镜的候选了")
	}

	var primary int
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM takes WHERE shot_id = ? AND is_primary = 1`, shotID,
	).Scan(&primary); err != nil {
		return Shot{}, fmt.Errorf("检查主版本: %w", err)
	}
	isPrimary := 0
	if primary == 0 {
		isPrimary = 1
	}

	if _, err := s.db.Exec(`
		INSERT INTO takes (shot_id, resource_id, seed, note, is_primary, duration_sec, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		shotID, resourceID, seed, note, isPrimary, durationSec,
		time.Now().UTC().Format(timeLayout)); err != nil {
		return Shot{}, fmt.Errorf("保存候选: %w", err)
	}
	s.touchShot(projectID, shotID)
	s.touchProject(projectID)
	return s.Get(projectID, shotID)
}

func (s *ShotStore) DeleteTake(projectID, shotID, takeID int64) (Shot, error) {
	var isPrimary int
	if err := s.db.QueryRow(`
		SELECT t.is_primary FROM takes t JOIN shots s ON s.id = t.shot_id
		WHERE s.project_id = ? AND s.id = ? AND t.id = ?`,
		projectID, shotID, takeID).Scan(&isPrimary); errors.Is(err, sql.ErrNoRows) {
		return Shot{}, ErrTakeNotFound
	} else if err != nil {
		return Shot{}, fmt.Errorf("查询候选: %w", err)
	}

	if _, err := s.db.Exec(`DELETE FROM takes WHERE id = ? AND shot_id = ?`, takeID, shotID); err != nil {
		return Shot{}, fmt.Errorf("删除候选: %w", err)
	}

	// 删掉的是主版本，就把最新的候选顶上，别让分镜退回「没有主版本」。
	if isPrimary == 1 {
		if _, err := s.db.Exec(`
			UPDATE takes SET is_primary = 1 WHERE id = (
				SELECT id FROM takes WHERE shot_id = ? ORDER BY created_at DESC, id DESC LIMIT 1
			)`, shotID); err != nil {
			return Shot{}, fmt.Errorf("重选主版本: %w", err)
		}
	}
	s.touchShot(projectID, shotID)
	s.touchProject(projectID)
	return s.Get(projectID, shotID)
}

func (s *ShotStore) SetPrimary(projectID, shotID, takeID int64) (Shot, error) {
	var exists int
	if err := s.db.QueryRow(`
		SELECT COUNT(*) FROM takes t JOIN shots s ON s.id = t.shot_id
		WHERE s.project_id = ? AND s.id = ? AND t.id = ?`,
		projectID, shotID, takeID).Scan(&exists); err != nil {
		return Shot{}, fmt.Errorf("查询候选: %w", err)
	}
	if exists == 0 {
		return Shot{}, ErrTakeNotFound
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Shot{}, fmt.Errorf("切换主版本: %w", err)
	}
	defer tx.Rollback()

	// 先清后设：部分唯一索引不允许同一分镜出现两个主版本。
	if _, err := tx.Exec(`UPDATE takes SET is_primary = 0 WHERE shot_id = ?`, shotID); err != nil {
		return Shot{}, fmt.Errorf("切换主版本: %w", err)
	}
	if _, err := tx.Exec(`UPDATE takes SET is_primary = 1 WHERE id = ? AND shot_id = ?`, takeID, shotID); err != nil {
		return Shot{}, fmt.Errorf("切换主版本: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Shot{}, fmt.Errorf("切换主版本: %w", err)
	}
	s.touchShot(projectID, shotID)
	s.touchProject(projectID)
	return s.Get(projectID, shotID)
}

// reconcile 在资源被删除后调用：引用它的候选已被级联清掉，
// 这里给失去主版本的分镜补一个新的，避免界面出现「有候选但没主版本」。
func (s *ShotStore) Reconcile(projectID int64) {
	if _, err := s.db.Exec(`
		UPDATE takes SET is_primary = 1 WHERE id IN (
			SELECT latest.id FROM shots s
			JOIN takes latest ON latest.id = (
				SELECT t2.id FROM takes t2 WHERE t2.shot_id = s.id
				ORDER BY t2.created_at DESC, t2.id DESC LIMIT 1
			)
			WHERE s.project_id = ?
			  AND NOT EXISTS (SELECT 1 FROM takes t3 WHERE t3.shot_id = s.id AND t3.is_primary = 1)
		)`, projectID); err != nil {
		logServerError("补齐分镜主版本", err)
	}
}

func (s *ShotStore) touchShot(projectID, shotID int64) {
	if _, err := s.db.Exec(
		`UPDATE shots SET updated_at = ? WHERE project_id = ? AND id = ?`,
		time.Now().UTC().Format(timeLayout), projectID, shotID); err != nil {
		logServerError("更新分镜时间", err)
	}
}

// touchProject 让项目列表的「最近更新」跟着分镜变化走，否则改完分镜首页还是旧时间。
func (s *ShotStore) touchProject(projectID int64) {
	if _, err := s.db.Exec(
		`UPDATE projects SET updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeLayout), projectID); err != nil {
		logServerError("更新项目时间", err)
	}
}

func normalizeShotInput(in ShotInput, defaultRatio string) (ShotInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, badShotInput("分镜名称不能为空")
	}
	if utf8.RuneCountInString(in.Name) > shotNameMaxLen {
		return in, badShotInput("分镜名称不能超过 %d 字", shotNameMaxLen)
	}
	in.ShotType = shotTypes[strings.ToUpper(strings.TrimSpace(in.ShotType))]
	if in.ShotType == "" {
		in.ShotType = defaultShotType
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > shotNoteMaxLen {
		return in, badShotInput("备注不能超过 %d 字", shotNoteMaxLen)
	}
	// 提示词只裁首尾空白，中间换行是分段语义，不能动。
	in.PromptEN = strings.TrimSpace(in.PromptEN)
	if utf8.RuneCountInString(in.PromptEN) > shotPromptMaxLen {
		return in, badShotInput("英文提示词不能超过 %d 字", shotPromptMaxLen)
	}
	in.PromptZH = strings.TrimSpace(in.PromptZH)
	if utf8.RuneCountInString(in.PromptZH) > shotPromptMaxLen {
		return in, badShotInput("中文翻译不能超过 %d 字", shotPromptMaxLen)
	}
	if !allowedRatios[in.Ratio] {
		in.Ratio = defaultRatio
	}
	if !allowedRatios[in.Ratio] {
		in.Ratio = "16:9"
	}
	if in.DurationSec < 0 || in.DurationSec > shotDurationMax {
		return in, badShotInput("计划时长只接受 0 ~ %d 秒", shotDurationMax)
	}
	return in, nil
}

func scanShot(sc scanner) (Shot, error) {
	var sh Shot
	var created, updated string
	if err := sc.Scan(&sh.ID, &sh.ProjectID, &sh.Position, &sh.Name, &sh.ShotType,
		&sh.Ratio, &sh.DurationSec, &sh.Note, &sh.PromptEN, &sh.PromptZH, &sh.PromptResourceID,
		&created, &updated); err != nil {
		return Shot{}, err
	}
	sh.Takes = []Take{}
	sh.CreatedAt = parseTime(created)
	sh.UpdatedAt = parseTime(updated)
	return sh, nil
}

func scanTake(sc scanner) (Take, error) {
	var t Take
	var projectID int64
	var seed sql.NullInt64
	var primary int
	var created string
	if err := sc.Scan(&t.ID, &t.ShotID, &projectID, &t.ResourceID, &t.ResourceName,
		&t.Size, &seed, &t.Note, &primary, &t.DurationSec, &created); err != nil {
		return Take{}, err
	}
	if seed.Valid {
		v := seed.Int64
		t.Seed = &v
	}
	t.IsPrimary = primary == 1
	// 素材文件地址与项目无关：同一段素材被多个项目引用时只有一份文件
	t.URL = fmt.Sprintf("/api/assets/%d/file", t.ResourceID)
	t.CreatedAt = parseTime(created)
	return t, nil
}
