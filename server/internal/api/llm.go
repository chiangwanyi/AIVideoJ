package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	Reply     string `json:"reply"`
	Error     string `json:"error"`
	Endpoint  string `json:"endpoint"`
	Model     string `json:"model"`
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

	start := time.Now()
	reply, err := chatPing(endpoint, key, model, 20*time.Second)
	result.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
	} else {
		result.OK = true
		result.Reply = reply
	}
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

// chatPing 发一次最小 chat completion，只用来验证「地址 + key + 模型名」这条路通不通。
func chatPing(endpoint, apiKey, model string, timeout time.Duration) (string, error) {
	reply, err := chatComplete(endpoint, apiKey, model,
		[]chatMessage{{Role: "user", Content: "ping，只回一个词"}}, 0, 16, timeout)
	return truncate(reply, 120), err
}

// chatComplete 跑一次完整的 chat completion 并返回首条消息正文。
// 非 2xx 时把上游的 error.message 带出来，比「状态码 401」有用得多。
func chatComplete(endpoint, apiKey, model string, messages []chatMessage, temperature float64, maxTokens int, timeout time.Duration) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"model":       model,
		"messages":    messages,
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"stream":      false,
	})
	if err != nil {
		return "", fmt.Errorf("组装请求: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("接口地址不合法: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("读取响应: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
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
		return "", fmt.Errorf("上游返回 %d: %s", resp.StatusCode, msg)
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("响应不是 OpenAI 兼容格式: %s", truncate(string(body), 200))
	}
	if len(out.Choices) == 0 {
		return "", errors.New("响应里没有 choices，可能不是 chat/completions 接口")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
