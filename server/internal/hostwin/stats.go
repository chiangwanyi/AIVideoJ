package hostwin

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 资源监控：Windows 物理内存 + 显卡显存。
//
// 内存只能从 Windows 侧取 —— WSL 里的 /proc/meminfo 是那台虚拟机的，
// 跟任务管理器里的数完全不是一回事。走系统自带的 PowerShell 查一次
// Win32_OperatingSystem，约 0.3~1s。前端 2~3s 轮一次，所以这里按 2s 缓存，
// 避免多个标签页各点一次就反复起进程。

type Memory struct {
	TotalMB int64   `json:"totalMB"`
	UsedMB  int64   `json:"usedMB"`
	FreeMB  int64   `json:"freeMB"`
	Percent float64 `json:"percent"`
}

type GPU struct {
	Index       int     `json:"index"`
	Name        string  `json:"name"`
	TotalMB     int64   `json:"totalMB"`
	UsedMB      int64   `json:"usedMB"`
	FreeMB      int64   `json:"freeMB"`
	Percent     float64 `json:"percent"`
	UtilPercent int     `json:"utilPercent"`
	TempC       int     `json:"tempC"`
}

type Stats struct {
	Supported bool    `json:"supported"`
	Reason    string  `json:"reason,omitempty"`
	Memory    *Memory `json:"memory"`
	GPUs      []GPU   `json:"gpus"`
	// 单项失败不影响整体：内存取不到时显存照样给，反之亦然。
	MemoryError string    `json:"memoryError,omitempty"`
	GPUError    string    `json:"gpuError,omitempty"`
	At          time.Time `json:"at"`
}

const statsTTL = 2 * time.Second

var (
	statsMu   sync.Mutex
	statsVal  Stats
	statsAt   time.Time
	statsBusy bool
)

// StatsSnapshot 带缓存地取一次资源占用。缓存过期才真正去问 Windows。
func StatsSnapshot(ctx context.Context) Stats {
	statsMu.Lock()
	if !statsAt.IsZero() && time.Since(statsAt) < statsTTL {
		v := statsVal
		statsMu.Unlock()
		return v
	}
	if statsBusy {
		// 有别的请求在采，先把上一次的快照给它，别让前端一起等 PowerShell。
		v := statsVal
		statsMu.Unlock()
		return v
	}
	statsBusy = true
	statsMu.Unlock()

	out := collect(ctx)

	statsMu.Lock()
	statsVal, statsAt, statsBusy = out, time.Now(), false
	statsMu.Unlock()
	return out
}

func collect(ctx context.Context) Stats {
	env := Detect()
	if !env.Supported {
		return Stats{Supported: false, Reason: env.Reason, At: time.Now()}
	}
	out := Stats{Supported: true, At: time.Now()}

	memCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	mem, err := windowsMemory(memCtx)
	cancel()
	if err != nil {
		out.MemoryError = err.Error()
	} else {
		out.Memory = &mem
	}

	gpuCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	gpus, err := gpuStats(gpuCtx)
	cancel()
	if err != nil {
		out.GPUError = err.Error()
	} else {
		out.GPUs = gpus
	}
	return out
}

// windowsMemory 查 Windows 物理内存。PowerShell 的 -Command 里只用单引号，
// 免得经过 WSL interop 转成 Windows 命令行时被引号规则吃掉。
func windowsMemory(ctx context.Context) (Memory, error) {
	const script = `$os=Get-CimInstance Win32_OperatingSystem;'{0} {1}' -f $os.TotalVisibleMemorySize,$os.FreePhysicalMemory`
	out, err := ExecWin(ctx,
		Bin("powershell.exe"),
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", script,
	)
	if err != nil {
		return Memory{}, fmt.Errorf("读取 Windows 内存失败: %w", err)
	}

	fields := strings.Fields(out)
	if len(fields) < 2 {
		return Memory{}, fmt.Errorf("Windows 内存输出无法解析: %s", firstLine(out))
	}
	totalKB, err1 := strconv.ParseInt(fields[0], 10, 64)
	freeKB, err2 := strconv.ParseInt(fields[1], 10, 64)
	if err1 != nil || err2 != nil || totalKB <= 0 {
		return Memory{}, fmt.Errorf("Windows 内存数值异常: %s", firstLine(out))
	}
	usedKB := totalKB - freeKB
	if usedKB < 0 {
		usedKB = 0
	}
	return Memory{
		TotalMB: totalKB / 1024,
		UsedMB:  usedKB / 1024,
		FreeMB:  freeKB / 1024,
		Percent: pct(usedKB, totalKB),
	}, nil
}

// gpuStats 走 nvidia-smi。WSL 里自带的 /usr/lib/wsl/lib/nvidia-smi 报的是
// 整块显卡的占用（含 Windows 侧进程），正是要看的数，所以优先用它；
// 没有时才退回 Windows 版 nvidia-smi.exe。
func gpuStats(ctx context.Context) ([]GPU, error) {
	const query = "index,name,memory.total,memory.used,utilization.gpu,temperature.gpu"

	var out string
	var err error
	if _, lookErr := exec.LookPath("nvidia-smi"); lookErr == nil {
		out, err = runNvidiaSmi(ctx, "nvidia-smi", query)
	} else if winSmi := Bin("nvidia-smi.exe"); winSmi != "nvidia-smi.exe" {
		out, err = ExecWin(ctx, winSmi, "--query-gpu="+query, "--format=csv,noheader,nounits")
	} else {
		return nil, errors.New("没找到 nvidia-smi（WSL 内和 Windows 侧都没有）")
	}
	if err != nil {
		return nil, fmt.Errorf("读取显存失败: %w", err)
	}

	gpus := make([]GPU, 0, 2)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := strings.Split(line, ",")
		if len(f) < 6 {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		idx, _ := strconv.Atoi(f[0])
		total, _ := strconv.ParseInt(f[2], 10, 64)
		used, _ := strconv.ParseInt(f[3], 10, 64)
		util, _ := strconv.Atoi(f[4])
		temp, _ := strconv.Atoi(f[5])
		if total <= 0 {
			continue
		}
		gpus = append(gpus, GPU{
			Index:       idx,
			Name:        f[1],
			TotalMB:     total,
			UsedMB:      used,
			FreeMB:      total - used,
			Percent:     pct(used, total),
			UtilPercent: util,
			TempC:       temp,
		})
	}
	if len(gpus) == 0 {
		return nil, errors.New("nvidia-smi 没有返回任何显卡")
	}
	return gpus, nil
}

func runNvidiaSmi(ctx context.Context, bin, query string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, "--query-gpu="+query, "--format=csv,noheader,nounits")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func pct(used, total int64) float64 {
	if total <= 0 {
		return 0
	}
	v := float64(used) / float64(total) * 100
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return float64(int(v*10+0.5)) / 10
}
