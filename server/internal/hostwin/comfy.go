package hostwin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 本地 Windows ComfyUI 的进程管理。
//
// 做法刻意保持无状态：不记"我启动的 PID"，而是一律以「端口 8188 上谁在监听」
// 作为运行事实。理由有两条：
//   1. 后端进程重启后依然能认出上一次拉起的 ComfyUI，不会变成没人管的孤儿；
//   2. 用户自己手动启动的 ComfyUI 同样能被接管（停止/重启照样有效）。
//
// 启动用 exec 直接跑 Windows 上的 python.exe（WSL interop），输出收进环形日志；
// 停止用 taskkill /T /F 连子进程一起收掉 —— ComfyUI 在 Windows 上没有优雅退出的钩子，
// 发信号等于白等。

// Config 是一次启动所需的最小信息。路径是 Windows 路径（D:\ComfyUI\...）。
type Config struct {
	PythonExe string
	Dir       string
	MainPy    string
	Args      string
	Port      int
}

type Status struct {
	Supported  bool   `json:"supported"`
	Reason     string `json:"reason,omitempty"`
	Configured bool   `json:"configured"`
	Port       int    `json:"port"`
	Running    bool   `json:"running"`
	PID        int    `json:"pid,omitempty"`
	Process    string `json:"process,omitempty"`
	LogTail    string `json:"logTail,omitempty"`
	LastError  string `json:"lastError,omitempty"`
}

func (c Config) port() int {
	if c.Port > 0 {
		return c.Port
	}
	return 8188
}

func (c Config) configured() bool {
	return strings.TrimSpace(c.PythonExe) != "" && strings.TrimSpace(c.Dir) != ""
}

// Manager 持有启动日志、串行化启动/停止，并缓存状态查询结果。
//
// 日志落在 logDir 下的文件里（而不是内存环形缓冲），child 的 stdout 直接指向这个文件。
// 这么做的关键原因：管道是挂在后端进程上的，后端一退出（改代码重启 dev 很常见），
// 管道就断了，ComfyUI 下一次 print 会撞上 BrokenPipe —— 轻则丢日志，重则把进程带走。
// 换成真实文件后，后端怎么重启都不影响已经在跑的 ComfyUI。
type Manager struct {
	startMu sync.Mutex // 启动/停止互斥，别让两次点击同时拉两个 ComfyUI
	logDir  string

	statusMu   sync.Mutex
	cached     Status
	cachedAt   time.Time
	cachedPort int
	lastErr    string
}

// NewManager logDir 为空表示不落盘（测试场景），日志只保留最近一次的状态文本。
func NewManager(logDir string) *Manager {
	return &Manager{logDir: logDir}
}

const statusTTL = 1500 * time.Millisecond

// Status 查一次运行状态（1.5s 内复用上次结果：netstat + tasklist 两个 Windows 进程不便宜）。
func (m *Manager) Status(ctx context.Context, cfg Config) Status {
	m.statusMu.Lock()
	if !m.cachedAt.IsZero() && time.Since(m.cachedAt) < statusTTL && m.cachedPort == cfg.port() {
		st := m.cached
		st.LogTail = m.logTail()
		st.LastError = m.lastErr
		m.statusMu.Unlock()
		return st
	}
	m.statusMu.Unlock()

	st := m.probe(ctx, cfg)

	m.statusMu.Lock()
	m.cached, m.cachedAt, m.cachedPort = st, time.Now(), cfg.port()
	m.statusMu.Unlock()

	st.LogTail = m.logTail()
	st.LastError = m.lastErr
	return st
}

func (m *Manager) probe(ctx context.Context, cfg Config) Status {
	port := cfg.port()
	st := Status{Port: port, Configured: cfg.configured()}

	env := Detect()
	st.Supported = env.Supported
	if !env.Supported {
		st.Reason = env.Reason
		return st
	}

	probeCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	pid, err := listeningPID(probeCtx, port)
	if err != nil {
		st.Reason = err.Error()
		return st
	}
	if pid > 0 {
		st.Running = true
		st.PID = pid
		st.Process = processName(probeCtx, pid)
	}
	return st
}

// invalidate 让下一次 Status 真正去查，而不是拿缓存糊弄。
func (m *Manager) invalidate() {
	m.statusMu.Lock()
	m.cachedAt = time.Time{}
	m.statusMu.Unlock()
}

