package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"aivideoj/server/internal/store"
)

// GET /api/llm/configs
func (s *Server) listLlmConfigs(w http.ResponseWriter, _ *http.Request) {
	items, err := s.llm.List()
	if err != nil {
		logServerError("查询模型配置", err)
		writeError(w, http.StatusInternalServerError, "读取模型配置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/llm/configs
func (s *Server) createLlmConfig(w http.ResponseWriter, r *http.Request) {
	var in store.LlmInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	c, err := s.llm.Create(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// PATCH /api/llm/configs/{lid}
func (s *Server) updateLlmConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "lid", "配置 ID 不合法")
	if !ok {
		return
	}
	var in store.LlmInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	c, err := s.llm.Update(id, in)
	if err != nil {
		handleLlmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// DELETE /api/llm/configs/{lid}
func (s *Server) deleteLlmConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "lid", "配置 ID 不合法")
	if !ok {
		return
	}
	if err := s.llm.Delete(id); err != nil {
		handleLlmError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/llm/configs/{lid}/activate
func (s *Server) activateLlmConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "lid", "配置 ID 不合法")
	if !ok {
		return
	}
	c, err := s.llm.SetActive(id)
	if err != nil {
		handleLlmError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// llmTestResult 测试结果不抛 5xx：连不上模型是常态，前端要同时显示
// 「哪一步失败 + 打到哪个地址」，用 200 + ok=false 更好处理。
type llmTestResult struct {
	OK           bool   `json:"ok"`
	LatencyMs    int64  `json:"latencyMs"`
	Reply        string `json:"reply"`
	Error        string `json:"error"`
	Endpoint     string `json:"endpoint"`
	Model        string `json:"model"`
	TotalTokens  int    `json:"totalTokens"`
	PromptTokens int    `json:"promptTokens"`
}

// POST /api/llm/configs/{lid}/test
// 可选 body 覆盖 { baseUrl, model, apiKey }，方便编辑弹窗里用未保存的值先试一次。
// apiKey 传空则用库里存的 —— 编辑弹窗本来就不回填明文。
func (s *Server) testLlmConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "lid", "配置 ID 不合法")
	if !ok {
		return
	}
	cfg, err := s.llm.Get(id)
	if err != nil {
		handleLlmError(w, err)
		return
	}

	var over store.LlmInput
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &over); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
			return
		}
	}
	baseURL := cfg.BaseURL
	if over.BaseURL != nil && strings.TrimSpace(*over.BaseURL) != "" {
		baseURL = strings.TrimSpace(*over.BaseURL)
	}
	model := cfg.Model
	if over.Model != nil && strings.TrimSpace(*over.Model) != "" {
		model = strings.TrimSpace(*over.Model)
	}
	key := cfg.Key
	if over.APIKey != nil && strings.TrimSpace(*over.APIKey) != "" {
		key = strings.TrimSpace(*over.APIKey)
	}

	endpoint := chatEndpoint(baseURL)
	result := llmTestResult{Endpoint: endpoint, Model: model}

	messages := []chatMessage{{Role: "user", Content: "ping，只回一个词"}}
	start := time.Now()
	out, err := chatComplete(endpoint, key, model, messages, 0, 16, 20*time.Second)
	result.LatencyMs = time.Since(start).Milliseconds()
	result.TotalTokens = out.Usage.TotalTokens
	result.PromptTokens = out.Usage.PromptTokens
	if err != nil {
		result.Error = err.Error()
	} else {
		result.OK = true
		result.Reply = truncate(out.Text, 120)
	}

	// 连通性测试也记一条，方便用户在日志里对照「改了 key 之后到底通没通」。
	// 统计口径会把 kind=test 排除，不影响真实用量。
	s.recordLlmCall(store.LlmCallInput{
		ConfigID:         cfg.ID,
		ConfigName:       cfg.Name,
		Provider:         cfg.Provider,
		Model:            model,
		Kind:             store.LlmKindTest,
		Status:           callStatus(err),
		Endpoint:         out.Endpoint,
		RequestHeaders:   out.RequestHeaders,
		RequestBody:      out.RequestBody,
		ResponseBody:     out.ResponseBody,
		HTTPStatus:       out.HTTPStatus,
		LatencyMs:        result.LatencyMs,
		MaxTokens:        16,
		PromptTokens:     out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens,
		TotalTokens:      out.Usage.TotalTokens,
		PromptChars:      len([]rune(messages[0].Content)),
		ResponseChars:    len([]rune(out.Text)),
		Error:            errText(err),
	})

	writeJSON(w, http.StatusOK, result)
}

