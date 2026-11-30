package store

import (
	"context"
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

// migrate 负责「新库建表 + 老库补列 + 老库升级」。
// 新建库直接按当前 schema 建；老库的 shots 表已经存在，CREATE TABLE IF NOT EXISTS 不会补新列，
// 所以列变更统一交给 ensureColumn（SQLite 没有 ADD COLUMN IF NOT EXISTS）。
func migrate(db *sql.DB) error {
	// 先把「项目私有资源」升级成全局素材库：表结构和文件位置都要变，
	// 必须在下面的建表语句之前跑，否则 CREATE TABLE assets 会和旧表名打架。
	if err := migrateLegacyResources(db); err != nil {
		return err
	}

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
		// 素材是全局库，不挂项目：文件本体在 data/assets/，这里只存元数据 + 出处 + 生成参数。
		// meta 存 JSON 原文（提示词 / 种子 / 采样参数 / 剪辑入出点），不同来源字段差得远，
		// 拆成列只会让后续工作流各加一列，最后变成一张比素材本身还难读的表。
		`CREATE TABLE IF NOT EXISTS assets (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			name        TEXT    NOT NULL,
			kind        TEXT    NOT NULL,
			ext         TEXT    NOT NULL,
			mime        TEXT    NOT NULL,
			size        INTEGER NOT NULL,
			stored_name TEXT    NOT NULL,
			source      TEXT    NOT NULL DEFAULT 'upload',
			meta        TEXT    NOT NULL DEFAULT '{}',
			created_at  TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_assets_created ON assets(id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_assets_kind ON assets(kind, id DESC)`,
		// 项目只存「引用」：同一段素材可以进多个项目，删项目不该把素材带走。
		`CREATE TABLE IF NOT EXISTS project_assets (
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			asset_id   INTEGER NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
			created_at TEXT    NOT NULL,
			PRIMARY KEY (project_id, asset_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_assets_asset ON project_assets(asset_id)`,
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
		// 候选（Take）：同一个分镜的多次产出，共享分镜参数，各自指向一条视频素材。
		// resource_id 级联删除 —— 素材被删了，引用它的候选自然失效，不能留悬空指针。
		`CREATE TABLE IF NOT EXISTS takes (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			shot_id      INTEGER NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
			resource_id  INTEGER NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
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

	// assets 是 resources 改名来的（老库），出处与元信息两列得补上。
	for _, c := range []struct{ name, decl string }{
		{"source", "TEXT NOT NULL DEFAULT 'upload'"},
		{"meta", "TEXT NOT NULL DEFAULT '{}'"},
	} {
		if err := ensureColumn(db, "assets", c.name, c.decl); err != nil {
			return err
		}
	}
	return nil
}

// migrateLegacyResources 把老库的「项目私有资源表」升级成全局素材库。
//
// 不是简单改名：老表有 NOT NULL 且带外键的 project_id，而 SQLite 不允许 DROP 一个
// 出现在外键约束里的列，所以只能重建表；takes.resource_id 的外键也跟着改指向 assets。
// 整个过程在一条独立连接上关掉外键约束执行（否则 DROP TABLE resources 会连带
// 级联删掉 takes 里的候选），结束后立刻把 pragma 打开并做一次一致性检查。
//
// ID 全部保持不变，所以分镜候选、提示词镜像这些按 ID 存着的东西升级后照样指得对。
// 文件搬运不在这里做（store 不该知道目录布局），由 app 启动时调 MoveLegacyFiles。
func migrateLegacyResources(db *sql.DB) error {
	cols, err := tableColumns(db, "resources")
	if err != nil {
		return err
	}
	if cols == nil || !cols["project_id"] {
		return nil // 没有旧表，或者已经是升级过的结构
	}

	hasAssets, err := tableColumns(db, "assets")
	if err != nil {
		return err
	}
	if hasAssets != nil {
		// 两张表同时存在只可能是上次升级中途退出：结构没换成，数据还在旧表。
		return fmt.Errorf("检测到 resources 与 assets 同时存在，无法判断哪份是准的；请手工合并后重试")
	}

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("升级素材库（取连接）: %w", err)
	}
	defer conn.Close()

	// pragma 在事务里是空操作，必须在 BEGIN 之前设，结束后再恢复。
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("升级素材库（关闭外键）: %w", err)
	}
	defer conn.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`)

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("升级素材库（开启事务）: %w", err)
	}
	defer tx.Rollback()

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS project_assets (
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			asset_id   INTEGER NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
			created_at TEXT    NOT NULL,
			PRIMARY KEY (project_id, asset_id)
		)`,
		// 归属关系先抄成引用，再动旧表
		`INSERT OR IGNORE INTO project_assets (project_id, asset_id, created_at)
			SELECT project_id, id, created_at FROM resources WHERE project_id > 0`,

		`CREATE TABLE assets_new (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			name        TEXT    NOT NULL,
			kind        TEXT    NOT NULL,
			ext         TEXT    NOT NULL,
			mime        TEXT    NOT NULL,
			size        INTEGER NOT NULL,
			stored_name TEXT    NOT NULL,
			source      TEXT    NOT NULL DEFAULT 'upload',
			meta        TEXT    NOT NULL DEFAULT '{}',
			created_at  TEXT    NOT NULL
		)`,
		`INSERT INTO assets_new (id, name, kind, ext, mime, size, stored_name, source, meta, created_at)
			SELECT id, name, kind, ext, mime, size, stored_name, 'upload', '{}', created_at FROM resources`,
		`DROP TABLE resources`,
		`ALTER TABLE assets_new RENAME TO assets`,

		// 候选表重建：外键从 resources 改指 assets，内容原样搬
		`CREATE TABLE takes_new (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			shot_id      INTEGER NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
			resource_id  INTEGER NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
			seed         INTEGER,
			note         TEXT    NOT NULL DEFAULT '',
			is_primary   INTEGER NOT NULL DEFAULT 0,
			duration_sec REAL    NOT NULL DEFAULT 0,
			created_at   TEXT    NOT NULL
		)`,
		`INSERT INTO takes_new (id, shot_id, resource_id, seed, note, is_primary, duration_sec, created_at)
			SELECT id, shot_id, resource_id, seed, note, is_primary, duration_sec, created_at FROM takes`,
		`DROP TABLE takes`,
		`ALTER TABLE takes_new RENAME TO takes`,
		`CREATE INDEX IF NOT EXISTS idx_takes_shot ON takes(shot_id, created_at DESC)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_takes_primary ON takes(shot_id) WHERE is_primary = 1`,
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("升级素材库: %w", err)
		}
	}

	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("升级素材库（校验外键）: %w", err)
	}
	broken := rows.Next()
	rows.Close()
	if broken {
		return fmt.Errorf("升级素材库失败：存在指不到素材的候选记录，已回滚")
	}
	return tx.Commit()
}

// tableColumns 返回表的列名集合；表不存在时返回 (nil, nil)。
func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, fmt.Errorf("读取表结构 %s: %w", table, err)
	}
	defer rows.Close()

	out := map[string]bool{}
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
			return nil, fmt.Errorf("读取表结构 %s: %w", table, err)
		}
		out[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取表结构 %s: %w", table, err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// ensureColumn 幂等补列：先读 PRAGMA table_info，缺了才 ALTER。
func ensureColumn(db *sql.DB, table, column, decl string) error {
	cols, err := tableColumns(db, table)
	if err != nil {
		return err
	}
	if cols == nil || cols[column] {
		return nil
	}
	if _, err := db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, decl)); err != nil {
		return fmt.Errorf("补列 %s.%s: %w", table, column, err)
	}
	return nil
}
