package comfy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"aivideoj/server/internal/store"
)

// Service 负责一次文生图任务的完整生命周期：提交 → 后台盯进度 → 把图取回落盘。
//
// 关键点：**进度由后端自己推进**，不是前端轮询时顺手算出来的。
// 前端只是每几秒读一次数据库 —— 用户切走页面、刷新浏览器，任务照跑不误。
// 进程重启也没关系：Resume 会把还在 queued/running 的任务重新挂上 watcher。

const (
	statusQueued  = "queued"
	statusRunning = "running"
	statusDone    = "done"
	statusFailed  = "failed"

	watchInterval = 2 * time.Second
	watchTimeout  = 30 * time.Minute
)

type Service struct {
	client *Client
	jobs   *store.ComfyJobStore
	images *store.ComfyImageStore
	dir    string

	mu       sync.Mutex
	watching map[string]bool // 同一个 prompt_id 只允许一个 watcher
}

func NewService(client *Client, jobs *store.ComfyJobStore, images *store.ComfyImageStore, imageDir string) *Service {
	return &Service{
		client:   client,
		jobs:     jobs,
		images:   images,
		dir:      imageDir,
		watching: make(map[string]bool),
	}
}

// Submit 排一次出图任务，落库后立刻起 watcher，返回完整任务记录。
func (s *Service) Submit(ctx context.Context, port int, p Params) (store.ComfyJob, error) {
	graph, err := Build(p)
	if err != nil {
		return store.ComfyJob{}, err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return store.ComfyJob{}, fmt.Errorf("创建出图目录: %w", err)
	}

	id, err := s.client.Submit(ctx, port, graph, "aivideoj")
	if err != nil {
		return store.ComfyJob{}, err
	}

	job := store.ComfyJob{
		PromptID:       id,
		Status:         statusQueued,
		Prompt:         p.Prompt,
		NegativePrompt: p.NegativePrompt,
		Seed:           p.Seed,
		AspectRatio:    p.AspectRatio,
		Megapixels:     p.Megapixels,
		EnhancePrompt:  p.EnhancePrompt,
	}
	if err := s.jobs.Create(job); err != nil {
		return store.ComfyJob{}, err
	}
	go s.watch(port, id)
	return s.Status(id)
}

// Status 只读数据库：watcher 每 2 秒把 ComfyUI 的状态写回来，这里不再直接问 ComfyUI。
// 这样前端在哪个页面、有没有在轮询，都不影响任务推进。
func (s *Service) Status(promptID string) (store.ComfyJob, error) {
	job, err := s.jobs.Get(promptID)
	if err != nil {
		return store.ComfyJob{}, err
	}
	imgs, err := s.images.ListByPrompt(promptID)
	if err != nil {
		return store.ComfyJob{}, err
	}
	job.Images = imgs
	if job.Status == statusQueued || job.Status == statusRunning {
		// 数据库里的 elapsed 每 2 秒才更新一次，读的时候按创建时间补到当下
		job.ElapsedMs = time.Since(job.CreatedAt).Milliseconds()
	}
	return job, nil
}

// ListJobs 列出最近的任务，done 的带上图片。
func (s *Service) ListJobs(limit int) ([]store.ComfyJob, error) {
	jobs, err := s.jobs.List(limit)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		imgs, err := s.images.ListByPrompt(jobs[i].PromptID)
		if err != nil {
			return nil, err
		}
		jobs[i].Images = imgs
		if jobs[i].Status == statusQueued || jobs[i].Status == statusRunning {
			jobs[i].ElapsedMs = time.Since(jobs[i].CreatedAt).Milliseconds()
		}
	}
	return jobs, nil
}

// Resume 在进程启动时调用：把上次没跑完的任务重新挂上 watcher。
// ComfyUI 若已重启，它在历史里查不到这些 prompt，几次之后会被判失败，不会一直挂着。
func (s *Service) Resume(port int) {
	jobs, err := s.jobs.Unfinished()
	if err != nil {
		return
	}
	for _, j := range jobs {
		go s.watch(port, j.PromptID)
	}
}

