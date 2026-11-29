package media

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// 媒体探测与 ffmpeg 调用。
//
// 不内嵌编码器：剪辑 / 抽帧 / 拆音频都交给外部 ffmpeg，自己写解码器是自找麻烦。
// 二进制路径解析顺序：环境变量 → Android 原生库目录 → PATH。
// 找不到就明确报错，别让前端对着 500 猜。

var (
	androidToolDirOnce sync.Once
	androidToolDirPath string
)

// androidToolDir 猜出 APK 的原生库目录（ffmpeg / ffprobe 以 lib*.so 的名字
// 塞在 jniLibs 里，和本库同级）。
//
// 为什么不用 JNI 去问 ApplicationInfo.nativeLibraryDir：那需要 Kotlin 或 Rust
// 侧多写一层胶水。本库自己被加载的路径就写在 /proc/self/maps 里，取它的目录
// 就是原生库目录，零接线。
func androidToolDir() string {
	if runtime.GOOS != "android" {
		return ""
	}
	androidToolDirOnce.Do(func() {
		data, err := os.ReadFile("/proc/self/maps")
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(data), "\n") {
			i := strings.IndexByte(line, '/')
			if i < 0 {
				continue
			}
			p := strings.TrimSpace(line[i:])
			if strings.HasSuffix(p, "/libaivideoj.so") {
				androidToolDirPath = filepath.Dir(p)
				return
			}
		}
	})
	return androidToolDirPath
}

func toolBin(env, name string) string {
	if p := strings.TrimSpace(os.Getenv(env)); p != "" {
		return p
	}
	// Android 上没有 PATH 可用，二进制必须以 lib<name>.so 的名字放在原生库目录。
	if dir := androidToolDir(); dir != "" {
		return filepath.Join(dir, "lib"+name+".so")
	}
	return name
}

func ffmpegBin() string  { return toolBin("AIVIDEOJ_FFMPEG", "ffmpeg") }
func ffprobeBin() string { return toolBin("AIVIDEOJ_FFPROBE", "ffprobe") }

var ErrNoFFmpeg = errors.New("服务端没有找到 ffmpeg，无法处理视频")

func CheckFFmpeg() error {
	for _, bin := range []string{ffmpegBin(), ffprobeBin()} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%w（缺少 %s）", ErrNoFFmpeg, bin)
		}
	}
	return nil
}

// MediaInfo 是前端时间轴需要的最小信息集：时长、画面尺寸、帧率、有没有音轨。
type MediaInfo struct {
	Duration   float64 `json:"duration"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	FPS        float64 `json:"fps"`
	VideoCodec string  `json:"videoCodec"`
	AudioCodec string  `json:"audioCodec"`
	HasAudio   bool    `json:"hasAudio"`
	Bitrate    int64   `json:"bitrate"`
	Rotation   int     `json:"rotation"`
}

func ProbeMedia(file string) (MediaInfo, error) {
	if err := CheckFFmpeg(); err != nil {
		return MediaInfo{}, err
	}

	out, err := exec.Command(ffprobeBin(),
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		file,
	).Output()
	if err != nil {
		return MediaInfo{}, fmt.Errorf("ffprobe 解析失败: %w", err)
	}

	var raw struct {
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
		Streams []struct {
			CodecType    string `json:"codec_type"`
			CodecName    string `json:"codec_name"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			Duration     string `json:"duration"`
			AvgFrameRate string `json:"avg_frame_rate"`
			RFrameRate   string `json:"r_frame_rate"`
			Tags         struct {
				Rotate string `json:"rotate"`
			} `json:"tags"`
			SideData []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return MediaInfo{}, fmt.Errorf("ffprobe 输出不是合法 JSON: %w", err)
	}

	info := MediaInfo{Duration: parseFloat(raw.Format.Duration), Bitrate: int64(parseFloat(raw.Format.BitRate))}
	for _, s := range raw.Streams {
		switch s.CodecType {
		case "video":
			if info.Width == 0 { // 第一条视频流才算主画面，封面图之类的附加流不算
				info.Width = s.Width
				info.Height = s.Height
				info.VideoCodec = s.CodecName
				info.FPS = parseRate(s.AvgFrameRate)
				if info.FPS <= 0 {
					info.FPS = parseRate(s.RFrameRate)
				}
				if len(s.SideData) > 0 {
					info.Rotation = s.SideData[0].Rotation
				}
				if info.Rotation == 0 {
					if r, err := strconv.Atoi(s.Tags.Rotate); err == nil {
						info.Rotation = r
					}
				}
				if info.Duration <= 0 {
					info.Duration = parseFloat(s.Duration)
				}
			}
		case "audio":
			if !info.HasAudio {
				info.HasAudio = true
				info.AudioCodec = s.CodecName
			}
		}
	}

	// 手机竖拍的 mp4 常见「1920x1080 + rotation=90」，探测出来的是旋转前的值。
	// 前端要按显示尺寸排版，这里换过来，免得时间轴里 9:16 的片子被当横屏。
	if r := ((info.Rotation % 360) + 360) % 360; r == 90 || r == 270 {
		info.Width, info.Height = info.Height, info.Width
	}
	if info.FPS <= 0 || info.FPS > 240 {
		info.FPS = 30
	}
	return info, nil
}

