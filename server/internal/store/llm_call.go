package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// 调用类型。kind 决定这条记录算不算进用量统计：
// test 是用户在设置页点「测试」打的最小请求，属于诊断行为，不该污染真实用量。
const (
	LlmKindSkill = "skill"
	LlmKindTest  = "test"
	LlmKindChat  = "chat"
)

const (
	LlmStatusOK    = "ok"
	LlmStatusError = "error"
)

// LlmCall 是一次大模型调用的完整记录：谁调的、打到哪个模型、花了多久、用了多少 token、
// 成功还是失败、失败原因是什么。配置上的名称 / provider / model 同时做快照落库，
// 这样配置改名或删除之后，历史记录仍然读得懂。
type LlmCall struct {
	ID               int64     `json:"id"`
	ConfigID         int64     `json:"configId"`
	ConfigName       string    `json:"configName"`
	Provider         string    `json:"provider"`
	Model            string    `json:"model"`
	Kind             string    `json:"kind"`
	Source           string    `json:"source"`
	Status           string    `json:"status"`
	HTTPStatus       int       `json:"httpStatus"`
	LatencyMs        int64     `json:"latencyMs"`
	Temperature      float64   `json:"temperature"`
	MaxTokens        int       `json:"maxTokens"`
	PromptTokens     int       `json:"promptTokens"`
	CompletionTokens int       `json:"completionTokens"`
	TotalTokens      int       `json:"totalTokens"`
	PromptChars      int       `json:"promptChars"`
	ResponseChars    int       `json:"responseChars"`
	Error            string    `json:"error"`
	CreatedAt        time.Time `json:"createdAt"`

	// 以下四项只在详情接口返回。列表里 50 条 × 几十 KB 的请求体没有任何意义，
	// 只会把响应撑大、把前端卡住，所以列表查询不取这四列。
	Endpoint       string `json:"endpoint,omitempty"`
	RequestHeaders string `json:"requestHeaders,omitempty"`
	RequestBody    string `json:"requestBody,omitempty"`
	ResponseBody   string `json:"responseBody,omitempty"`
}

// LlmCallInput 是写入时的入参。CreatedAt 由 store 统一打点，调用方不用管。
type LlmCallInput struct {
	ConfigID         int64
	ConfigName       string
	Provider         string
	Model            string
	Kind             string
	Source           string
	Status           string
	Endpoint         string
	RequestHeaders   string
	RequestBody      string
	ResponseBody     string
	HTTPStatus       int
	LatencyMs        int64
	Temperature      float64
	MaxTokens        int
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	PromptChars      int
	ResponseChars    int
	Error            string
}

// LlmCallFilter 是列表筛选条件。空字符串表示不按该维度过滤。
type LlmCallFilter struct {
	Kind   string
	Status string
	Limit  int
	Offset int
}

// LlmUsage 是调用量统计结果，口径为「最近 Days 天、排除连通性测试」。
type LlmUsage struct {
	Days   int             `json:"days"`
	Totals LlmUsageTotals  `json:"totals"`
	Daily  []LlmUsageDay   `json:"daily"`
	Models []LlmUsageModel `json:"models"`
}

type LlmUsageTotals struct {
	Calls            int       `json:"calls"`
	Success          int       `json:"success"`
	Failed           int       `json:"failed"`
	AvgLatencyMs     int64     `json:"avgLatencyMs"`
	MaxLatencyMs     int64     `json:"maxLatencyMs"`
	PromptTokens     int64     `json:"promptTokens"`
	CompletionTokens int64     `json:"completionTokens"`
	TotalTokens      int64     `json:"totalTokens"`
	TestCalls        int       `json:"testCalls"`
	LastCallAt       time.Time `json:"lastCallAt"`
}

type LlmUsageDay struct {
	Date   string `json:"date"`
	Calls  int    `json:"calls"`
	Failed int    `json:"failed"`
	Tokens int64  `json:"tokens"`
}

type LlmUsageModel struct {
	Model        string `json:"model"`
	Provider     string `json:"provider"`
	Calls        int    `json:"calls"`
	Failed       int    `json:"failed"`
	Tokens       int64  `json:"tokens"`
	AvgLatencyMs int64  `json:"avgLatencyMs"`
}

const llmCallColumns = `id, config_id, config_name, provider, model, kind, source, status,
	http_status, latency_ms, temperature, max_tokens, prompt_tokens, completion_tokens,
	total_tokens, prompt_chars, response_chars, error, created_at`

