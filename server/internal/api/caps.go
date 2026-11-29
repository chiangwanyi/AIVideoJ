package api

import (
	"net/http"

	"aivideoj/server/internal/media"
)

// 能力探测。
//
// 同一份 Go 代码，跑在 PC 上有 ffmpeg，跑在 APK 里没有（不塞原生二进制，
// 剪辑/抽帧/拆音频一律交给远端）。前端要据此隐藏入口，而不是让用户点进去
// 再吃一个 503。
//
// 不缓存探测结果：exec.LookPath 只是两次 stat，比维护失效状态便宜。
// 用户装完 ffmpeg 再刷新页面就能用，不需要重启进程。

type capabilities struct {
	Editing bool `json:"editing"`
	// 为什么不能编辑。前端直接展示，别自己编理由。
	EditingReason string `json:"editingReason,omitempty"`
}

// GET /api/capabilities
func (s *Server) getCapabilities(w http.ResponseWriter, _ *http.Request) {
	caps := capabilities{Editing: true}
	if err := media.CheckFFmpeg(); err != nil {
		caps.Editing = false
		caps.EditingReason = err.Error()
	}
	writeJSON(w, http.StatusOK, caps)
}