func parseFloat(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// parseRate 解析 ffprobe 的分数帧率（30000/1001）。
func parseRate(s string) float64 {
	num, den, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok {
		return parseFloat(s)
	}
	n, d := parseFloat(num), parseFloat(den)
	if d <= 0 {
		return 0
	}
	return n / d
}

// FmtSec 统一的秒数格式：三位小数，ffmpeg 认，也不会出现科学计数法。
func FmtSec(sec float64) string {
	return strconv.FormatFloat(sec, 'f', 3, 64)
}

// tailWriter 只保留最近 N 字节。ffmpeg 出错时关键信息在最后几行，
// 但要"最后几行"就得先读完全部 stderr —— 所以边读边丢。
type tailWriter struct {
	limit int
	buf   []byte
}

func (t *tailWriter) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.limit {
		t.buf = t.buf[len(t.buf)-t.limit:]
	}
	return len(p), nil
}

func (t *tailWriter) String() string { return string(t.buf) }

// RunFFmpeg 跑一次转码，用 -progress pipe:1 的输出算进度。
// 返回值是 stderr 的尾巴，出错时拿来找原因。
func RunFFmpeg(ctx context.Context, args []string, totalSec float64, onProgress func(float64)) (string, error) {
	tail := &tailWriter{limit: 4096}

	cmd := exec.CommandContext(ctx, ffmpegBin(), args...)
	cmd.Stderr = tail

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return tail.String(), err
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 8192), 1<<20)
	for sc.Scan() {
		// out_time_us 也有坑：老版本 ffmpeg 里 out_time_ms 其实是微秒。
		// 统一读 out_time_us，没有就拉倒，进度条不动也比乱跳强。
		v, ok := strings.CutPrefix(sc.Text(), "out_time_us=")
		if !ok || totalSec <= 0 || onProgress == nil {
			continue
		}
		us, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil || us < 0 {
			continue
		}
		p := float64(us) / 1e6 / totalSec
		if p > 0.99 {
			p = 0.99 // 100% 只留给进程真正退出，否则进度条先满后等，看着像卡死
		}
		onProgress(p)
	}
	// stdout 读干净再 Wait，否则管道没排空时 Wait 会提前返回。
	io.Copy(io.Discard, stdout)

	if err := cmd.Wait(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return tail.String(), errors.New("处理超时")
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return tail.String(), errors.New("任务已取消")
		}
		return tail.String(), err
	}
	return tail.String(), nil
}

// FFmpegError 从 stderr 尾巴里挑一条人能看懂的话，挑不出来就退回进程错误。
func FFmpegError(tail string, err error) string {
	lines := strings.Split(tail, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "frame=") || strings.HasPrefix(line, "size=") {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "error") || strings.Contains(low, "invalid") || strings.Contains(low, "no such") ||
			strings.Contains(low, "does not contain") || strings.Contains(low, "unable") {
			return trimRunes(line, 240)
		}
	}
	if msg := strings.TrimSpace(tail); msg != "" {
		return trimRunes(msg[strings.LastIndex(msg, "\n")+1:], 240)
	}
	if err != nil {
		return trimRunes(err.Error(), 240)
	}
	return "ffmpeg 处理失败"
}

func trimRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
