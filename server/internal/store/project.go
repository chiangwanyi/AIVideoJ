package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Project 是工作台的最小组织单位。一个项目最终包含分镜、素材与一条成片时间线。
// shotCount / durationSec 由分镜表现算，不单独存冗余字段 —— 本地数据量下
// 两条相关子查询比维护计数一致性便宜得多，也不会出现「删了分镜数字还挂着」。
type Project struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Cover        string    `json:"cover"`
	DefaultRatio string    `json:"defaultRatio"`
	ShotCount    int       `json:"shotCount"`
	DurationSec  int       `json:"durationSec"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

var ErrProjectNotFound = errors.New("项目不存在")

// 封面不是图片而是色板 key。真封面上线前，项目至少得有张能认的脸。
var coverPalette = []string{"aurora", "jade", "ember", "violet", "steel", "dusk", "amber", "ice"}

var allowedRatios = map[string]bool{"16:9": true, "9:16": true, "1:1": true, "4:3": true}

const timeLayout = time.RFC3339Nano

// projectColumns 带分镜数与预计成片时长。时长优先用分镜主版本候选的真实片长，
// 还没出候选的分镜退化成它的计划时长，这样列表上的数字不会因为没生成就全是 0。
const projectColumns = `p.id, p.name, p.description, p.cover, p.default_ratio, p.created_at, p.updated_at,
	(SELECT COUNT(*) FROM shots sh WHERE sh.project_id = p.id) AS shot_count,
	(SELECT CAST(ROUND(COALESCE(SUM(COALESCE(
		NULLIF((SELECT t.duration_sec FROM takes t WHERE t.shot_id = sh.id AND t.is_primary = 1), 0),
		sh.duration_sec)), 0)) AS INTEGER) AS duration_sec
	FROM shots sh WHERE sh.project_id = p.id)`

type ProjectStore struct {
	db *sql.DB
}

func NewProjectStore(db *sql.DB) *ProjectStore {
	return &ProjectStore{db: db}
}

// list 返回项目列表。sort: updated(默认) | created | name
func (s *ProjectStore) List(sort string) ([]Project, error) {
	order := "updated_at DESC, id DESC"
	switch sort {
	case "name":
		order = "name COLLATE NOCASE ASC, id DESC"
	case "created":
		order = "created_at DESC, id DESC"
	}

	rows, err := s.db.Query(`
		SELECT ` + projectColumns + `
		FROM projects p ORDER BY ` + order)
	if err != nil {
		return nil, fmt.Errorf("查询项目列表: %w", err)
	}
	defer rows.Close()

	out := make([]Project, 0, 16)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *ProjectStore) Get(id int64) (Project, error) {
	row := s.db.QueryRow(`
		SELECT `+projectColumns+`
		FROM projects p WHERE p.id = ?`, id)

	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrProjectNotFound
	}
	return p, err
}

func (s *ProjectStore) Create(name, description, ratio string) (Project, error) {
	name, err := normalizeName(name)
	if err != nil {
		return Project{}, err
	}
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > 200 {
		return Project{}, errors.New("描述不能超过 200 字")
	}
	if !allowedRatios[ratio] {
		ratio = "16:9"
	}

	// 色板按项目数轮转，保证新建的项目不会全是同一个颜色。
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM projects`).Scan(&count); err != nil {
		return Project{}, fmt.Errorf("统计项目数: %w", err)
	}
	cover := coverPalette[count%len(coverPalette)]

	now := time.Now().UTC()
	res, err := s.db.Exec(`
		INSERT INTO projects (name, description, cover, default_ratio, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		name, description, cover, ratio, now.Format(timeLayout), now.Format(timeLayout))
	if err != nil {
		return Project{}, fmt.Errorf("创建项目: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Project{}, fmt.Errorf("读取新项目 ID: %w", err)
	}
	return s.Get(id)
}

// patch 是「未提供 = 不改」的语义，用指针区分空字符串和没传。
type ProjectPatch struct {
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	DefaultRatio *string `json:"defaultRatio"`
	Cover        *string `json:"cover"`
}

func (s *ProjectStore) Update(id int64, p ProjectPatch) (Project, error) {
	cur, err := s.Get(id)
	if err != nil {
		return Project{}, err
	}

	if p.Name != nil {
		n, err := normalizeName(*p.Name)
		if err != nil {
			return Project{}, err
		}
		cur.Name = n
	}
	if p.Description != nil {
		d := strings.TrimSpace(*p.Description)
		if utf8.RuneCountInString(d) > 200 {
			return Project{}, errors.New("描述不能超过 200 字")
		}
		cur.Description = d
	}
	if p.DefaultRatio != nil {
		if !allowedRatios[*p.DefaultRatio] {
			return Project{}, errors.New("不支持的比例，只接受 16:9 / 9:16 / 1:1 / 4:3")
		}
		cur.DefaultRatio = *p.DefaultRatio
	}
	if p.Cover != nil && *p.Cover != "" {
		cur.Cover = *p.Cover
	}

	now := time.Now().UTC()
	if _, err := s.db.Exec(`
		UPDATE projects SET name = ?, description = ?, cover = ?, default_ratio = ?, updated_at = ?
		WHERE id = ?`,
		cur.Name, cur.Description, cur.Cover, cur.DefaultRatio, now.Format(timeLayout), id); err != nil {
		return Project{}, fmt.Errorf("更新项目: %w", err)
	}
	return s.Get(id)
}

func (s *ProjectStore) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除项目: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("删除项目: %w", err)
	}
	if n == 0 {
		return ErrProjectNotFound
	}
	return nil
}

func normalizeName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("项目名称不能为空")
	}
	if utf8.RuneCountInString(s) > 80 {
		return "", errors.New("项目名称不能超过 80 字")
	}
	return s, nil
}

// scanner 让 *sql.Row 和 *sql.Rows 共用一套扫描逻辑。
type scanner interface {
	Scan(dest ...any) error
}

func scanProject(sc scanner) (Project, error) {
	var p Project
	var created, updated string
	if err := sc.Scan(&p.ID, &p.Name, &p.Description, &p.Cover, &p.DefaultRatio,
		&created, &updated, &p.ShotCount, &p.DurationSec); err != nil {
		return Project{}, err
	}
	p.CreatedAt = parseTime(created)
	p.UpdatedAt = parseTime(updated)
	return p, nil
}

func parseTime(s string) time.Time {
	for _, layout := range []string{timeLayout, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
