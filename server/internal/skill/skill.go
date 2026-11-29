// Package skill 扫描技能目录，把每个 SKILL.md 解析成「名称 + 触发说明 + 正文」。
//
// 技能不是插件，没有运行时：正文就是给大模型的系统提示词，调用时原样塞进
// chat/completions 的 system 消息。所以这里只做两件事 —— 读文件、拆 frontmatter。
//
// 目录约定：仓库根的 skills/<id>/SKILL.md。id 必须与目录名一致，
// 因为接口用 id 定位技能，允许任意路径拼进来等于开门。
package skill

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Skill 是一个可被调用的技能。Body 不进列表响应，只在详情里返回。
type Skill struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Path        string    `json:"path"`
	Size        int64     `json:"size"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Body        string    `json:"body,omitempty"`
}

var ErrNotFound = errors.New("技能不存在")

// idPattern 限制 id 只能由字母数字和 - _ 组成，挡住 ../ 之类的路径穿越。
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Registry 绑定一个技能根目录。目录不存在不算错误：空列表即可，
// 前端会提示「没扫描到技能」，比 500 好排查。
type Registry struct {
	dir string
}

// NewRegistry 从候选目录里取第一个存在的。传空表示没有技能目录。
func NewRegistry(dirs []string) *Registry {
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			// 存绝对路径：设置页要把它显示出来，相对路径没法判断扫的是哪一份。
			if abs, err := filepath.Abs(d); err == nil {
				d = abs
			}
			return &Registry{dir: d}
		}
	}
	return &Registry{}
}

// Dir 返回实际使用的技能目录，空字符串表示没找到。
func (r *Registry) Dir() string { return r.dir }

// List 扫描所有技能，按 name 排序。单个技能解析失败只跳过它，不影响其它技能。
func (r *Registry) List() ([]Skill, error) {
	if r.dir == "" {
		return []Skill{}, nil
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, fmt.Errorf("读取技能目录: %w", err)
	}
	out := make([]Skill, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || !idPattern.MatchString(e.Name()) {
			continue
		}
		s, err := r.Get(e.Name())
		if err != nil {
			continue
		}
		s.Body = ""
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get 读取单个技能，Body 是去掉 frontmatter 后的正文。
func (r *Registry) Get(id string) (Skill, error) {
	if r.dir == "" || !idPattern.MatchString(id) {
		return Skill{}, ErrNotFound
	}
	path := filepath.Join(r.dir, id, "SKILL.md")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return Skill{}, ErrNotFound
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, fmt.Errorf("读取技能文件: %w", err)
	}

	meta, body := splitFrontmatter(string(raw))
	s := Skill{
		ID:          id,
		Name:        meta["name"],
		Title:       meta["title"],
		Description: meta["description"],
		Tags:        splitTags(meta["tags"]),
		Path:        path,
		Size:        info.Size(),
		UpdatedAt:   info.ModTime(),
		Body:        strings.TrimSpace(body),
	}
	if s.Name == "" {
		s.Name = id
	}
	if s.Title == "" {
		s.Title = s.Name
	}
	return s, nil
}

// splitFrontmatter 只认最简单的 YAML 子集：`---` 包起来的 `key: value` 行。
// 引号包裹的值会去掉引号；数组用 `[a, b]` 或逗号分隔都能吃。
func splitFrontmatter(src string) (map[string]string, string) {
	meta := map[string]string{}
	src = strings.TrimPrefix(src, "\ufeff")
	lines := strings.Split(src, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return meta, src
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return meta, src
	}
	for _, line := range lines[1:end] {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		meta[strings.TrimSpace(key)] = trimValue(val)
	}
	return meta, strings.Join(lines[end+1:], "\n")
}

func trimValue(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
	}
	return v
}

func splitTags(v string) []string {
	v = strings.Trim(v, "[]")
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
