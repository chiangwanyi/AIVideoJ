package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ComfyConfig 是本地 ComfyUI 的启动配置（全局单条，跟项目无关）。
//
// 后端跑在 WSL，ComfyUI 跑在 Windows，所以这里存的是 **Windows 路径**
// （D:\ComfyUI\python_embeded\python.exe 这种），由 hostwin 包翻译成 /mnt/* 再执行。
type ComfyConfig struct {
	PythonExe string    `json:"pythonExe"`
	Dir       string    `json:"dir"`
	MainPy    string    `json:"mainPy"`
	Args      string    `json:"args"`
	Port      int       `json:"port"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func defaultComfyConfig() ComfyConfig {
	return ComfyConfig{MainPy: "main.py", Port: 8188}
}

type ComfyStore struct {
	db *sql.DB
}

func NewComfyStore(db *sql.DB) *ComfyStore {
	return &ComfyStore{db: db}
}

// Get 没有配置时返回默认值（端口 8188 / 入口 main.py），
// 这样「只监控、不接管启动」也能用：不填路径照样能看端口和内存。
func (s *ComfyStore) Get() (ComfyConfig, error) {
	var (
		c         = defaultComfyConfig()
		updatedAt string
	)
	err := s.db.QueryRow(`SELECT python_exe, comfy_dir, main_py, extra_args, port, updated_at FROM comfy_config WHERE id = 1`).
		Scan(&c.PythonExe, &c.Dir, &c.MainPy, &c.Args, &c.Port, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return ComfyConfig{}, fmt.Errorf("读取 ComfyUI 配置: %w", err)
	}
	if c.MainPy == "" {
		c.MainPy = "main.py"
	}
	if c.Port <= 0 {
		c.Port = 8188
	}
	if t, err := time.Parse(timeLayout, updatedAt); err == nil {
		c.UpdatedAt = t
	}
	return c, nil
}

// Save 整体覆盖（单行 upsert）。没有局部更新的语义：这个表单就五个字段，一次全给。
func (s *ComfyStore) Save(c ComfyConfig) (ComfyConfig, error) {
	if c.MainPy == "" {
		c.MainPy = "main.py"
	}
	if c.Port <= 0 {
		c.Port = 8188
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(`
		INSERT INTO comfy_config (id, python_exe, comfy_dir, main_py, extra_args, port, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			python_exe = excluded.python_exe,
			comfy_dir  = excluded.comfy_dir,
			main_py    = excluded.main_py,
			extra_args = excluded.extra_args,
			port       = excluded.port,
			updated_at = excluded.updated_at`,
		c.PythonExe, c.Dir, c.MainPy, c.Args, c.Port, now.Format(timeLayout),
	); err != nil {
		return ComfyConfig{}, fmt.Errorf("保存 ComfyUI 配置: %w", err)
	}
	c.UpdatedAt = now
	return c, nil
}
