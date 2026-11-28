package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// 默认数据库位置：进程工作目录下的 data/aivideoj.db
// 可用 AIVIDEOJ_DB 覆盖（传绝对路径最稳）。
const defaultDBPath = "data/aivideoj.db"

func dbPath() string {
	if p := strings.TrimSpace(os.Getenv("AIVIDEOJ_DB")); p != "" {
		return p
	}
	return defaultDBPath
}

// sqliteDSN 组装 DSN。app_id 没用上，pragma 通过 _pragma 传给驱动。
// WAL + busy_timeout 是为了避免「并发读写时 database is locked」。
func sqliteDSN(path string) string {
	p := filepath.ToSlash(path)
	// Windows 盘符路径要变成 /C:/xxx 才是 SQLite 认可的绝对路径；
	// 相对路径保持原样（相对进程 cwd）。
	if filepath.VolumeName(path) != "" {
		p = "/" + p
	}
	return fmt.Sprintf(
		"file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)",
		p,
	)
}

func openDB(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据库目录 %s: %w", dir, err)
		}
	}

	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		return nil, fmt.Errorf("打开数据库: %w", err)
	}

	// SQLite 单写者，连接数不宜多；4 个足够撑住本地单用户的并发读。
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接数据库: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// migrate 只做增量建表。列变更走 migrations 切片，别直接改已有语句。
func migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS projects (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			name          TEXT    NOT NULL,
			description   TEXT    NOT NULL DEFAULT '',
			cover         TEXT    NOT NULL DEFAULT 'aurora',
			default_ratio TEXT    NOT NULL DEFAULT '16:9',
			created_at    TEXT    NOT NULL,
			updated_at    TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_updated ON projects(updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_name ON projects(name)`,
		// 资源表只存元数据，文件本体在 data/resources/<projectId>/ 下。
		// ON DELETE CASCADE 保证删项目时记录跟着走（磁盘目录由 resourceStore.purge 清）。
		`CREATE TABLE IF NOT EXISTS resources (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name        TEXT    NOT NULL,
			kind        TEXT    NOT NULL,
			ext         TEXT    NOT NULL,
			mime        TEXT    NOT NULL,
			size        INTEGER NOT NULL,
			stored_name TEXT    NOT NULL,
			created_at  TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_resources_project ON resources(project_id, created_at DESC)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("执行迁移: %w", err)
		}
	}
	return nil
}
