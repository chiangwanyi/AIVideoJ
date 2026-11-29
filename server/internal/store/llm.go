package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// LlmConfig 一条 OpenAI 兼容大模型接入配置（base_url + api_key + model）。
//
// key 在本地 SQLite 里是明文：这是单机工具，要真加密就得管密钥，管密钥又得管密码，
// 收益不抵成本。代价是接口永远不回传明文，只回 hasKey 与末尾提示，前端也拿不到。
type LlmConfig struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Provider    string    `json:"provider"`
	BaseURL     string    `json:"baseUrl"`
	Model       string    `json:"model"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"maxTokens"`
	IsActive    bool      `json:"isActive"`
	HasKey      bool      `json:"hasKey"`
	KeyHint     string    `json:"keyHint"`
	Key         string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

var ErrLlmNotFound = errors.New("模型配置不存在")

// LlmInput 是创建与局部更新共用的入参。指针区分「没传」和「传了空值」。
type LlmInput struct {
	Name        *string  `json:"name"`
	Provider    *string  `json:"provider"`
	BaseURL     *string  `json:"baseUrl"`
	APIKey      *string  `json:"apiKey"`
	Model       *string  `json:"model"`
	Temperature *float64 `json:"temperature"`
	MaxTokens   *int     `json:"maxTokens"`
	ClearKey    bool     `json:"clearKey"`
}

const llmColumns = `id, name, provider, base_url, api_key, model, temperature, max_tokens, is_active, created_at, updated_at`

type LlmStore struct {
	db *sql.DB
}

func NewLlmStore(db *sql.DB) *LlmStore {
	return &LlmStore{db: db}
}