// 详情比列表多四列请求链路。两套列定义是为了让列表查询不去碰大字段。
const llmCallDetailExtra = `, endpoint, request_headers, request_body, response_body`

// 单条请求 / 响应体最多存 64KB。提示词再长也没有调试价值，反而会把数据库撑成几十 MB。
const maxStoredBody = 64 << 10

// ErrLlmCallNotFound 与配置的 ErrLlmNotFound 分开：一个找记录，一个找配置，别混。
var ErrLlmCallNotFound = errors.New("调用记录不存在")

type LlmCallStore struct {
	db *sql.DB
}

func NewLlmCallStore(db *sql.DB) *LlmCallStore {
	return &LlmCallStore{db: db}
}

// Record 落一条调用记录。写日志失败不应影响主流程，调用方自己决定降级方式。
func (s *LlmCallStore) Record(in LlmCallInput) (int64, error) {
	now := time.Now()
	res, err := s.db.Exec(`
		INSERT INTO llm_calls (config_id, config_name, provider, model, kind, source, status,
			endpoint, request_headers, request_body, response_body,
			http_status, latency_ms, temperature, max_tokens, prompt_tokens, completion_tokens,
			total_tokens, prompt_chars, response_chars, error, created_at, created_unix)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ConfigID, in.ConfigName, in.Provider, in.Model, in.Kind, in.Source, in.Status,
		truncateRunes(in.Endpoint, 500), truncateRunes(in.RequestHeaders, 4000),
		shrinkRequestBody(in.RequestBody, maxStoredBody), truncateBytes(in.ResponseBody, maxStoredBody),
		in.HTTPStatus, in.LatencyMs, in.Temperature, in.MaxTokens, in.PromptTokens,
		in.CompletionTokens, in.TotalTokens, in.PromptChars, in.ResponseChars,
		truncateRunes(in.Error, 1000), now.UTC().Format(timeLayout), now.Unix())
	if err != nil {
		return 0, fmt.Errorf("写入模型调用记录: %w", err)
	}
	return res.LastInsertId()
}

// Get 读一条完整记录，含请求链路。前端只在展开某一条时才调它。
func (s *LlmCallStore) Get(id int64) (LlmCall, error) {
	row := s.db.QueryRow(`SELECT `+llmCallColumns+llmCallDetailExtra+` FROM llm_calls WHERE id = ?`, id)
	c, err := scanLlmCallDetail(row)
	if errors.Is(err, sql.ErrNoRows) {
		return LlmCall{}, ErrLlmCallNotFound
	}
	if err != nil {
		return LlmCall{}, fmt.Errorf("读取模型调用记录: %w", err)
	}
	return c, nil
}

func (s *LlmCallStore) List(f LlmCallFilter) ([]LlmCall, int, error) {
	where, args := f.condition()

	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM llm_calls`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计模型调用记录: %w", err)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.db.Query(`
		SELECT `+llmCallColumns+` FROM llm_calls`+where+`
		ORDER BY created_unix DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询模型调用记录: %w", err)
	}
	defer rows.Close()

	items := make([]LlmCall, 0, limit)
	for rows.Next() {
		c, err := scanLlmCall(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, c)
	}
	return items, total, rows.Err()
}

// Clear 清空记录。kind 为空表示全清，否则只清指定类型。
func (s *LlmCallStore) Clear(kind string) (int64, error) {
	var res sql.Result
	var err error
	if kind == "" {
		res, err = s.db.Exec(`DELETE FROM llm_calls`)
	} else {
		res, err = s.db.Exec(`DELETE FROM llm_calls WHERE kind = ?`, kind)
	}
	if err != nil {
		return 0, fmt.Errorf("清空模型调用记录: %w", err)
	}
	return res.RowsAffected()
}

