package api

import (
	"context"
	"sync"
	"time"

	"aivideoj/server/internal/id"
	"aivideoj/server/internal/store"
)

// 编辑任务：剪辑 / 抽帧 / 拆音频都是 ffmpeg 长时间跑，同步等会把 HTTP 连接吊住。
// 所以做成「提交 → 拿 jobId → 轮询」，前端才能给出真实进度。
//
// 任务只存在内存里：进程重启任务一起消失，产物文件要么已落盘（有记录），
// 要么是个半截文件被清掉。要不要持久化成任务表，等有了任务队列再说。

const (
	jobQueued  = "queued"
	jobRunning = "running"
	jobDone    = "done"
	jobFailed  = "failed"

	jobKindClip  = "clip"
	jobKindFrame = "frame"
	jobKindAudio = "audio"

	// 同时最多跑两个 ffmpeg：再多就是几个进程抢同一块 CPU，谁也快不了。
	jobConcurrency = 2
	jobKeepAfter   = 2 * time.Hour
)

type Job struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Progress   float64         `json:"progress"`
	Message    string          `json:"message"`
	Error      string          `json:"error"`
	Resource   *store.Resource `json:"resource,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
	FinishedAt time.Time       `json:"finishedAt"`
}

type jobStore struct {
	mu    sync.Mutex
	items map[string]*Job
	sem   chan struct{}
}

func newJobStore() *jobStore {
	return &jobStore{items: make(map[string]*Job), sem: make(chan struct{}, jobConcurrency)}
}

func (s *jobStore) add(kind, message string) Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gcLocked()

	j := &Job{
		ID:        id.Hex(8),
		Kind:      kind,
		Status:    jobQueued,
		Message:   message,
		CreatedAt: time.Now().UTC(),
	}
	s.items[j.ID] = j
	return *j
}

func (s *jobStore) get(id string) (Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.items[id]
	if !ok {
		return Job{}, false
	}
	return *j, true
}

func (s *jobStore) update(id string, fn func(*Job)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.items[id]; ok {
		fn(j)
	}
}

func (s *jobStore) start(id string) {
	s.update(id, func(j *Job) {
		j.Status = jobRunning
		j.Message = ""
	})
}

func (s *jobStore) message(id, msg string) {
	s.update(id, func(j *Job) { j.Message = msg })
}

func (s *jobStore) progress(id string, p float64) {
	s.update(id, func(j *Job) {
		if p > j.Progress {
			j.Progress = p
		}
	})
}

func (s *jobStore) succeed(id string, res store.Resource) {
	s.update(id, func(j *Job) {
		j.Status = jobDone
		j.Progress = 1
		j.Message = ""
		j.Error = ""
		j.Resource = &res
		j.FinishedAt = time.Now().UTC()
	})
}

func (s *jobStore) fail(id, msg string) {
	s.update(id, func(j *Job) {
		j.Status = jobFailed
		j.Message = ""
		j.Error = msg
		j.FinishedAt = time.Now().UTC()
	})
}

// acquire 抢一个执行槽。等槽的时候任务状态还是 queued，前端能显示「排队中」。
func (s *jobStore) acquire(ctx context.Context) bool {
	select {
	case s.sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *jobStore) release() { <-s.sem }

// gcLocked 顺手清掉两小时前结束的任务，别让 map 一直长。调用方已持锁。
func (s *jobStore) gcLocked() {
	cutoff := time.Now().Add(-jobKeepAfter)
	for id, j := range s.items {
		if !j.FinishedAt.IsZero() && j.FinishedAt.Before(cutoff) {
			delete(s.items, id)
		}
	}
}