func (s *LlmStore) List() ([]LlmConfig, error) {
	rows, err := s.db.Query(`SELECT ` + llmColumns + ` FROM llm_configs ORDER BY is_active DESC, updated_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询模型配置: %w", err)
	}
	defer rows.Close()

	out := make([]LlmConfig, 0, 4)
	for rows.Next() {
		c, err := scanLlm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *LlmStore) Get(id int64) (LlmConfig, error) {
	row := s.db.QueryRow(`SELECT `+llmColumns+` FROM llm_configs WHERE id = ?`, id)
	c, err := scanLlm(row)
	if errors.Is(err, sql.ErrNoRows) {
		return LlmConfig{}, ErrLlmNotFound
	}
	return c, err
}

// active 返回当前生效的配置，没有配置时返回 ErrLlmNotFound —— 调用方据此提示「先去配模型」。
func (s *LlmStore) Active() (LlmConfig, error) {
	row := s.db.QueryRow(`SELECT ` + llmColumns + ` FROM llm_configs WHERE is_active = 1 ORDER BY id LIMIT 1`)
	c, err := scanLlm(row)
	if errors.Is(err, sql.ErrNoRows) {
		return LlmConfig{}, ErrLlmNotFound
	}
	return c, err
}

func (s *LlmStore) Create(in LlmInput) (LlmConfig, error) {
	c := LlmConfig{
		Name:        derefString(in.Name),
		Provider:    derefString(in.Provider),
		BaseURL:     derefString(in.BaseURL),
		Key:         strings.TrimSpace(derefString(in.APIKey)),
		Model:       derefString(in.Model),
		Temperature: 0.7,
		MaxTokens:   2048,
	}
	if in.Temperature != nil {
		c.Temperature = *in.Temperature
	}
	if in.MaxTokens != nil {
		c.MaxTokens = *in.MaxTokens
	}
	if err := normalizeLlm(&c); err != nil {
		return LlmConfig{}, err
	}

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM llm_configs`).Scan(&count); err != nil {
		return LlmConfig{}, fmt.Errorf("统计模型配置: %w", err)
	}

	now := time.Now().UTC().Format(timeLayout)
	active := 0
	// 第一条配置自动生效，否则新建完还得再点一次「启用」，属于无意义摩擦。
	if count == 0 {
		active = 1
	}
	res, err := s.db.Exec(`
		INSERT INTO llm_configs (name, provider, base_url, api_key, model, temperature, max_tokens, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Provider, c.BaseURL, c.Key, c.Model, c.Temperature, c.MaxTokens, active, now, now)
	if err != nil {
		return LlmConfig{}, fmt.Errorf("创建模型配置: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return LlmConfig{}, fmt.Errorf("读取新配置 ID: %w", err)
	}
	return s.Get(id)
}

func (s *LlmStore) Update(id int64, in LlmInput) (LlmConfig, error) {
	cur, err := s.Get(id)
	if err != nil {
		return LlmConfig{}, err
	}

	if in.Name != nil {
		cur.Name = *in.Name
	}
	if in.Provider != nil {
		cur.Provider = *in.Provider
	}
	if in.BaseURL != nil {
		cur.BaseURL = *in.BaseURL
	}
	if in.Model != nil {
		cur.Model = *in.Model
	}
	if in.Temperature != nil {
		cur.Temperature = *in.Temperature
	}
	if in.MaxTokens != nil {
		cur.MaxTokens = *in.MaxTokens
	}
	// apiKey 空字符串 = 不改（编辑弹窗不回填明文，留空是常态）；要清空得显式 clearKey。
	if in.APIKey != nil && strings.TrimSpace(*in.APIKey) != "" {
		cur.Key = strings.TrimSpace(*in.APIKey)
	}
	if in.ClearKey {
		cur.Key = ""
	}
	if err := normalizeLlm(&cur); err != nil {
		return LlmConfig{}, err
	}

	if _, err := s.db.Exec(`
		UPDATE llm_configs SET name = ?, provider = ?, base_url = ?, api_key = ?, model = ?,
			temperature = ?, max_tokens = ?, updated_at = ?
		WHERE id = ?`,
		cur.Name, cur.Provider, cur.BaseURL, cur.Key, cur.Model,
		cur.Temperature, cur.MaxTokens, time.Now().UTC().Format(timeLayout), id); err != nil {
		return LlmConfig{}, fmt.Errorf("更新模型配置: %w", err)
	}
	return s.Get(id)
}

func (s *LlmStore) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM llm_configs WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除模型配置: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("删除模型配置: %w", err)
	}
	if n == 0 {
		return ErrLlmNotFound
	}
	return nil
}

// setActive 保证全局只有一条生效配置：先清再置，放在事务里做，
// 别指望应用层每次都记得把别的行关掉。
func (s *LlmStore) SetActive(id int64) (LlmConfig, error) {
	if _, err := s.Get(id); err != nil {
		return LlmConfig{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return LlmConfig{}, fmt.Errorf("启用模型配置: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(timeLayout)
	if _, err := tx.Exec(`UPDATE llm_configs SET is_active = 0 WHERE is_active = 1`); err != nil {
		return LlmConfig{}, fmt.Errorf("停用旧配置: %w", err)
	}
	if _, err := tx.Exec(`UPDATE llm_configs SET is_active = 1, updated_at = ? WHERE id = ?`, now, id); err != nil {
		return LlmConfig{}, fmt.Errorf("启用新配置: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return LlmConfig{}, fmt.Errorf("提交启用: %w", err)
	}
	return s.Get(id)
}

func normalizeLlm(c *LlmConfig) error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return errors.New("配置名称不能为空")
	}
	if utf8.RuneCountInString(c.Name) > 60 {
		return errors.New("配置名称不能超过 60 字")
	}

	c.Provider = strings.TrimSpace(c.Provider)
	if c.Provider == "" {
		c.Provider = "custom"
	}

	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.BaseURL == "" {
		return errors.New("接口地址不能为空")
	}
	if !strings.HasPrefix(c.BaseURL, "http://") && !strings.HasPrefix(c.BaseURL, "https://") {
		return errors.New("接口地址必须以 http:// 或 https:// 开头")
	}

	c.Model = strings.TrimSpace(c.Model)
	if c.Model == "" {
		return errors.New("模型名不能为空")
	}
	if utf8.RuneCountInString(c.Model) > 100 {
		return errors.New("模型名不能超过 100 字")
	}

	if c.Temperature < 0 || c.Temperature > 2 {
		return errors.New("temperature 需在 0 ~ 2 之间")
	}
	if c.MaxTokens < 0 || c.MaxTokens > 32768 {
		return errors.New("maxTokens 需在 0 ~ 32768 之间")
	}
	return nil
}

func scanLlm(sc scanner) (LlmConfig, error) {
	var c LlmConfig
	var created, updated string
	var active int
	if err := sc.Scan(&c.ID, &c.Name, &c.Provider, &c.BaseURL, &c.Key, &c.Model,
		&c.Temperature, &c.MaxTokens, &active, &created, &updated); err != nil {
		return LlmConfig{}, err
	}
	c.IsActive = active == 1
	c.HasKey = c.Key != ""
	c.KeyHint = hintKey(c.Key)
	c.CreatedAt = parseTime(created)
	c.UpdatedAt = parseTime(updated)
	return c, nil
}

// hintKey 只露头尾：够用户认出是哪把 key，不够泄露。
func hintKey(key string) string {
	r := []rune(key)
	switch {
	case len(r) == 0:
		return ""
	case len(r) <= 8:
		return "••••"
	default:
		head := string(r[:3])
		tail := string(r[len(r)-4:])
		return head + "…" + tail
	}
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