// Usage 汇总最近 days 天的调用量。按本地时区分组 —— 用户看的是自己的「今天」，
// 不是 UTC 的今天。SQLite 的 strftime 支持秒级偏移，比在 Go 里拉全量再聚合省事。
func (s *LlmCallStore) Usage(days int) (LlmUsage, error) {
	if days <= 0 {
		days = 14
	}
	if days > 90 {
		days = 90
	}

	now := time.Now()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	since := startOfToday.AddDate(0, 0, -(days - 1))
	sinceUnix := since.Unix()
	_, offsetSec := since.Zone()

	out := LlmUsage{Days: days, Daily: make([]LlmUsageDay, 0, days), Models: make([]LlmUsageModel, 0, 4)}

	// 总量：排除 test，测试请求不计入真实用量。
	var avgLatency, maxLatency, lastUnix float64
	if err := s.db.QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'ok' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(prompt_tokens), 0),
			COALESCE(SUM(completion_tokens), 0),
			COALESCE(SUM(total_tokens), 0),
			COALESCE(AVG(latency_ms), 0),
			COALESCE(MAX(latency_ms), 0),
			COALESCE(MAX(created_unix), 0)
		FROM llm_calls WHERE kind <> ? AND created_unix >= ?`,
		LlmKindTest, sinceUnix,
	).Scan(
		&out.Totals.Calls, &out.Totals.Success, &out.Totals.PromptTokens,
		&out.Totals.CompletionTokens, &out.Totals.TotalTokens, &avgLatency, &maxLatency, &lastUnix,
	); err != nil {
		return LlmUsage{}, fmt.Errorf("统计模型用量: %w", err)
	}
	out.Totals.Failed = out.Totals.Calls - out.Totals.Success
	out.Totals.AvgLatencyMs = int64(avgLatency)
	out.Totals.MaxLatencyMs = int64(maxLatency)
	if lastUnix > 0 {
		out.Totals.LastCallAt = time.Unix(int64(lastUnix), 0)
	}

	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM llm_calls WHERE kind = ? AND created_unix >= ?`,
		LlmKindTest, sinceUnix,
	).Scan(&out.Totals.TestCalls); err != nil {
		return LlmUsage{}, fmt.Errorf("统计连通性测试次数: %w", err)
	}

	// 按天：先聚合，再在 Go 里补零 —— 没调用的日子也要出现在图上，否则折线会骗人。
	daily := make(map[string]LlmUsageDay, days)
	rows, err := s.db.Query(`
		SELECT strftime('%Y-%m-%d', created_unix + ?, 'unixepoch') AS day,
			COUNT(*),
			COALESCE(SUM(CASE WHEN status <> 'ok' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(total_tokens), 0)
		FROM llm_calls WHERE kind <> ? AND created_unix >= ?
		GROUP BY day ORDER BY day`, offsetSec, LlmKindTest, sinceUnix)
	if err != nil {
		return LlmUsage{}, fmt.Errorf("按天统计模型用量: %w", err)
	}
	for rows.Next() {
		var d LlmUsageDay
		if err := rows.Scan(&d.Date, &d.Calls, &d.Failed, &d.Tokens); err != nil {
			rows.Close()
			return LlmUsage{}, fmt.Errorf("按天统计模型用量: %w", err)
		}
		daily[d.Date] = d
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return LlmUsage{}, fmt.Errorf("按天统计模型用量: %w", err)
	}
	rows.Close()

	for i := 0; i < days; i++ {
		key := since.AddDate(0, 0, i).Format("2006-01-02")
		if d, ok := daily[key]; ok {
			out.Daily = append(out.Daily, d)
			continue
		}
		out.Daily = append(out.Daily, LlmUsageDay{Date: key})
	}

	// 按模型：最多列 8 个，够看清主力模型，也不至于把界面撑爆。
	mrows, err := s.db.Query(`
		SELECT model, provider, COUNT(*),
			COALESCE(SUM(CASE WHEN status <> 'ok' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(total_tokens), 0),
			COALESCE(AVG(latency_ms), 0)
		FROM llm_calls WHERE kind <> ? AND created_unix >= ?
		GROUP BY model, provider ORDER BY COUNT(*) DESC, model LIMIT 8`,
		LlmKindTest, sinceUnix)
	if err != nil {
		return LlmUsage{}, fmt.Errorf("按模型统计用量: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		var m LlmUsageModel
		var avg float64
		if err := mrows.Scan(&m.Model, &m.Provider, &m.Calls, &m.Failed, &m.Tokens, &avg); err != nil {
			return LlmUsage{}, fmt.Errorf("按模型统计用量: %w", err)
		}
		m.AvgLatencyMs = int64(avg)
		out.Models = append(out.Models, m)
	}
	return out, mrows.Err()
}