// Start 拉起 ComfyUI 并等到端口真正在监听。返回时的 Status 一定是刷新过的。
func (m *Manager) Start(ctx context.Context, cfg Config) (Status, error) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.invalidate()

	env := Detect()
	st := Status{Port: cfg.port(), Supported: env.Supported, Reason: env.Reason, Configured: cfg.configured()}
	if !env.Supported {
		return st, fmt.Errorf("%s", env.Reason)
	}
	if !cfg.configured() {
		return st, errors.New("还没配置解释器路径和 ComfyUI 目录")
	}

	// 已经在跑就直接返回，别起第二份（ComfyUI 抢不到端口会直接退出，日志里一堆噪音）。
	if pid, _ := listeningPID(ctx, cfg.port()); pid > 0 {
		return m.Status(ctx, cfg), nil
	}

	pyWSL, err := WinPathToWSL(cfg.PythonExe)
	if err != nil {
		return st, fmt.Errorf("解释器路径无效: %w", err)
	}
	dirWSL, err := WinPathToWSL(cfg.Dir)
	if err != nil {
		return st, fmt.Errorf("ComfyUI 目录无效: %w", err)
	}
	mainPy := strings.TrimSpace(cfg.MainPy)
	if mainPy == "" {
		mainPy = "main.py"
	}
	// 用户习惯把这里写成 Windows 风格（sub\python.exe），统一成 / 再拼路径。
	mainPy = strings.ReplaceAll(mainPy, `\`, "/")
	if !fileExists(filepath.Join(dirWSL, mainPy)) {
		return st, fmt.Errorf("在 %s 下找不到 %s", cfg.Dir, mainPy)
	}

	args := buildArgs(pyWSL, mainPy, cfg.Args)
	m.logPrintf("[aivideoj] %s 启动：%s %s（cwd=%s）",
		time.Now().Format("15:04:05"), cfg.PythonExe, strings.Join(args, " "), cfg.Dir)

	logf, closeLog := m.openLog()
	if closeLog != nil {
		defer closeLog()
	}

	cmd := exec.CommandContext(context.WithoutCancel(ctx), pyWSL, args...)
	cmd.Dir = dirWSL
	// stdout/stderr 直接落到日志文件：后端进程退出时文件句柄仍然有效，
	// 不会像管道那样把 BrokenPipe 甩给还在跑的 ComfyUI。
	if logf != nil {
		cmd.Stdout = logf
		cmd.Stderr = logf
	}
	// 注意：这里不能用 cmd.Env 设 PYTHONUNBUFFERED / PYTHONIOENCODING。
	// 进程经 WSL interop 拉起，Linux 侧环境变量不会传给 Windows 侧进程（实测
	// 自定义变量一律为 None），这两个变量等于没设。缓冲和编码一律改由命令行
	// 参数 -u / -X utf8 解决，见 buildArgs。
	cmd.Env = os.Environ()

	if err := cmd.Start(); err != nil {
		msg := "无法启动 Windows 进程（interop 不通或路径写错）：" + firstLine(err.Error())
		m.setErr(msg)
		return st, errors.New(msg)
	}

	exited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if err != nil {
			m.logPrintf("[aivideoj] 进程退出：%v", err)
		} else {
			m.logPrintf("[aivideoj] 进程退出：code=0")
		}
		exited <- err
	}()

	// 等到端口在监听才算启动成功。冷启动要加载一堆自定义节点，这台的实测冷启动 71s（含模型扫描），给到 180s 留余量。
	deadline := time.Now().Add(180 * time.Second)
	for {
		select {
		case err := <-exited:
			msg := "ComfyUI 启动即退出"
			if err != nil {
				msg += "：" + firstLine(err.Error())
			}
			m.setErr(msg)
			return st, errors.New(msg + "，看日志末尾找原因")
		case <-ctx.Done():
			m.setErr("启动超时")
			return st, errors.New("等待启动超时（180s 内端口没有监听）")
		case <-time.After(400 * time.Millisecond):
			if pid, _ := listeningPID(ctx, cfg.port()); pid > 0 {
				m.logPrintf("[aivideoj] 端口 %d 已监听（PID %d），启动完成", cfg.port(), pid)
				m.setErr("")
				return m.Status(ctx, cfg), nil
			}
			if time.Now().After(deadline) {
				m.setErr("启动超时")
				return st, errors.New("等待启动超时（180s 内端口没有监听）")
			}
		}
	}
}

// Stop 按端口找到进程树一起杀掉，并等端口释放。
func (m *Manager) Stop(ctx context.Context, cfg Config) (Status, error) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.invalidate()

	env := Detect()
	st := Status{Port: cfg.port(), Supported: env.Supported, Reason: env.Reason, Configured: cfg.configured()}
	if !env.Supported {
		return st, fmt.Errorf("%s", env.Reason)
	}

	port := cfg.port()
	pid, err := listeningPID(ctx, port)
	if err != nil {
		return st, err
	}
	if pid == 0 {
		return m.Status(ctx, cfg), nil // 本来就没跑，当作成功
	}

	m.logPrintf("[aivideoj] %s 停止：taskkill /PID %d /T /F", time.Now().Format("15:04:05"), pid)
	if _, err := ExecWin(ctx, Bin("taskkill.exe"), "/PID", strconv.Itoa(pid), "/T", "/F"); err != nil {
		msg := "结束进程失败：" + firstLine(err.Error())
		m.setErr(msg)
		return st, errors.New(msg)
	}

	// 等端口真正释放，不然紧接着的重启会看到"还在运行"。
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if p, _ := listeningPID(ctx, port); p == 0 {
			m.invalidate()
			return m.Status(ctx, cfg), nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	msg := "进程已发出结束指令，但端口 15s 内仍被占用"
	m.setErr(msg)
	return m.Status(ctx, cfg), errors.New(msg)
}

// Restart 先停后起。没在跑时等同于启动。
func (m *Manager) Restart(ctx context.Context, cfg Config) (Status, error) {
	if _, err := m.Stop(ctx, cfg); err != nil {
		return m.Status(ctx, cfg), err
	}
	return m.Start(ctx, cfg)
}

func (m *Manager) setErr(msg string) {
	m.statusMu.Lock()
	m.lastErr = msg
	m.statusMu.Unlock()
}

// buildArgs 拼 python 的命令行。
// 便携版解释器（.../python_embeded/python.exe）必须带 -s，否则会把用户 site-packages
// 混进来，ComfyUI 的依赖就乱了。
//
// -u：进程 stdout 被重定向到日志文件，不加会块缓冲，启动进度要等很久才落盘。
// -X utf8：Windows 中文环境下 python 的 stdio 默认是 GBK，自定义节点（如
// ComfyUI_LayerStyle）的提示里带 emoji 就会抛 UnicodeEncodeError，从 logging
// 的异常处理里二次抛出，直接把启动流程打断（exit 1）。环境变量跨 interop 传不
// 过去，只有命令行参数可靠，所以这里强制 UTF-8 模式。
func buildArgs(pyWSL, mainPy, extra string) []string {
	args := make([]string, 0, 8)
	args = append(args, "-u", "-X", "utf8")
	if strings.Contains(strings.ToLower(pyWSL), "python_embeded") {
		args = append(args, "-s")
	}
	args = append(args, mainPy)
	for _, a := range strings.Fields(extra) {
		args = append(args, a)
	}
	return args
}

// listeningPID 从 Windows 的 netstat 里挑出监听指定端口的进程号。
func listeningPID(ctx context.Context, port int) (int, error) {
	out, err := ExecWin(ctx, Bin("netstat.exe"), "-ano", "-p", "TCP")
	if err != nil {
		return 0, fmt.Errorf("netstat 执行失败: %w", err)
	}
	return parseListening(out, port), nil
}

// parseListening 从 netstat -ano 的输出里挑出监听指定端口的 PID。
// 注意不能只做 strings.Contains(port)：18188 里也含 8188，必须按 ":<port>" 后缀精确匹配。
func parseListening(out string, port int) int {
	suffix := ":" + strconv.Itoa(port)
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.EqualFold(f[0], "TCP") {
			continue
		}
		if !strings.HasSuffix(f[1], suffix) || !strings.EqualFold(f[3], "LISTENING") {
			continue
		}
		if pid, err := strconv.Atoi(f[4]); err == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

// processName 取进程名（tasklist 一行 CSV）。取不到就返回空，不影响主流程。
func processName(ctx context.Context, pid int) string {
	out, err := ExecWin(ctx, Bin("tasklist.exe"),
		"/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH")
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(out)
	if line == "" || strings.HasPrefix(line, "INFO:") {
		return ""
	}
	f := strings.Split(line, ",")
	if len(f) == 0 {
		return ""
	}
	return strings.Trim(f[0], `"`)
}

