package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ComfyJob 是一次文生图任务。
//
// 任务必须持久化，不能只活在内存或前端组件里：
// 用户点完「生成」就去干别的、甚至刷新页面，回来还得看得到它跑到哪了。
// 状态由后端的 watcher 定时写回，前端只是读。
type ComfyJob struct {
	PromptID       string       `json:"promptId"`
	Status         string       `json:"status"` // queued / running / done / failed
	Prompt         string       `json:"prompt"`
	NegativePrompt string       `json:"negativePrompt"`
	Seed           int64        `json:"seed"`
	AspectRatio    string       `json:"aspectRatio"`
	Megapixels     float64      `json:"megapixels"`
	EnhancePrompt  bool         `json:"enhancePrompt"`
	Position       int          `json:"position"`
	ElapsedMs      int64        `json:"elapsedMs"`
	Error          string       `json:"error"`
	CreatedAt      time.Time    `json:"createdAt"`
	UpdatedAt      time.Time    `json:"updatedAt"`
	Images         []ComfyImage `json:"images"`
}

type ComfyJobStore struct {
	db *sql.DB
}

func NewComfyJobStore(db *sql.DB) *ComfyJobStore {
	return &ComfyJobStore{db: db}
}

// Create 只在提交成功后调用：prompt_id 由 ComfyUI 生成，是这张表的主键。
func (s *ComfyJobStore) Create(j ComfyJob) error {
	now := time.Now().UTC()
	_, err := s.db.Exec(`
		INSERT INTO comfy_jobs
			(prompt_id, status, prompt, negative_prompt, seed, aspect_ratio, megapixels, enhance_prompt,
			 position, elapsed_ms, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, '', ?, ?)`,
		j.PromptID, statusOrQueued(j.Status), j.Prompt, j.NegativePrompt, j.Seed, j.AspectRatio,
		j.Megapixels, boolInt(j.EnhancePrompt), now.Format(timeLayout), now.Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("创建出图任务: %w", err)
	}
	return nil
}

// Progress 更新运行中的位置和耗时。状态不变，只刷新这两项，避免每 2 秒写一次全字段。
func (s *ComfyJobStore) Progress(promptID, status string, position int, elapsedMs int64) error {
	_, err := s.db.Exec(`
		UPDATE comfy_jobs SET status = ?, position = ?, elapsed_ms = ?, updated_at = ?
		WHERE prompt_id = ?`,
		status, position, elapsedMs, time.Now().UTC().Format(timeLayout), promptID)
	if err != nil {
		return fmt.Errorf("更新出图任务: %w", err)
	}
	return nil
}

// Finish 收尾：done 或 failed，顺带把 error / elapsed 定下来。
func (s *ComfyJobStore) Finish(promptID, status, errMsg string, elapsedMs int64) error {
	_, err := s.db.Exec(`
		UPDATE comfy_jobs SET status = ?, error = ?, elapsed_ms = ?, position = 0, updated_at = ?
		WHERE prompt_id = ?`,
		status, errMsg, elapsedMs, time.Now().UTC().Format(timeLayout), promptID)
	if err != nil {
		return fmt.Errorf("结束出图任务: %w", err)
	}
	return nil
}

func (s *ComfyJobStore) Get(promptID string) (ComfyJob, error) {
	row := s.db.QueryRow(`
		SELECT prompt_id, status, prompt, negative_prompt, seed, aspect_ratio, megapixels,
		       enhance_prompt, position, elapsed_ms, error, created_at, updated_at
		FROM comfy_jobs WHERE prompt_id = ?`, promptID)
	j, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ComfyJob{}, fmt.Errorf("任务不存在")
	}
	if err != nil {
		return ComfyJob{}, fmt.Errorf("读取出图任务: %w", err)
	}
	return j, nil
}

func (s *ComfyJobStore) List(limit int) ([]ComfyJob, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := s.db.Query(`
		SELECT prompt_id, status, prompt, negative_prompt, seed, aspect_ratio, megapixels,
		       enhance_prompt, position, elapsed_ms, error, created_at, updated_at
		FROM comfy_jobs ORDER BY created_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取出图任务: %w", err)
	}
	defer rows.Close()

	out := make([]ComfyJob, 0, limit)
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("读取出图任务: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Unfinished 给进程重启用：还在排队/运行的任务要重新挂上 watcher，
// 否则后端一重启任务就永远停在 running。
func (s *ComfyJobStore) Unfinished() ([]ComfyJob, error) {
	rows, err := s.db.Query(`
		SELECT prompt_id, status, prompt, negative_prompt, seed, aspect_ratio, megapixels,
		       enhance_prompt, position, elapsed_ms, error, created_at, updated_at
		FROM comfy_jobs WHERE status IN ('queued', 'running') ORDER BY created_at`)
	if err != nil {
		return nil, fmt.Errorf("读取未完成任务: %w", err)
	}
	defer rows.Close()

	var out []ComfyJob
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("读取未完成任务: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(dest ...any) error }

func scanJob(sc rowScanner) (ComfyJob, error) {
	var (
		j       ComfyJob
		enhance int
		created string
		updated string
	)
	err := sc.Scan(&j.PromptID, &j.Status, &j.Prompt, &j.NegativePrompt, &j.Seed, &j.AspectRatio,
		&j.Megapixels, &enhance, &j.Position, &j.ElapsedMs, &j.Error, &created, &updated)
	if err != nil {
		return ComfyJob{}, err
	}
	j.EnhancePrompt = enhance == 1
	j.CreatedAt = parseTime(created)
	j.UpdatedAt = parseTime(updated)
	j.Images = []ComfyImage{}
	return j, nil
}

func statusOrQueued(s string) string {
	if s == "" {
		return "queued"
	}
	return s
}
