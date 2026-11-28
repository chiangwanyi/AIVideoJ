package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TaskStatus string

const (
	StatusQueued TaskStatus = "queued"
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

type server struct {
	mu     sync.RWMutex
	seq    int
	tasks  []Task
	distFS http.Handler
}

func newServer() *server {
	return &server{tasks: make([]Task, 0, 16)}
}

// listTasks GET /api/videos
func (s *server) listTasks(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	out := make([]Task, len(s.tasks))
	copy(out, s.tasks)
	s.mu.RUnlock()

	// 最新的排在最前
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	writeJSON(w, http.StatusOK, out)
}

// createTask POST /api/videos
func (s *server) createTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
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

	s.mu.Lock()
	s.seq++
	task := Task{
		ID:        "task_" + strconv.Itoa(s.seq),
		Prompt:    req.Prompt,
		Status:    StatusQueued,
		Ratio:     req.Ratio,
		Duration:  req.Duration,
		CreatedAt: time.Now(),
	}
	s.tasks = append(s.tasks, task)
	s.mu.Unlock()

	// 占位实现：真实场景这里应把任务投递给生成队列（如调用模型 API / MQ）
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
		s.mu.Lock()
		for i := range s.tasks {
			if s.tasks[i].ID == id {
				s.tasks[i].Status = step.status
				break
			}
		}
		s.mu.Unlock()
	}
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now(),
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil && !errors.Is(err, http.ErrHandlerTimeout) {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// withCORS 允许前端在非同源情况下直接调用（Vite 代理下其实用不到，方便直连调试）。
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

// spaHandler 托管前端构建产物，未命中的路径回落到 index.html（前端路由友好）。
func spaHandler(root string) (http.Handler, bool) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, false
	}
	fs := http.FileServer(http.Dir(root))
	index := filepath.Join(root, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if _, err := os.Stat(filepath.Join(root, filepath.Clean(r.URL.Path))); err == nil {
				fs.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFile(w, r, index)
	}), true
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	s := newServer()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/videos", s.listTasks)
	mux.HandleFunc("POST /api/videos", s.createTask)

	// 生产模式下（前端已 build）由 Go 直接托管 dist；开发时前端走 Vite dev server。
	// 从项目根跑 server/ 目录时是 ../dist，编译后在 server/ 内跑则可能是同级的 dist。
	distCandidates := []string{"../dist", "dist"}
	for _, dir := range distCandidates {
		if h, ok := spaHandler(dir); ok {
			mux.Handle("/", h)
			log.Printf("serving frontend from %s", dir)
			break
		}
	}

	addr := ":" + port
	srv := &http.Server{
		Addr:              addr,
		Handler:           withLog(withCORS(mux)),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("AIVideoJ server listening on http://127.0.0.1%s", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