// 日志文件位置：<logDir>/comfyui.log。logDir 为空时不落盘。
func (m *Manager) logFilePath() string {
	if m.logDir == "" {
		return ""
	}
	return filepath.Join(m.logDir, "comfyui.log")
}

// openLog 打开（必要时创建）日志文件。超过 2MB 先清空 —— 这是给人看的尾巴，不是审计日志。
// 返回 nil 表示不落盘（没配 logDir 或目录建不出来），调用方照常跑。
func (m *Manager) openLog() (*os.File, func()) {
	p := m.logFilePath()
	if p == "" {
		return nil, nil
	}
	if err := os.MkdirAll(m.logDir, 0o755); err != nil {
		return nil, nil
	}
	if st, err := os.Stat(p); err == nil && st.Size() > 2<<20 {
		_ = os.Truncate(p, 0)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil
	}
	return f, func() { f.Close() }
}

func (m *Manager) logPrintf(format string, args ...any) {
	f, closeFn := m.openLog()
	if f == nil {
		return
	}
	defer closeFn()
	fmt.Fprintf(f, format+"\n", args...)
}

// ansiCSI 匹配 \x1b[32m 这类 CSI 转义（颜色、光标）。ComfyUI 把颜色码原样写进
// 日志文件，前端面板不认，直接剥掉给人看干净的文本。
var ansiCSI = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

// logTail 读日志末尾 16KB。写入点正好落在行中间时丢掉那半行，
// 否则日志开头会是一句残缺的 traceback 尾巴（也可能切断 UTF-8 多字节）。
func (m *Manager) logTail() string {
	p := m.logFilePath()
	if p == "" {
		return ""
	}
	const limit = 16 << 10
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	off := st.Size() - limit
	if off < 0 {
		off = 0
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return ""
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	b = ansiCSI.ReplaceAll(b, nil)
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if off > 0 {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	return string(b)
}
