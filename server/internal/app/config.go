package app

import (
	"os"
	"path/filepath"
	"strings"

	"aivideoj/server/internal/store"
)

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
		ResourceDir: store.ResourceRoot(db),
		DistDirs:    []string{"../dist", "dist"},
	}
}

// dbPath 默认数据库位置：进程工作目录下的 data/aivideoj.db。
// 可用 AIVIDEOJ_DB 覆盖（传绝对路径最稳）。
func dbPath() string {
	if p := strings.TrimSpace(os.Getenv("AIVIDEOJ_DB")); p != "" {
		return p
	}
	return filepath.Join("data", "aivideoj.db")
}
