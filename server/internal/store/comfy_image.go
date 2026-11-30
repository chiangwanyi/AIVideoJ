package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ComfyImage 是一张已经落盘的文生图产物。
//
// 图本体放在 <data>/comfy/ 下（file 是相对文件名），这里只存元数据。
// 之所以要落一份自己的记录：ComfyUI 的 /history 只在内存里，它一重启就查不到了，
// 而用户翻历史图不该依赖 ComfyUI 当前进程活没活着。
type ComfyImage struct {
	ID             int64     `json:"id"`
	PromptID       string    `json:"promptId"`
	Prompt         string    `json:"prompt"`
	NegativePrompt string    `json:"negativePrompt"`
	Seed           int64     `json:"seed"`
	Width          int       `json:"width"`
	Height         int       `json:"height"`
	AspectRatio    string    `json:"aspectRatio"`
	Megapixels     float64   `json:"megapixels"`
	EnhancePrompt  bool      `json:"enhancePrompt"`
	ElapsedMs      int64     `json:"elapsedMs"`
	File           string    `json:"-"`
	CreatedAt      time.Time `json:"createdAt"`
}

type ComfyImageStore struct {
	db *sql.DB
}

func NewComfyImageStore(db *sql.DB) *ComfyImageStore {
	return &ComfyImageStore{db: db}
}

func (s *ComfyImageStore) Add(img ComfyImage) (ComfyImage, error) {
	now := time.Now().UTC()
	res, err := s.db.Exec(`
		INSERT INTO comfy_images
			(prompt_id, prompt, negative_prompt, seed, width, height, aspect_ratio, megapixels, enhance_prompt, elapsed_ms, file, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		img.PromptID, img.Prompt, img.NegativePrompt, img.Seed, img.Width, img.Height,
		img.AspectRatio, img.Megapixels, boolInt(img.EnhancePrompt), img.ElapsedMs,
		img.File, now.Format(timeLayout),
	)
	if err != nil {
		return ComfyImage{}, fmt.Errorf("保存出图记录: %w", err)
	}
	id, _ := res.LastInsertId()
	img.ID = id
	img.CreatedAt = now
	return img, nil
}

func (s *ComfyImageStore) List(limit int) ([]ComfyImage, error) {
	if limit <= 0 || limit > 200 {
		limit = 40
	}
	rows, err := s.db.Query(`
		SELECT id, prompt_id, prompt, negative_prompt, seed, width, height, aspect_ratio,
		       megapixels, enhance_prompt, elapsed_ms, file, created_at
		FROM comfy_images ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取出图记录: %w", err)
	}
	defer rows.Close()

	out := make([]ComfyImage, 0, limit)
	for rows.Next() {
		var (
			img     ComfyImage
			enhance int
			created string
		)
		if err := rows.Scan(&img.ID, &img.PromptID, &img.Prompt, &img.NegativePrompt, &img.Seed,
			&img.Width, &img.Height, &img.AspectRatio, &img.Megapixels, &enhance,
			&img.ElapsedMs, &img.File, &created); err != nil {
			return nil, fmt.Errorf("读取出图记录: %w", err)
		}
		img.EnhancePrompt = enhance == 1
		img.CreatedAt = parseTime(created)
		out = append(out, img)
	}
	return out, rows.Err()
}

func (s *ComfyImageStore) Get(id int64) (ComfyImage, error) {
	var (
		img     ComfyImage
		enhance int
		created string
	)
	err := s.db.QueryRow(`
		SELECT id, prompt_id, prompt, negative_prompt, seed, width, height, aspect_ratio,
		       megapixels, enhance_prompt, elapsed_ms, file, created_at
		FROM comfy_images WHERE id = ?`, id).
		Scan(&img.ID, &img.PromptID, &img.Prompt, &img.NegativePrompt, &img.Seed,
			&img.Width, &img.Height, &img.AspectRatio, &img.Megapixels, &enhance,
			&img.ElapsedMs, &img.File, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return ComfyImage{}, fmt.Errorf("出图记录不存在")
	}
	if err != nil {
		return ComfyImage{}, fmt.Errorf("读取出图记录: %w", err)
	}
	img.EnhancePrompt = enhance == 1
	img.CreatedAt = parseTime(created)
	return img, nil
}

// HasPrompt 判断这个 prompt_id 的图是不是已经落过盘，防止轮询重复下载。
func (s *ComfyImageStore) HasPrompt(promptID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM comfy_images WHERE prompt_id = ?`, promptID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("查出图记录: %w", err)
	}
	return n > 0, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListByPrompt 取同一个 prompt_id 产出的全部图（批量出图时可能不止一张）。
func (s *ComfyImageStore) ListByPrompt(promptID string) ([]ComfyImage, error) {
	rows, err := s.db.Query(`
		SELECT id, prompt_id, prompt, negative_prompt, seed, width, height, aspect_ratio,
		       megapixels, enhance_prompt, elapsed_ms, file, created_at
		FROM comfy_images WHERE prompt_id = ? ORDER BY id`, promptID)
	if err != nil {
		return nil, fmt.Errorf("读取出图记录: %w", err)
	}
	defer rows.Close()

	out := make([]ComfyImage, 0, 1)
	for rows.Next() {
		var (
			img     ComfyImage
			enhance int
			created string
		)
		if err := rows.Scan(&img.ID, &img.PromptID, &img.Prompt, &img.NegativePrompt, &img.Seed,
			&img.Width, &img.Height, &img.AspectRatio, &img.Megapixels, &enhance,
			&img.ElapsedMs, &img.File, &created); err != nil {
			return nil, fmt.Errorf("读取出图记录: %w", err)
		}
		img.EnhancePrompt = enhance == 1
		img.CreatedAt = parseTime(created)
		out = append(out, img)
	}
	return out, rows.Err()
}
