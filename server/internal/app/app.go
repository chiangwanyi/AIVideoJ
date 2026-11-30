// Package app 负责进程级装配：读配置、开数据库、准备资源目录、起监听、优雅关闭。
//
// 这里不含业务，也不写 SQL 和 HTTP handler —— 只是把 store / api 接起来。
package app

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

	"aivideoj/server/internal/api"
	"aivideoj/server/internal/skill"
	"aivideoj/server/internal/store"
)

// Config 是一次运行所需的全部外部输入，从环境变量拼（见 DefaultConfig）。
type Config struct {
	// Addr 监听地址，形如 ":8080" 或 "127.0.0.1:18080"。空则 ":0" 随机端口。
	Addr string
	// DBPath SQLite 文件路径，目录不存在会自动创建。
	DBPath string
	// AssetDir 素材根目录。空则取 DBPath 同级的 assets/。
	AssetDir string
	// DistDirs 前端构建产物候选目录，按顺序取第一个存在的。空则不托管前端。
	DistDirs []string
	// SkillsDir 技能根目录（内含 <id>/SKILL.md）。空则按 candidates 顺序探测。
	SkillsDir string
	// Passcode 访问口令。空表示不启用；非空时整站要先输口令（/login 与 /api/health 除外）。
	Passcode string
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

	db, err := store.OpenDB(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("初始化数据库失败: %w", err)
	}
	log.Printf("SQLite 已就绪: %s", cfg.DBPath)

	assetDir := strings.TrimSpace(cfg.AssetDir)
	if assetDir == "" {
		assetDir = store.AssetRoot(cfg.DBPath)
	}
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		db.Close()
		return nil, fmt.Errorf("创建素材目录 %s: %w", assetDir, err)
	}
	// 老库把文件放在 data/resources/<projectId>/ 下，升级后统一搬到素材目录。
	// 幂等：目录不存在就直接跳过，跑第二遍什么也不做。
	if moved, err := store.MoveLegacyFiles(store.LegacyResourceRoot(cfg.DBPath), assetDir); err != nil {
		log.Printf("迁移旧资源文件失败（素材库仍可用，旧文件留在原目录）: %v", err)
	} else if moved > 0 {
		log.Printf("已把 %d 个旧资源文件迁入素材库: %s", moved, assetDir)
	}
	log.Printf("素材目录: %s", assetDir)

	skills := skill.NewRegistry(skillDirs(cfg))
	log.Printf("技能目录: %s", skills.Dir())

	assets := store.NewAssetStore(db, assetDir)

	srv := api.New(api.Options{
		Projects:    store.NewProjectStore(db),
		Assets:      assets,
		Shots:       store.NewShotStore(db, assets),
		LLM:         store.NewLlmStore(db),
		LLMCalls:    store.NewLlmCallStore(db),
		Skills:      skills,
		Comfy:       store.NewComfyStore(db),
		ComfyImages: store.NewComfyImageStore(db),
		ComfyJobs:   store.NewComfyJobStore(db),
		ComfyDir:    filepath.Join(filepath.Dir(cfg.DBPath), "comfy"),
		LogDir:      filepath.Join(filepath.Dir(cfg.DBPath), "logs"),
		Passcode:    cfg.Passcode,
	})
	// 先恢复上次没跑完的出图任务，再把路由挂出去：任务推进不依赖前端是否在轮询
	srv.ResumeComfy()
	handler := srv.Handler(cfg.DistDirs)

	if strings.TrimSpace(cfg.Passcode) != "" {
		// 只报「开了」，绝不打印口令：日志会进 journal，等于把口令写在磁盘上
		log.Printf("访问口令已启用：全站需先输口令（/api/health 除外）")
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("监听 %s 失败: %w", addr, err)
	}

	out := &App{addr: ln.Addr().String(), db: db}
	out.httpSrv = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// 监听已经成功，Serve 在独立 goroutine 里跑；出错只记日志，不 panic，
	// 嵌入式场景下把进程带崩没有任何好处。
	go func() {
		if err := out.httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP 服务退出: %v", err)
		}
	}()

	log.Printf("AIVideoJ server listening on http://%s", out.Addr())
	return out, nil
}

// skillDirs 给技能目录排候选。cwd 不确定（dev 时是 server/，装完后可能是任意目录），
// 所以除了 cwd 下的 skills/，还从数据库位置倒推项目根——data/aivideoj.db → <root>/skills。
func skillDirs(cfg Config) []string {
	out := make([]string, 0, 4)
	if p := strings.TrimSpace(cfg.SkillsDir); p != "" {
		out = append(out, p)
	}
	if p := strings.TrimSpace(os.Getenv("AIVIDEOJ_SKILLS")); p != "" {
		out = append(out, p)
	}
	out = append(out, "skills", "../skills")
	if abs, err := filepath.Abs(cfg.DBPath); err == nil {
		root := filepath.Dir(filepath.Dir(abs))
		out = append(out, filepath.Join(root, "skills"))
	}
	return out
}