// watch 是唯一推进任务状态的地方。每 2 秒问一次 ComfyUI：
//   - 排队 → 写 position
//   - 运行 → 写 elapsed
//   - 完成 → 下载图片、落库、标 done
//   - 失败 / 查不到 / 超时 / 长时间连不上 → 标 failed 并写原因
func (s *Service) watch(port int, promptID string) {
	s.mu.Lock()
	if s.watching[promptID] {
		s.mu.Unlock()
		return
	}
	s.watching[promptID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.watching, promptID)
		s.mu.Unlock()
	}()

	job, err := s.jobs.Get(promptID)
	if err != nil {
		return
	}

	deadline := time.Now().Add(watchTimeout)
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	unknown, faults := 0, 0
	for range ticker.C {
		elapsed := time.Since(job.CreatedAt).Milliseconds()
		if time.Now().After(deadline) {
			s.finish(promptID, statusFailed, "任务超时（30 分钟没有结果），已放弃追踪", elapsed)
			return
		}

		// 每次查询单独给超时，别让一次卡死把 watcher 拖住
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		st, err := s.client.Status(ctx, port, promptID)
		cancel()
		if err != nil {
			faults++
			// 连不上时保持原状态，但 elapsed 继续走，前端看得出还在等
			_ = s.jobs.Progress(promptID, statusRunning, 0, elapsed)
			if faults >= 15 {
				s.finish(promptID, statusFailed, "连不上 ComfyUI："+err.Error(), elapsed)
				return
			}
			continue
		}
		faults = 0

		switch st.State {
		case statusQueued:
			unknown = 0
			_ = s.jobs.Progress(promptID, statusQueued, st.Position, elapsed)
		case statusRunning:
			unknown = 0
			_ = s.jobs.Progress(promptID, statusRunning, 0, elapsed)
		case statusFailed:
			s.finish(promptID, statusFailed, st.Error, elapsed)
			return
		case statusDone:
			dlCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			imgs, err := s.collect(dlCtx, port, job)
			cancel()
			if err != nil {
				// 图已经跑出来了，下载失败就重试几次，别急着判失败
				faults++
				_ = s.jobs.Progress(promptID, statusRunning, 0, elapsed)
				if faults >= 5 {
					s.finish(promptID, statusFailed, "取图失败："+err.Error(), elapsed)
					return
				}
				continue
			}
			if len(imgs) == 0 {
				s.finish(promptID, statusFailed, "工作流跑完了，但没有产出图片（SaveImage 节点没拿到图）", elapsed)
				return
			}
			s.finish(promptID, statusDone, "", elapsed)
			return
		default: // unknown
			unknown++
			if unknown >= 5 {
				s.finish(promptID, statusFailed, "ComfyUI 里查不到这个任务了（多半是它被重启过）", elapsed)
				return
			}
		}
	}
}

func (s *Service) finish(promptID, status, errMsg string, elapsed int64) {
	_ = s.jobs.Finish(promptID, status, errMsg, elapsed)
}

// collect 幂等：同一个 prompt_id 已经落过盘就直接读库，不重复下载。
func (s *Service) collect(ctx context.Context, port int, job store.ComfyJob) ([]store.ComfyImage, error) {
	if saved, err := s.images.HasPrompt(job.PromptID); err != nil {
		return nil, err
	} else if saved {
		return s.images.ListByPrompt(job.PromptID)
	}

	st, err := s.client.Status(ctx, port, job.PromptID)
	if err != nil {
		return nil, err
	}
	if len(st.Images) == 0 {
		return nil, fmt.Errorf("工作流没有产出图片")
	}

	elapsed := time.Since(job.CreatedAt).Milliseconds()
	out := make([]store.ComfyImage, 0, len(st.Images))
	for i, ref := range st.Images {
		data, err := s.client.Download(ctx, port, ref)
		if err != nil {
			return nil, err
		}
		name := fmt.Sprintf("%s_%02d%s", job.PromptID, i, filepath.Ext(ref.Filename))
		if err := os.WriteFile(filepath.Join(s.dir, name), data, 0o644); err != nil {
			return nil, fmt.Errorf("保存图片: %w", err)
		}
		img, err := s.images.Add(store.ComfyImage{
			PromptID:       job.PromptID,
			Prompt:         job.Prompt,
			NegativePrompt: job.NegativePrompt,
			Seed:           job.Seed,
			Width:          ref.Metadata.Width,
			Height:         ref.Metadata.Height,
			AspectRatio:    job.AspectRatio,
			Megapixels:     job.Megapixels,
			EnhancePrompt:  job.EnhancePrompt,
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

// ListImages 读最近的出图记录。
func (s *Service) ListImages(limit int) ([]store.ComfyImage, error) {
	return s.images.List(limit)
}

// ImageStore 暴露图片 store，供 handler 按 id 查记录。
func (s *Service) ImageStore() *store.ComfyImageStore { return s.images }
