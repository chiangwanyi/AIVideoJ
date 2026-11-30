package comfy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"aivideoj/server/internal/store"
)

// Service 把「提交工作流 → 查状态 → 把图收回来」串成一条线。
//
// 提交参数只放在内存里（prompt_id → 参数 + 开始时间）：它只用于补全落库元数据，
// 丢了不影响出图本身。真正需要长期留存的是图片记录，那部分在 SQLite 里。
// errBusy 表示另一个轮询正在下载同一批图，这次先别急着判定失败。
var errBusy = errors.New("图片还在下载")

type Service struct {
	client *Client
	images *store.ComfyImageStore
	dir    string

	mu     sync.Mutex
	meta   map[string]*jobMeta
	saving map[string]bool // 正在下载的 prompt_id，防止两次轮询重复下载
}

type jobMeta struct {
	params    Params
	startedAt time.Time
}

func NewService(client *Client, images *store.ComfyImageStore, imageDir string) *Service {
	return &Service{
		client: client,
		images: images,
		dir:    imageDir,
		meta:   make(map[string]*jobMeta),
		saving: make(map[string]bool),
	}
}

// JobStatus 是给前端的一次状态快照。
type JobStatus struct {
	State     string             `json:"state"`
	Position  int                `json:"position,omitempty"`
	ElapsedMs int64              `json:"elapsedMs"`
	Error     string             `json:"error,omitempty"`
	Images    []store.ComfyImage `json:"images"`
}

// Submit 排一次出图任务，返回 ComfyUI 的 prompt_id。
func (s *Service) Submit(ctx context.Context, port int, p Params) (string, error) {
	graph, err := Build(p)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", fmt.Errorf("创建出图目录: %w", err)
	}

	id, err := s.client.Submit(ctx, port, graph, "aivideoj")
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.meta[id] = &jobMeta{params: p, startedAt: time.Now()}
	for k := range s.meta {
		if k != id && len(s.meta) > 50 {
			delete(s.meta, k)
		}
	}
	s.mu.Unlock()
	return id, nil
}

// Status 查任务状态；一旦完成，顺手把图下载到本地并落库（只做一次）。
func (s *Service) Status(ctx context.Context, port int, promptID string) (JobStatus, error) {
	st, err := s.client.Status(ctx, port, promptID)
	if err != nil {
		return JobStatus{State: "unknown", Error: err.Error()}, nil
	}

	s.mu.Lock()
	meta := s.meta[promptID]
	s.mu.Unlock()

	out := JobStatus{State: st.State, Position: st.Position, Error: st.Error, Images: []store.ComfyImage{}}
	if meta != nil && st.State != "queued" {
		out.ElapsedMs = time.Since(meta.startedAt).Milliseconds()
	}
	if st.State != "done" {
		return out, nil
	}

	imgs, err := s.collect(ctx, port, promptID, st.Images, meta)
	if errors.Is(err, errBusy) {
		out.State = "running"
		return out, nil
	}
	if err != nil {
		out.State = "failed"
		out.Error = err.Error()
		return out, nil
	}
	out.Images = imgs
	if len(imgs) == 0 {
		out.State = "failed"
		out.Error = "工作流跑完了，但没有产出图片（SaveImage 节点没拿到图）"
	}
	return out, nil
}

// collect 幂等：同一个 prompt_id 已经落过盘就直接读库，不重复下载。
func (s *Service) collect(ctx context.Context, port int, promptID string, refs []ImageRef, meta *jobMeta) ([]store.ComfyImage, error) {
	if saved, err := s.images.HasPrompt(promptID); err != nil {
		return nil, err
	} else if saved {
		return s.images.ListByPrompt(promptID)
	}

	s.mu.Lock()
	if s.saving[promptID] {
		s.mu.Unlock()
		return nil, errBusy
	}
	s.saving[promptID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.saving, promptID)
		s.mu.Unlock()
	}()

	if len(refs) == 0 {
		return nil, fmt.Errorf("工作流没有产出图片")
	}

	p := Params{}
	elapsed := int64(0)
	if meta != nil {
		p = meta.params
		elapsed = time.Since(meta.startedAt).Milliseconds()
	}

	out := make([]store.ComfyImage, 0, len(refs))
	for i, ref := range refs {
		data, err := s.client.Download(ctx, port, ref)
		if err != nil {
			return nil, err
		}
		name := fmt.Sprintf("%s_%02d%s", promptID, i, filepath.Ext(ref.Filename))
		if err := os.WriteFile(filepath.Join(s.dir, name), data, 0o644); err != nil {
			return nil, fmt.Errorf("保存图片: %w", err)
		}
		img, err := s.images.Add(store.ComfyImage{
			PromptID:       promptID,
			Prompt:         p.Prompt,
			NegativePrompt: p.NegativePrompt,
			Seed:           p.Seed,
			Width:          ref.Metadata.Width,
			Height:         ref.Metadata.Height,
			AspectRatio:    p.AspectRatio,
			Megapixels:     p.Megapixels,
			EnhancePrompt:  p.EnhancePrompt,
			ElapsedMs:      elapsed,
			File:           name,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// Open 打开一张已落盘的图（交给 http.ServeContent 做 Range 和缓存头）。
func (s *Service) Open(img store.ComfyImage) (*os.File, error) {
	f, err := os.Open(filepath.Join(s.dir, img.File))
	if err != nil {
		return nil, fmt.Errorf("图片文件不存在: %w", err)
	}
	return f, nil
}

// List 读最近的出图记录。
func (s *Service) List(limit int) ([]store.ComfyImage, error) {
	return s.images.List(limit)
}

// Store 暴露底层 store，供 handler 按 id 查记录。
func (s *Service) Store() *store.ComfyImageStore { return s.images }
