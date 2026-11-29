package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type server struct {
	db        *sql.DB
	projects  *projectStore
	resources *resourceStore
	shots     *shotStore
	tasks     *taskStore
	jobs      *jobStore
	llm       *llmStore
}

func logServerError(what string, err error) {
	log.Printf("%s: %v", what, err)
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

	path := dbPath()
	db, err := openDB(path)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()
	log.Printf("SQLite 已就绪: %s", path)
	resDir := resourceRoot(path)
	log.Printf("资源目录: %s", resDir)

	s := &server{
		db:        db,
		projects:  newProjectStore(db),
		resources: newResourceStore(db, resDir),
		shots:     newShotStore(db),
		tasks:     newTaskStore(),
		jobs:      newJobStore(),
		llm:       newLlmStore(db),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)

	// 项目
	mux.HandleFunc("GET /api/projects", s.listProjects)
	mux.HandleFunc("POST /api/projects", s.createProject)
	mux.HandleFunc("GET /api/projects/{id}", s.getProject)
	mux.HandleFunc("PATCH /api/projects/{id}", s.updateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.deleteProject)

	// 资源（项目内的视频 / 音频 / 文本）
	mux.HandleFunc("GET /api/projects/{id}/resources", s.listResources)
	mux.HandleFunc("POST /api/projects/{id}/resources", s.uploadResources)
	mux.HandleFunc("POST /api/projects/{id}/resources/text", s.createTextResource)
	mux.HandleFunc("GET /api/projects/{id}/resources/{rid}/file", s.serveResourceFile)
	mux.HandleFunc("DELETE /api/projects/{id}/resources/{rid}", s.deleteResource)

	// 视频编辑（时间轴）：元数据 / 胶片条 / 截取 / 抽帧 / 提音频，产物落成新资源
	mux.HandleFunc("GET /api/projects/{id}/resources/{rid}/media", s.resourceMedia)
	mux.HandleFunc("GET /api/projects/{id}/resources/{rid}/filmstrip", s.resourceFilmstrip)
	mux.HandleFunc("POST /api/projects/{id}/resources/{rid}/clip", s.clipResource)
	mux.HandleFunc("POST /api/projects/{id}/resources/{rid}/frame", s.frameResource)
	mux.HandleFunc("POST /api/projects/{id}/resources/{rid}/audio", s.audioResource)
	mux.HandleFunc("GET /api/jobs/{jid}", s.getJob)

	// 分镜与候选：分镜排序即成片顺序，候选是同一分镜的多个版本
	mux.HandleFunc("GET /api/projects/{id}/shots", s.listShots)
	mux.HandleFunc("POST /api/projects/{id}/shots", s.createShot)
	mux.HandleFunc("POST /api/projects/{id}/shots/reorder", s.reorderShots)
	mux.HandleFunc("PATCH /api/projects/{id}/shots/{sid}", s.updateShot)
	mux.HandleFunc("DELETE /api/projects/{id}/shots/{sid}", s.deleteShot)
	mux.HandleFunc("POST /api/projects/{id}/shots/{sid}/takes", s.addShotTake)
	mux.HandleFunc("DELETE /api/projects/{id}/shots/{sid}/takes/{tid}", s.deleteShotTake)
	mux.HandleFunc("POST /api/projects/{id}/shots/{sid}/takes/{tid}/primary", s.setPrimaryTake)

	// 早期演示任务，等 ComfyUI 接入后替换
	mux.HandleFunc("GET /api/videos", s.listTasks)
	mux.HandleFunc("POST /api/videos", s.createTask)

	// 大模型接入配置：全局设置，不挂项目
	mux.HandleFunc("GET /api/llm/configs", s.listLlmConfigs)
	mux.HandleFunc("POST /api/llm/configs", s.createLlmConfig)
	mux.HandleFunc("PATCH /api/llm/configs/{lid}", s.updateLlmConfig)
	mux.HandleFunc("DELETE /api/llm/configs/{lid}", s.deleteLlmConfig)
	mux.HandleFunc("POST /api/llm/configs/{lid}/activate", s.activateLlmConfig)
	mux.HandleFunc("POST /api/llm/configs/{lid}/test", s.testLlmConfig)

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
