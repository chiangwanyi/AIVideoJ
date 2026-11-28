package main

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 这一层是早期的内存演示任务，等接入 ComfyUI 后整体替换成 shot/take 模型。
// 现在保留是为了不打断既有前端联调。

type TaskStatus string

const (
	StatusQueued  TaskStatus = "queued"
	StatusRunning TaskStatus = "running"
	StatusDone    TaskStatus = "done"
	StatusFailed  TaskStatus = "failed"
)

type Task struct {
	ID        string     `json:"id"`
	Prompt    string     `json:"prompt"`
	Status    TaskStatus `json:"status"`
	Ratio     string     `json:"ratio"`
	Duration  int        `json:"duration"`
	CreatedAt time.Time  `json:"createdAt"`
}

type createTaskRequest struct {
	Prompt string `json:"prompt"`
	Ratio  string `json:"ratio"`
	// Duration 单位秒，缺省 5
	Duration int `json:"duration"`
}

type taskStore struct {
	mu    sync.RWMutex
	seq   int
	tasks []Task
}

func newTaskStore() *taskStore {
	return &taskStore{tasks: make([]Task, 0, 16)}
}

// listTasks GET /api/videos
func (s *server) listTasks(w http.ResponseWriter, _ *http.Request) {
	s.tasks.mu.RLock()
	out := make([]Task, len(s.tasks.tasks))
	copy(out, s.tasks.tasks)
	s.tasks.mu.RUnlock()

	// 最新的排在最前
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	writeJSON(w, http.StatusOK, out)
}

// createTask POST /api/videos
func (s *server) createTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Prompt == "" {
		writeError(w, http.StatusBadRequest, "prompt 不能为空")
		return
	}
	if req.Ratio == "" {
		req.Ratio = "16:9"
	}
	if req.Duration <= 0 {
		req.Duration = 5
	}
	if req.Duration > 60 {
		req.Duration = 60
	}

	s.tasks.mu.Lock()
	s.tasks.seq++
	task := Task{
		ID:        "task_" + strconv.Itoa(s.tasks.seq),
		Prompt:    req.Prompt,
		Status:    StatusQueued,
		Ratio:     req.Ratio,
		Duration:  req.Duration,
		CreatedAt: time.Now(),
	}
	s.tasks.tasks = append(s.tasks.tasks, task)
	s.tasks.mu.Unlock()

	// 占位实现：真实场景这里应把任务投递给生成队列（如调用 ComfyUI /prompt）
	go s.fakeProgress(task.ID)

	writeJSON(w, http.StatusCreated, task)
}

// fakeProgress 仅用于本地演示：让任务状态自行流转，方便前端联调。
func (s *server) fakeProgress(id string) {
	steps := []struct {
		status TaskStatus
		after  time.Duration
	}{
		{StatusRunning, 2 * time.Second},
		{StatusDone, 6 * time.Second},
	}
	for _, step := range steps {
		time.Sleep(step.after)
		s.tasks.mu.Lock()
		for i := range s.tasks.tasks {
			if s.tasks.tasks[i].ID == id {
				s.tasks.tasks[i].Status = step.status
				break
			}
		}
		s.tasks.mu.Unlock()
	}
}