func handleLlmError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrLlmNotFound) {
		writeError(w, http.StatusNotFound, "模型配置不存在")
		return
	}
	// 校验类错误直接回给前端；只有真正的库错才落 500。
	if isValidationError(err) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	logServerError("模型配置操作", err)
	writeError(w, http.StatusInternalServerError, "服务端处理失败")
}

func isValidationError(err error) bool {
	msg := err.Error()
	for _, prefix := range []string{
		"配置名称", "接口地址", "模型名", "temperature", "maxTokens",
	} {
		if strings.HasPrefix(msg, prefix) {
			return true
		}
	}
	return false
}

// chatEndpoint 兼容两种粘贴习惯：只给 /v1，或者直接贴完整的 /v1/chat/completions。
func chatEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(b, "/chat/completions") {
		return b
	}
	return b + "/chat/completions"
}

// chatMessage 是 chat/completions 的最小消息结构。
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatUsage 是上游返回的 token 用量。部分网关不返回 usage，此时保持零值，
// 统计里就按「未知」处理，不要瞎估。
type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// chatOutcome 是一次调用的结果。失败时也要带回 HTTPStatus 和原始响应 ——
// 记录里能分清「没连上（0）」和「上游 401 / 429」，也能看到上游到底回了什么。
type chatOutcome struct {
	Text           string
	Usage          chatUsage
	HTTPStatus     int
	Endpoint       string
	RequestHeaders string
	RequestBody    string
	ResponseBody   string
}

