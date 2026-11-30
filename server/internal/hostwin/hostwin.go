// Package hostwin 处理「后端在 WSL、目标进程在 Windows」这一侧的杂活：
// 定位 Windows 自带的命令行工具、把 Windows 路径翻译成 /mnt/*、读取 Windows 的内存与显存。
//
// 为什么需要这一层：ComfyUI 装在 Windows 上，Go 后端跑在 WSL 里，
// 两边靠 WSL interop（在 WSL 里直接执行 Windows 的 .exe）打通。
// 不用 WMI / Win32 API，也不往仓库里塞 Windows 专用二进制 ——
// 只用系统自带的 cmd / netstat / tasklist / taskkill / powershell。
//
// 非 WSL 环境（纯 Linux、macOS）一律返回 Supported=false + 原因，
// 让前端把入口标成不可用，而不是抛一句「进程启动失败」误导人。
package hostwin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Env 描述这台机器能不能做 Windows 侧操作。
type Env struct {
	Supported  bool   `json:"supported"`
	Reason     string `json:"reason,omitempty"`
	WindowsDir string `json:"windowsDir,omitempty"` // 形如 /mnt/c/Windows
}

var (
	detectOnce sync.Once
	detected   Env
)

// Detect 探测一次并缓存：interop 通不通不会在进程生命周期里变。
func Detect() Env {
	detectOnce.Do(func() { detected = detect() })
	return detected
}

func detect() Env {
	if runtime.GOOS != "linux" {
		return Env{Reason: "后端不在 Linux/WSL 上运行，无法控制 Windows 进程"}
	}
	ver, err := os.ReadFile("/proc/version")
	if err != nil || !strings.Contains(strings.ToLower(string(ver)), "microsoft") {
		return Env{Reason: "当前不是 WSL 环境，找不到 Windows 侧的命令行工具"}
	}
	root := findWindowsRoot()
	if root == "" {
		return Env{Reason: "没找到 /mnt/<盘符>/Windows/System32/cmd.exe，Windows 盘可能没有挂载"}
	}
	// 文件存在不等于能执行：wsl.conf 里可能关掉了 interop。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := runWinAt(ctx, root, "cmd.exe", "/c", "exit", "0"); err != nil {
		return Env{Reason: "WSL 与 Windows 的互通（interop）不可用：" + firstLine(err.Error())}
	}
	return Env{Supported: true, WindowsDir: root}
}

// findWindowsRoot 找 Windows 目录。AIVIDEOJ_WIN_ROOT 可覆盖（多系统盘 / 非 /mnt 挂载）。
func findWindowsRoot() string {
	if p := strings.TrimSpace(os.Getenv("AIVIDEOJ_WIN_ROOT")); p != "" {
		return strings.TrimRight(p, "/")
	}
	for _, letter := range "cdefghijklmnopqrstuvwxyz" {
		root := "/mnt/" + string(letter) + "/Windows"
		if fileExists(filepath.Join(root, "System32", "cmd.exe")) {
			return root
		}
	}
	return ""
}

// Bin 返回 Windows 自带工具在 WSL 侧的绝对路径。找不到就退回裸命令名（靠 PATH）。
func Bin(name string) string {
	env := Detect()
	if !env.Supported {
		return name
	}
	var p string
	if strings.EqualFold(name, "powershell.exe") {
		p = filepath.Join(env.WindowsDir, "System32", "WindowsPowerShell", "v1.0", name)
	} else {
		p = filepath.Join(env.WindowsDir, "System32", name)
	}
	if fileExists(p) {
		return p
	}
	return name
}

// runWinAt 执行一个 Windows 工具，cwd 固定在 Windows 目录 ——
// 否则 interop 会把 \\wsl.localhost\... 当 cwd 传过去，某些工具会报 UNC 路径警告。
func runWinAt(ctx context.Context, dir, name string, args ...string) error {
	_, err := outputWin(ctx, dir, name, args...)
	return err
}

func outputWin(ctx context.Context, dir, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return "", err
		}
		return msg, fmt.Errorf("%w: %s", err, firstLine(msg))
	}
	return string(out), nil
}

// ExecWin 在 Windows 侧跑一个自带工具，返回标准输出。dir 为空时用 Windows 目录。
func ExecWin(ctx context.Context, bin string, args ...string) (string, error) {
	env := Detect()
	if !env.Supported {
		return "", fmt.Errorf("%s", env.Reason)
	}
	return outputWin(ctx, env.WindowsDir, bin, args...)
}

var winDriveRe = regexp.MustCompile(`^([A-Za-z]):[\\/](.*)$`)

// WinPathToWSL 把 D:\ComfyUI\main.py 翻译成 /mnt/d/ComfyUI/main.py。
// 已经是 Linux 路径（/mnt/... 或相对路径）就原样返回。
func WinPathToWSL(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("路径为空")
	}
	if strings.HasPrefix(p, "/") {
		return p, nil
	}
	m := winDriveRe.FindStringSubmatch(p)
	if m == nil {
		// 不带盘符的 Windows 相对路径（如 ComfyUI\main.py）没法定，直接拒。
		return "", fmt.Errorf("请填 Windows 绝对路径（形如 D:\\ComfyUI），收到：%s", p)
	}
	drive := strings.ToLower(m[1])
	rest := strings.ReplaceAll(m[2], `\`, "/")
	out := "/mnt/" + drive + "/" + strings.TrimPrefix(rest, "/")
	if _, err := os.Stat(filepath.Dir(out)); err != nil {
		return "", fmt.Errorf("路径不可访问（盘符没挂载？）：%s", out)
	}
	return out, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}
