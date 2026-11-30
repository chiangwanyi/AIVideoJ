// Package comfy 是本地 ComfyUI 的 HTTP 客户端与出图任务封装。
//
// 进程启停、内存监控在 hostwin 包里；这里只关心「把工作流丢进去、把图取回来」。
// 后端在 WSL、ComfyUI 在 Windows，所以 base URL 要按顺序探测：
// 先试 127.0.0.1（同机/镜像网络），再试默认网关（WSL2 NAT 下的 Windows 宿主机）。
package comfy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ImageRef 是 /history 输出里的一张图，三件套正好是 /view 的查询参数。
type ImageRef struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
	Metadata  struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"metadata"`
}

// Status 是一次 prompt 的执行状态，已经把 ComfyUI 的 queue / history 揉成人话。
type Status struct {
	State    string // queued / running / done / failed / unknown
	Position int    // queued 时前面还有几个
	Error    string
	Images   []ImageRef
}

// Client 只持有 HTTP 连接池和 base 缓存，不关心业务。
type Client struct {
	HTTP *http.Client

	mu      sync.Mutex
	base    string
	baseAt  time.Time
	baseErr string
}

func NewClient() *Client {
	return &Client{
		HTTP: &http.Client{Timeout: 20 * time.Second},
	}
}

// Base 返回可用的 ComfyUI 地址。成功缓存 30s，失败缓存 3s ——
// 失败缓存太长会让「刚点完启动」的那次请求一直看到旧错。
func (c *Client) Base(ctx context.Context, port int) (string, error) {
	if v := strings.TrimSpace(os.Getenv("AIVIDEOJ_COMFY_URL")); v != "" {
		return strings.TrimRight(v, "/"), nil
	}

	c.mu.Lock()
	ttl := 30 * time.Second
	if c.base == "" {
		ttl = 3 * time.Second
	}
	if c.base != "" && time.Since(c.baseAt) < ttl {
		base := c.base
		c.mu.Unlock()
		return base, nil
	}
	c.mu.Unlock()

	var lastErr error
	for _, cand := range candidates(port) {
		if err := probe(ctx, cand); err != nil {
			lastErr = err
			continue
		}
		c.mu.Lock()
		c.base, c.baseAt = cand, time.Now()
		c.mu.Unlock()
		return cand, nil
	}

	msg := "连不上 ComfyUI"
	if lastErr != nil {
		msg = fmt.Sprintf("连不上 ComfyUI：%v", lastErr)
	}
	c.mu.Lock()
	c.base, c.baseAt, c.baseErr = "", time.Now(), msg
	c.mu.Unlock()
	return "", fmt.Errorf("%s", msg)
}

// Forget 清掉 base 缓存，配置里换了端口后立刻重新探测。
func (c *Client) Forget() {
	c.mu.Lock()
	c.base = ""
	c.mu.Unlock()
}

func candidates(port int) []string {
	if port <= 0 {
		port = 8188
	}
	out := []string{fmt.Sprintf("http://127.0.0.1:%d", port)}
	if gw := defaultGateway(); gw != "" {
		out = append(out, fmt.Sprintf("http://%s:%d", gw, port))
	}
	return out
}

func probe(ctx context.Context, base string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/system_stats", nil)
	if err != nil {
		return err
	}
	cl := &http.Client{Timeout: 3 * time.Second}
	res, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s 返回 %d", base, res.StatusCode)
	}
	return nil
}

// defaultGateway 读 /proc/net/route 取默认网关。WSL2 NAT 模式下它就是 Windows 宿主机。
// 非 Linux（比如直接在 Windows 上跑后端）返回空，只留 127.0.0.1 一个候选。
func defaultGateway() string {
	data, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		n, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil {
			continue
		}
		// 小端序：0x0101A8C0 → 192.168.1.1
		return net.IPv4(byte(n), byte(n>>8), byte(n>>16), byte(n>>24)).String()
	}
	return ""
}

/* ---------- /prompt ---------- */

type promptResponse struct {
	PromptID   string          `json:"prompt_id"`
	Number     int             `json:"number"`
	NodeErrors json.RawMessage `json:"node_errors"`
	Error      json.RawMessage `json:"error"`
}

// Submit 把 API 格式的工作流排进队列，返回 ComfyUI 的 prompt_id。
func (c *Client) Submit(ctx context.Context, port int, graph map[string]any, clientID string) (string, error) {
	base, err := c.Base(ctx, port)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(map[string]any{"prompt": graph, "client_id": clientID})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/prompt", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("提交到 ComfyUI 失败：%w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	var out promptResponse
	_ = json.Unmarshal(raw, &out)
	if res.StatusCode != http.StatusOK || out.PromptID == "" {
		return "", fmt.Errorf("ComfyUI 拒绝了这次请求：%s", summarizeRejection(out, raw))
	}
	return out.PromptID, nil
}

// summarizeRejection 把 ComfyUI 的校验错误压成一句人话：
// error.message 是总述，node_errors 里的具体字段才是用户要改的东西。
func summarizeRejection(out promptResponse, raw []byte) string {
	var parts []string
	var e struct {
		Message string `json:"message"`
		Details string `json:"details"`
	}
	if json.Unmarshal(out.Error, &e) == nil && (e.Message != "" || e.Details != "") {
		parts = append(parts, strings.TrimSpace(e.Message+" "+e.Details))
	}
	var nodes map[string]struct {
		Errors []struct {
			Message string `json:"message"`
			Details string `json:"details"`
		} `json:"errors"`
	}
	if json.Unmarshal(out.NodeErrors, &nodes) == nil {
		for id, n := range nodes {
			for _, er := range n.Errors {
				parts = append(parts, fmt.Sprintf("节点 %s：%s %s", id, er.Message, er.Details))
			}
		}
	}
	if len(parts) == 0 {
		s := strings.TrimSpace(string(raw))
		if len(s) > 400 {
			s = s[:400]
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "；")
}

/* ---------- /queue + /history ---------- */

type queueResponse struct {
	Running [][]json.RawMessage `json:"queue_running"`
	Pending [][]json.RawMessage `json:"queue_pending"`
}

type historyResponse map[string]struct {
	Status struct {
		StatusStr string            `json:"status_str"`
		Completed bool              `json:"completed"`
		Messages  []json.RawMessage `json:"messages"`
	} `json:"status"`
	Outputs map[string]struct {
		Images []ImageRef `json:"images"`
	} `json:"outputs"`
}

// Status 查一次执行状态。先看 history（完成/失败都在里面），再看 queue（排队位置）。
func (c *Client) Status(ctx context.Context, port int, promptID string) (Status, error) {
	base, err := c.Base(ctx, port)
	if err != nil {
		return Status{}, err
	}

	var hist historyResponse
	if err := c.getJSON(ctx, base+"/history/"+promptID, &hist); err != nil {
		return Status{}, err
	}
	if entry, ok := hist[promptID]; ok {
		if entry.Status.StatusStr == "error" || !entry.Status.Completed {
			return Status{State: "failed", Error: historyError(entry.Status.Messages)}, nil
		}
		var imgs []ImageRef
		for _, o := range entry.Outputs {
			imgs = append(imgs, o.Images...)
		}
		return Status{State: "done", Images: imgs}, nil
	}

	var q queueResponse
	if err := c.getJSON(ctx, base+"/queue", &q); err != nil {
		return Status{}, err
	}
	for _, item := range q.Running {
		if len(item) > 1 && rawString(item[1]) == promptID {
			return Status{State: "running"}, nil
		}
	}
	for i, item := range q.Pending {
		if len(item) > 1 && rawString(item[1]) == promptID {
			return Status{State: "queued", Position: i + 1}, nil
		}
	}
	// 既不在队列也不在 history：多半是 ComfyUI 重启过，历史被清了
	return Status{State: "unknown"}, nil
}

func rawString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}

func historyError(msgs []json.RawMessage) string {
	for _, m := range msgs {
		var pair []json.RawMessage
		if json.Unmarshal(m, &pair) != nil || len(pair) != 2 || rawString(pair[0]) != "execution_error" {
			continue
		}
		var detail struct {
			NodeType         string `json:"node_type"`
			ExceptionMessage string `json:"exception_message"`
		}
		if json.Unmarshal(pair[1], &detail) == nil {
			msg := strings.TrimSpace(detail.ExceptionMessage)
			if msg != "" {
				if detail.NodeType != "" {
					return detail.NodeType + "：" + msg
				}
				return msg
			}
		}
	}
	return "ComfyUI 执行失败，没有留下具体原因"
}

/* ---------- /view ---------- */

// Download 按 /history 给的引用取原始图片字节。
func (c *Client) Download(ctx context.Context, port int, ref ImageRef) ([]byte, error) {
	base, err := c.Base(ctx, port)
	if err != nil {
		return nil, err
	}
	q := fmt.Sprintf("/view?filename=%s&subfolder=%s&type=%s",
		url.QueryEscape(ref.Filename), url.QueryEscape(ref.Subfolder), url.QueryEscape(ref.Type))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+q, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("取图失败：%w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("取图失败：ComfyUI 返回 %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 64<<20))
}

/* ---------- /object_info ---------- */

// AspectOptions 从节点定义里读画幅下拉项，保证前端和 ComfyUI 里的选项永远一致。
func (c *Client) AspectOptions(ctx context.Context, port int) ([]string, error) {
	base, err := c.Base(ctx, port)
	if err != nil {
		return nil, err
	}
	var oi map[string]struct {
		Input struct {
			Required map[string]json.RawMessage `json:"required"`
		} `json:"input"`
	}
	if err := c.getJSON(ctx, base+"/object_info/ResolutionSelector", &oi); err != nil {
		return nil, err
	}
	raw, ok := oi["ResolutionSelector"].Input.Required["aspect_ratio"]
	if !ok {
		return nil, fmt.Errorf("ResolutionSelector 没有 aspect_ratio 输入")
	}
	var spec []json.RawMessage
	if json.Unmarshal(raw, &spec) != nil || len(spec) < 2 {
		return nil, fmt.Errorf("aspect_ratio 定义格式不认识")
	}
	var cfg struct {
		Options []string `json:"options"`
	}
	if json.Unmarshal(spec[1], &cfg) != nil || len(cfg.Options) == 0 {
		return nil, fmt.Errorf("aspect_ratio 没有可选项")
	}
	return cfg.Options, nil
}

func (c *Client) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("请求 ComfyUI 失败：%w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("ComfyUI 返回 %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(v)
}