func (f LlmCallFilter) condition() (string, []any) {
	clauses := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if k := strings.TrimSpace(f.Kind); k != "" {
		clauses = append(clauses, "kind = ?")
		args = append(args, k)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, st)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func scanLlmCall(sc scanner) (LlmCall, error) {
	var c LlmCall
	var created string
	if err := sc.Scan(llmCallScanTargets(&c, &created)...); err != nil {
		return LlmCall{}, err
	}
	c.CreatedAt = parseTime(created)
	return c, nil
}

func scanLlmCallDetail(sc scanner) (LlmCall, error) {
	var c LlmCall
	var created string
	targets := append(llmCallScanTargets(&c, &created),
		&c.Endpoint, &c.RequestHeaders, &c.RequestBody, &c.ResponseBody)
	if err := sc.Scan(targets...); err != nil {
		return LlmCall{}, err
	}
	c.CreatedAt = parseTime(created)
	return c, nil
}

// llmCallScanTargets 的字段顺序必须与 llmCallColumns 一致，改动要两边一起改。
func llmCallScanTargets(c *LlmCall, created *string) []any {
	return []any{
		&c.ID, &c.ConfigID, &c.ConfigName, &c.Provider, &c.Model, &c.Kind,
		&c.Source, &c.Status, &c.HTTPStatus, &c.LatencyMs, &c.Temperature, &c.MaxTokens,
		&c.PromptTokens, &c.CompletionTokens, &c.TotalTokens, &c.PromptChars,
		&c.ResponseChars, &c.Error, created,
	}
}

// truncateRunes 按字符截断，避免把完整上游响应塞进库里。
func truncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// truncateBytes 按字节上限截断（列存的是 TEXT，按字节更贴近实际占用）。
// 截断后补一行标记，前端能看出「这不是全部」，不会把残缺 JSON 当上游原样输出。
func truncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	b := []byte(s)[:n]
	// 别切在多字节字符中间，往回退到合法边界。
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b) + fmt.Sprintf("\n…[已截断，原始长度 %d 字节]", len(s))
}

// shrinkRequestBody 是请求体的截断策略。不能像响应体那样直接砍字节 ——
// 砍完就是半个 JSON，前端拆不出 messages，调试时最想看的东西反而丢了。
//
// 策略：短消息（≤1KB）原样保留，只把超长消息按字节占比收缩。
// 别让一条 100KB 的用户输入把 system 提示词一起压掉，那样日志就没法读了。
func shrinkRequestBody(raw string, limit int) string {
	if len(raw) <= limit {
		return raw
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return truncateBytes(raw, limit) // 不是 JSON（理论上不会），退回字节截断
	}
	msgs, ok := obj["messages"].([]any)
	if !ok || len(msgs) == 0 {
		return truncateBytes(raw, limit)
	}

	contents := make([]string, len(msgs))
	contentBytes := 0
	for i, m := range msgs {
		mm, _ := m.(map[string]any)
		c, _ := mm["content"].(string)
		contents[i] = c
		contentBytes += len(c)
	}

	// 固定开销 = 原文里除 content 以外的部分（键名、role、格式）；留 512 字节余量给 _note。
	fixed := len(raw) - contentBytes
	if fixed < 0 {
		fixed = 0
	}
	budget := limit - fixed - 512

	const keepIntact = 1024 // 短消息不参与收缩
	var bigIdx []int
	smallBytes, bigBytes := 0, 0
	for i, c := range contents {
		if len(c) <= keepIntact {
			smallBytes += len(c)
			continue
		}
		bigIdx = append(bigIdx, i)
		bigBytes += len(c)
	}

	obj["_note"] = fmt.Sprintf("请求体原始大小 %d 字节，超过 %d 字节上限", len(raw), limit)

	apply := func(avail int) {
		if avail < 0 {
			avail = 0
		}
		for _, i := range bigIdx {
			keep := 0
			if bigBytes > 0 {
				keep = avail * len(contents[i]) / bigBytes
			}
			mm, _ := msgs[i].(map[string]any)
			mm["content"] = cutBytes(contents[i], keep)
		}
	}

	if len(bigIdx) == 0 || budget-smallBytes <= 0 {
		// 没有大消息，或者光小消息就超了：只能对所有消息等比收缩。
		apply(budget)
	} else {
		avail := budget - smallBytes
		for attempt := 0; attempt < 8; attempt++ {
			apply(avail)
			out, err := json.Marshal(obj)
			if err == nil && len(out) <= limit {
				return string(out)
			}
			avail = avail * 85 / 100
			if avail <= 0 {
				break
			}
		}
	}

	if out, err := json.Marshal(obj); err == nil && len(out) <= limit {
		return string(out)
	}
	return truncateBytes(raw, limit)
}

// cutBytes 按字节截断一个字符串，退到合法 UTF-8 边界再补标记。
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	b := []byte(s)[:n]
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b) + fmt.Sprintf("…[截断 %d 字节]", len(s)-len(b))
}
