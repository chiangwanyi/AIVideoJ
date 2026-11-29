package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

// Config 是一次运行所需的全部外部输入。
//
// 桌面入口从环境变量拼（见 DefaultConfig）；嵌入式入口（Android 上的
// c-shared 库）由宿主进程显式给出——手机上进程 cwd 不可控，相对路径
// 写不进去，数据目录必须由宿主传进来。
type Config struct {
	// Addr 监听地址，形如 ":8080" 或 "127.0.0.1:18080"。空则 ":0" 随机端口。
	Addr string
	// DBPath SQLite 文件路径，目录不存在会自动创建。
	DBPath string
	// ResourceDir 资源根目录。空则取 DBPath 同级的 resources/。
	ResourceDir string
	// DistDirs 前端构建产物候选目录，按顺序取第一个存在的。空则不托管前端——
	// 嵌入式场景下前端在 APK 里，由 WebView 自己加载，Go 只管 /api。
	DistDirs []string
}

// DefaultConfig 保持桌面老行为不变：读 PORT / AIVIDEOJ_DB / AIVIDEOJ_RESOURCES，
// 默认 data/aivideoj.db，并从 ../dist 或 dist 托管前端。
func DefaultConfig() Config {
	addr := strings.TrimSpace(os.Getenv("PORT"))
	if addr == "" {
		addr = "8080"
	}
	if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}
	db := dbPath()
	return Config{
		Addr:        addr,
		DBPath:      db,
		ResourceDir: resourceRoot(db),
		DistDirs:    []string{"../dist", "dist"},
	}
}

// App 是一个已经跑起来的后端实例。嵌入式场景只关心 Addr 和 Close。
type App struct {
	httpSrv *http.Server
	addr    string
	db      *sql.DB
}

// Addr 返回可连的 host:port。监听 ":8080" 时 loopback 会解析成 [::]:8080，
// 这里统一换成 127.0.0.1，宿主直接拼 URL 就行。
func (a *App) Addr() string {
	host, port, err := net.SplitHostPort(a.addr)
	if err != nil {
		return a.addr
	}
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func (a *App) Close() error {
	var first error
	if a.httpSrv != nil {
		if err := a.httpSrv.Close(); err != nil {
			first = err
		}
	}
	if a.db != nil {
		if err := a.db.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Start 打开数据库、装配路由、开始监听。返回时服务已经在跑（监听成功才返回），
// 调用方不用自己轮询健康检查。
func Start(cfg Config) (*App, error) {
	if strings.TrimSpace(cfg.DBPath) == "" {
		return nil, errors.New("配置缺少 DBPath")
	}
	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		addr = ":0"
	}

	db, err := openDB(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("初始化数据库失败: %w", err)
	}
	log.Printf("SQLite 已就绪: %s", cfg.DBPath)

	resDir := strings.TrimSpace(cfg.ResourceDir)
	if resDir == "" {
		resDir = resourceRoot(cfg.DBPath)
	}
	if err := os.MkdirAll(resDir, 0o755); err != nil {
		db.Close()
		return nil, fmt.Errorf("创建资源目录 %s: %w", resDir, err)
	}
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

	mux := s.routes(cfg.DistDirs)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("监听 %s 失败: %w", addr, err)
	}

	app := &App{addr: ln.Addr().String(), db: db}
	app.httpSrv = &http.Server{
		Handler:           withLog(withCORS(mux)),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// 监听已经成功，Serve 在独立 goroutine 里跑；出错只记日志，不 panic，
	// 嵌入式场景下把进程带崩没有任何好处。
	go func() {
		if err := app.httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP 服务退出: %v", err)
		}
	}()

	log.Printf("AIVideoJ server listening on http://%s", app.Addr())
	return app, nil
}

// routes 装配全部接口。distDirs 为空表示不托管前端（嵌入式场景）。
func (s *server) routes(distDirs []string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/capabilities", s.getCapabilities)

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
	for _, dir := range distDirs {
		if h, ok := spaHandler(dir); ok {
			mux.Handle("/", h)
			log.Printf("serving frontend from %s", dir)
			break
		}
	}
	return mux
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
