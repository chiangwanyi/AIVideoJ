package app

import (
	"os"
	"path/filepath"
	"strings"

	"aivideoj/server/internal/store"
)

// DefaultConfig 保持桌面老行为不变：读 PORT / AIVIDEOJ_DB / AIVIDEOJ_ASSETS，
// 默认 data/aivideoj.db，并从 ../dist 或 dist 托管前端。
// AIVIDEOJ_RESOURCES 现在只作为旧版资源目录的迁移来源。
//
// AIVIDEOJ_PASSCODE 只在把服务临时挂到公网时才需要配：配了之后整站要先输口令，
// 不配则和以前完全一样（本地开发不用天天输）。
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
		Addr:     addr,
		DBPath:   db,
		AssetDir: store.AssetRoot(db),
		DistDirs: []string{"../dist", "dist"},
		Passcode: strings.TrimSpace(os.Getenv("AIVIDEOJ_PASSCODE")),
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
