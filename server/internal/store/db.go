package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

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

func OpenDB(path string) (*sql.DB, error) {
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

// migrate 负责「新库建表 + 老库补列」。
// 新建库直接按当前 schema 建；老库的 shots 表已经存在，CREATE TABLE IF NOT EXISTS 不会补新列，
// 所以列变更统一交给 ensureColumn（SQLite 没有 ADD COLUMN IF NOT EXISTS）。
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
		// ON DELETE CASCADE 保证删项目时记录跟着走（磁盘目录由 ResourceStore.purge 清）。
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
		// 分镜是成片的编排单位，position 决定成片顺序，始终从 1 连续排。
		// duration_sec 是「计划时长」；有了候选之后，项目总时长优先用候选的真实片长。
		// shot_type 决定生成走哪套模板（T2VA / I2VA / Ref2VA），不决定画面内容。
		`CREATE TABLE IF NOT EXISTS shots (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			position     INTEGER NOT NULL,
			name         TEXT    NOT NULL,
			shot_type    TEXT    NOT NULL DEFAULT 'T2VA',
			ratio        TEXT    NOT NULL DEFAULT '16:9',
			duration_sec REAL    NOT NULL DEFAULT 0,
			note         TEXT    NOT NULL DEFAULT '',
			prompt_en    TEXT    NOT NULL DEFAULT '',
			prompt_zh    TEXT    NOT NULL DEFAULT '',
			prompt_resource_id INTEGER NOT NULL DEFAULT 0,
			created_at   TEXT    NOT NULL,
			updated_at   TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_shots_project ON shots(project_id, position)`,
		// 候选（Take）：同一个分镜的多次产出，共享分镜参数，各自指向一条视频资源。
		// resource_id 级联删除 —— 资源被删了，引用它的候选自然失效，不能留悬空指针。
		`CREATE TABLE IF NOT EXISTS takes (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			shot_id      INTEGER NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
			resource_id  INTEGER NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
			seed         INTEGER,
			note         TEXT    NOT NULL DEFAULT '',
			is_primary   INTEGER NOT NULL DEFAULT 0,
			duration_sec REAL    NOT NULL DEFAULT 0,
			created_at   TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_takes_shot ON takes(shot_id, created_at DESC)`,
		// 一个分镜只能有一个主版本，用部分唯一索引兜住，别指望应用层永远记得清别的行。
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_takes_primary ON takes(shot_id) WHERE is_primary = 1`,
		// 大模型接入配置：全局维度，不跟项目走 —— 一把 key 会被所有项目共用，
		// 按项目复制只会让换 key 变成体力活。is_active 标记当前生效的那一条。
		`CREATE TABLE IF NOT EXISTS llm_configs (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			name        TEXT    NOT NULL,
			provider    TEXT    NOT NULL DEFAULT 'custom',
			base_url    TEXT    NOT NULL,
			api_key     TEXT    NOT NULL DEFAULT '',
			model       TEXT    NOT NULL,
			temperature REAL    NOT NULL DEFAULT 0.7,
			max_tokens  INTEGER NOT NULL DEFAULT 2048,
			is_active   INTEGER NOT NULL DEFAULT 0,
			created_at  TEXT    NOT NULL,
			updated_at  TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_llm_updated ON llm_configs(updated_at DESC)`,
		// 大模型调用记录：每次成功 / 失败的 chat/completions 都落一行，既当调用日志，
		// 也是用量统计的唯一数据源。配置被删除后记录仍然保留 —— 历史用量不该跟着配置消失，
		// 所以 config_id 只是快照，不建外键。
		// created_unix 用来做时间范围查询与分页排序：created_at 是 RFC3339 文本，
		// 小数秒位数不固定，字符串比较在整秒边界上会错。
		`CREATE TABLE IF NOT EXISTS llm_calls (
			id                INTEGER PRIMARY KEY AUTOINCREMENT,
			config_id         INTEGER NOT NULL DEFAULT 0,
			config_name       TEXT    NOT NULL DEFAULT '',
			provider          TEXT    NOT NULL DEFAULT '',
			model             TEXT    NOT NULL DEFAULT '',
			kind              TEXT    NOT NULL DEFAULT 'chat',
			source            TEXT    NOT NULL DEFAULT '',
			status            TEXT    NOT NULL DEFAULT 'ok',
			endpoint          TEXT    NOT NULL DEFAULT '',
			request_headers   TEXT    NOT NULL DEFAULT '',
			request_body      TEXT    NOT NULL DEFAULT '',
			response_body     TEXT    NOT NULL DEFAULT '',
			http_status       INTEGER NOT NULL DEFAULT 0,
			latency_ms        INTEGER NOT NULL DEFAULT 0,
			temperature       REAL    NOT NULL DEFAULT 0,
			max_tokens        INTEGER NOT NULL DEFAULT 0,
			prompt_tokens     INTEGER NOT NULL DEFAULT 0,
			completion_tokens INTEGER NOT NULL DEFAULT 0,
			total_tokens      INTEGER NOT NULL DEFAULT 0,
			prompt_chars      INTEGER NOT NULL DEFAULT 0,
			response_chars    INTEGER NOT NULL DEFAULT 0,
			error             TEXT    NOT NULL DEFAULT '',
			created_at        TEXT    NOT NULL,
			created_unix      INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_llm_calls_created ON llm_calls(created_unix DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_llm_calls_kind ON llm_calls(kind, created_unix DESC)`,
		// 本地 ComfyUI 的启动配置：全局单条，用 CHECK (id = 1) 把单行写死。
		// 路径是 Windows 路径（D:\ComfyUI\...），后端在 WSL 里翻译成 /mnt/d/... 再执行。
		`CREATE TABLE IF NOT EXISTS comfy_config (
			id         INTEGER PRIMARY KEY CHECK (id = 1),
			python_exe TEXT    NOT NULL DEFAULT '',
			comfy_dir  TEXT    NOT NULL DEFAULT '',
			main_py    TEXT    NOT NULL DEFAULT 'main.py',
			extra_args TEXT    NOT NULL DEFAULT '',
			port       INTEGER NOT NULL DEFAULT 8188,
			updated_at TEXT    NOT NULL
		)`,
		// 文生图产物：图本体落在 data/comfy/，这张表只存元数据和文件名。
		// 不依赖 ComfyUI 的 /history —— 它只在内存里，ComfyUI 一重启历史就没了。
		`CREATE TABLE IF NOT EXISTS comfy_images (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			prompt_id       TEXT    NOT NULL DEFAULT '',
			prompt          TEXT    NOT NULL DEFAULT '',
			negative_prompt TEXT    NOT NULL DEFAULT '',
			seed            INTEGER NOT NULL DEFAULT 0,
			width           INTEGER NOT NULL DEFAULT 0,
			height          INTEGER NOT NULL DEFAULT 0,
			aspect_ratio    TEXT    NOT NULL DEFAULT '',
			megapixels      REAL    NOT NULL DEFAULT 1,
			enhance_prompt  INTEGER NOT NULL DEFAULT 0,
			elapsed_ms      INTEGER NOT NULL DEFAULT 0,
			file            TEXT    NOT NULL,
			created_at      TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_comfy_images_created ON comfy_images(id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_comfy_images_prompt ON comfy_images(prompt_id)`,
		// 出图任务表：任务状态必须能被后端自己推进，不能依赖前端轮询 ——
		// 用户切页 / 刷新页面时前端不再轮询，但任务还在跑，回来必须看得到进度和结果。
		// 图片通过 prompt_id 关联 comfy_images，不强加外键（任务清理不该连带删图）。
		`CREATE TABLE IF NOT EXISTS comfy_jobs (
			prompt_id       TEXT PRIMARY KEY,
			status          TEXT    NOT NULL DEFAULT 'queued',
			prompt          TEXT    NOT NULL DEFAULT '',
			negative_prompt TEXT    NOT NULL DEFAULT '',
			seed            INTEGER NOT NULL DEFAULT 0,
			aspect_ratio    TEXT    NOT NULL DEFAULT '',
			megapixels      REAL    NOT NULL DEFAULT 1,
			enhance_prompt  INTEGER NOT NULL DEFAULT 0,
			position        INTEGER NOT NULL DEFAULT 0,
			elapsed_ms      INTEGER NOT NULL DEFAULT 0,
			error           TEXT    NOT NULL DEFAULT '',
			created_at      TEXT    NOT NULL,
			updated_at      TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_comfy_jobs_created ON comfy_jobs(created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_comfy_jobs_status ON comfy_jobs(status)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("执行迁移: %w", err)
		}
	}

	// 老库的 shots 是带 prompt 的旧结构，这里补上 shot_type；
	// 旧 prompt 列不再读写，留着不影响插入（有 DEFAULT ''）。
	if err := ensureColumn(db, "shots", "shot_type", "TEXT NOT NULL DEFAULT 'T2VA'"); err != nil {
		return err
	}
	// 提示词分中英两列：英文原文直接喂模型，中文翻译只给用户看。
	// 不复用旧 prompt 列 —— 它的语义不明（历史上存的是中文），拿来做英文原文会污染数据。
	// prompt_resource_id 指向那份把提示词落成项目资源的文本资源（0 = 还没同步）。
	for _, c := range []struct{ name, decl string }{
		{"prompt_en", "TEXT NOT NULL DEFAULT ''"},
		{"prompt_zh", "TEXT NOT NULL DEFAULT ''"},
		{"prompt_resource_id", "INTEGER NOT NULL DEFAULT 0"},
	} {
		if err := ensureColumn(db, "shots", c.name, c.decl); err != nil {
			return err
		}
	}

	// llm_calls 早期只存统计字段，后来才补请求链路。老库建过表，
	// CREATE TABLE IF NOT EXISTS 不会加列，只能逐列补。
	for _, c := range []struct{ name, decl string }{
		{"endpoint", "TEXT NOT NULL DEFAULT ''"},
		{"request_headers", "TEXT NOT NULL DEFAULT ''"},
		{"request_body", "TEXT NOT NULL DEFAULT ''"},
		{"response_body", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := ensureColumn(db, "llm_calls", c.name, c.decl); err != nil {
			return err
		}
	}
	return nil
}

// ensureColumn 幂等补列：先读 PRAGMA table_info，缺了才 ALTER。
func ensureColumn(db *sql.DB, table, column, decl string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return fmt.Errorf("读取表结构 %s: %w", table, err)
	}

	exists := false
	for rows.Next() {
		var (
			cid     int
			name    string
			ctype   string
			notNull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return fmt.Errorf("读取表结构 %s: %w", table, err)
		}
		if name == column {
			exists = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("读取表结构 %s: %w", table, err)
	}
	rows.Close()

	if exists {
		return nil
	}
	if _, err := db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, decl)); err != nil {
		return fmt.Errorf("补列 %s.%s: %w", table, column, err)
	}
	return nil
}
