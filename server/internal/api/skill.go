package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"aivideoj/server/internal/skill"
	"aivideoj/server/internal/store"
)

// 技能：扫描 skills/ 目录，把 SKILL.md 正文当作系统提示词，配合「大模型」里
// 当前生效的配置跑一次 chat/completions。前端只关心输入文本和输出文本。

// GET /api/skills
// dir 一并返回：前端能直接告诉用户「扫的是哪个目录」，省掉「为什么没有技能」的来回。
func (s *Server) listSkills(w http.ResponseWriter, _ *http.Request) {
	items, err := s.skills.List()
	if err != nil {
		logServerError("扫描技能目录", err)
		writeError(w, http.StatusInternalServerError, "扫描技能目录失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "dir": s.skills.Dir()})
}

// GET /api/skills/{sid}
func (s *Server) getSkill(w http.ResponseWriter, r *http.Request) {
	sk, err := s.skills.Get(r.PathValue("sid"))
	if err != nil {
		writeSkillError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sk)
}

// skillRunInput 只需要一段输入文本。技能差异由 SKILL.md 自己承担，
// 接口不为某个技能加专用字段。
type skillRunInput struct {
	Input string `json:"input"`
}

type skillRunResult struct {
	Text      string `json:"text"`
	Model     string `json:"model"`
	LatencyMs int64  `json:"latencyMs"`
	Skill     string `json:"skill"`
}

// POST /api/skills/{sid}/run
func (s *Server) runSkill(w http.ResponseWriter, r *http.Request) {
	sk, err := s.skills.Get(r.PathValue("sid"))
	if err != nil {
		writeSkillError(w, err)
		return
	}

	var in skillRunInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	input := strings.TrimSpace(in.Input)
	if input == "" {
		writeError(w, http.StatusBadRequest, "待处理的文本为空")
		return
	}

	cfg, err := s.llm.Active()
	if errors.Is(err, store.ErrLlmNotFound) {
		writeError(w, http.StatusBadRequest, "还没有生效的模型配置，先到「大模型」里接入并启用一个")
		return
	}
	if err != nil {
		logServerError("读取生效模型配置", err)
		writeError(w, http.StatusInternalServerError, "读取模型配置失败")
		return
	}
	if sk.Body == "" {
		writeError(w, http.StatusBadRequest, "这个技能没有正文，无法作为提示词使用")
		return
	}

	messages := []chatMessage{
		{Role: "system", Content: sk.Body},
		{Role: "user", Content: input},
	}
	maxTokens := cfg.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}

	start := time.Now()
	text, err := chatComplete(chatEndpoint(cfg.BaseURL), cfg.Key, cfg.Model, messages, cfg.Temperature, maxTokens, 120*time.Second)
	if err != nil {
		// 上游原话直接回传：翻译失败时用户要知道是 key 错了还是模型不支持。
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, skillRunResult{
		Text:      text,
		Model:     cfg.Model,
		LatencyMs: time.Since(start).Milliseconds(),
		Skill:     sk.ID,
	})
}

func writeSkillError(w http.ResponseWriter, err error) {
	if errors.Is(err, skill.ErrNotFound) {
		writeError(w, http.StatusNotFound, "技能不存在")
		return
	}
	logServerError("读取技能", err)
	writeError(w, http.StatusInternalServerError, "读取技能失败")
}