// chatComplete 跑一次完整的 chat completion，返回首条消息正文、token 用量和完整请求链路。
// 非 2xx 时把上游的 error.message 带出来，比「状态码 401」有用得多。
func chatComplete(endpoint, apiKey, model string, messages []chatMessage, temperature float64, maxTokens int, timeout time.Duration) (chatOutcome, error) {
	out := chatOutcome{Endpoint: endpoint}

	payload, err := json.Marshal(map[string]any{
		"model":       model,
		"messages":    messages,
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"stream":      false,
	})
	if err != nil {
		return out, fmt.Errorf("组装请求: %w", err)
	}
	out.RequestBody = string(payload)

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return out, fmt.Errorf("接口地址不合法: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	out.RequestHeaders = maskedHeaders(req.Header)

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return out, fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()
	out.HTTPStatus = resp.StatusCode

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return out, fmt.Errorf("读取响应: %w", err)
	}
	out.ResponseBody = string(body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(out.ResponseBody)
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return out, fmt.Errorf("上游返回 %d: %s", resp.StatusCode, msg)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage chatUsage `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return out, fmt.Errorf("响应不是 OpenAI 兼容格式: %s", truncate(string(body), 200))
	}
	if len(parsed.Choices) == 0 {
		return out, errors.New("响应里没有 choices，可能不是 chat/completions 接口")
	}

	out.Usage = parsed.Usage
	// 有些网关只回 prompt/completion 不回 total，这里补一次，别让统计少算。
	if out.Usage.TotalTokens == 0 {
		out.Usage.TotalTokens = out.Usage.PromptTokens + out.Usage.CompletionTokens
	}
	out.Text = strings.TrimSpace(parsed.Choices[0].Message.Content)
	return out, nil
}

// maskedHeaders 把请求头转成可落库的 JSON。Authorization 只留方案名 ——
// 密钥绝不能进日志表，这是硬约束。
func maskedHeaders(h http.Header) string {
	safe := make(map[string]string, len(h))
	for k, v := range h {
		if strings.EqualFold(k, "Authorization") {
			scheme := "Bearer"
			if len(v) > 0 && !strings.HasPrefix(v[0], "Bearer ") {
				scheme = strings.SplitN(v[0], " ", 2)[0]
			}
			safe[k] = scheme + " ***"
			continue
		}
		safe[k] = strings.Join(v, ", ")
	}
	b, err := json.MarshalIndent(safe, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

// recordLlmCall 写调用记录 + 打一条结构化服务端日志。
// 记录失败只记日志，不影响本次调用结果 —— 统计是伴生能力，不能反过来拖垮主流程。
func (s *Server) recordLlmCall(in store.LlmCallInput) {
	model := in.Model
	if model == "" {
		model = "-"
	}
	log.Printf("[llm] kind=%s source=%s cfg=%d model=%s status=%s http=%d latency=%dms tokens=%d+%d err=%q",
		in.Kind, dash(in.Source), in.ConfigID, model, in.Status, in.HTTPStatus,
		in.LatencyMs, in.PromptTokens, in.CompletionTokens, in.Error)

	if s.llmCalls == nil {
		return
	}
	if _, err := s.llmCalls.Record(in); err != nil {
		logServerError("写入模型调用记录", err)
	}
}

func callStatus(err error) string {
	if err != nil {
		return store.LlmStatusError
	}
	return store.LlmStatusOK
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// GET /api/llm/calls?kind=&status=&limit=&offset=
func (s *Server) listLlmCalls(w http.ResponseWriter, r *http.Request) {
	if s.llmCalls == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "total": 0})
		return
	}
	q := r.URL.Query()
	f := store.LlmCallFilter{
		Kind:   strings.TrimSpace(q.Get("kind")),
		Status: strings.TrimSpace(q.Get("status")),
		Limit:  queryInt(q.Get("limit"), 50, 1, 200),
		Offset: queryInt(q.Get("offset"), 0, 0, 1<<31-1),
	}
	items, total, err := s.llmCalls.List(f)
	if err != nil {
		logServerError("查询模型调用记录", err)
		writeError(w, http.StatusInternalServerError, "读取调用记录失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  f.Limit,
		"offset": f.Offset,
	})
}

// GET /api/llm/calls/{cid} 返回单条完整记录：请求地址、请求头（密钥已脱敏）、
// 请求体和上游原始响应。列表接口不带这些，展开某一条时才取。
func (s *Server) getLlmCall(w http.ResponseWriter, r *http.Request) {
	if s.llmCalls == nil {
		writeError(w, http.StatusNotFound, "调用记录不存在")
		return
	}
	id, ok := pathInt(w, r, "cid", "记录 ID 不合法")
	if !ok {
		return
	}
	c, err := s.llmCalls.Get(id)
	if errors.Is(err, store.ErrLlmCallNotFound) {
		writeError(w, http.StatusNotFound, "调用记录不存在")
		return
	}
	if err != nil {
		logServerError("读取模型调用记录", err)
		writeError(w, http.StatusInternalServerError, "读取调用记录失败")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// DELETE /api/llm/calls?kind=
func (s *Server) clearLlmCalls(w http.ResponseWriter, r *http.Request) {
	if s.llmCalls == nil {
		writeJSON(w, http.StatusOK, map[string]any{"deleted": 0})
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && kind != store.LlmKindSkill && kind != store.LlmKindTest && kind != store.LlmKindChat {
		writeError(w, http.StatusBadRequest, "调用类型不合法")
		return
	}
	n, err := s.llmCalls.Clear(kind)
	if err != nil {
		logServerError("清空模型调用记录", err)
		writeError(w, http.StatusInternalServerError, "清空调用记录失败")
		return
	}
	log.Printf("[llm] 清空调用记录 kind=%s deleted=%d", dash(kind), n)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

// GET /api/llm/usage?days=
func (s *Server) llmUsage(w http.ResponseWriter, r *http.Request) {
	if s.llmCalls == nil {
		writeError(w, http.StatusInternalServerError, "调用统计未启用")
		return
	}
	days := queryInt(r.URL.Query().Get("days"), 14, 1, 90)
	u, err := s.llmCalls.Usage(days)
	if err != nil {
		logServerError("统计模型用量", err)
		writeError(w, http.StatusInternalServerError, "读取用量统计失败")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// queryInt 解析查询参数，非法值直接回落到默认值 —— 统计接口不值得为拼错的参数回 400。
func queryInt(raw string, def, min, max int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
