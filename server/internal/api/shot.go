package api

import (
	"errors"
	"net/http"

	"aivideoj/server/internal/media"
	"aivideoj/server/internal/store"
)

// 分镜与候选的 HTTP 层。所有路径都带项目 ID，
// 避免出现「拿到别人的分镜 ID 就能改」这种跨项目越权 —— 本地单机也守这条线。

// GET /api/projects/{id}/shots
func (s *Server) listShots(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(pid); err != nil {
		handleStoreError(w, err)
		return
	}
	items, err := s.shots.List(pid)
	if err != nil {
		logServerError("查询分镜列表", err)
		writeError(w, http.StatusInternalServerError, "读取分镜列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects/{id}/shots
func (s *Server) createShot(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	project, err := s.projects.Get(pid)
	if err != nil {
		handleStoreError(w, err)
		return
	}

	var in store.ShotInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	shot, err := s.shots.Create(pid, in, project.DefaultRatio)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, shot)
}

// PATCH /api/projects/{id}/shots/{sid}
func (s *Server) updateShot(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}

	var patch store.ShotPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	shot, err := s.shots.Update(pid, sid, patch)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

// DELETE /api/projects/{id}/shots/{sid}
func (s *Server) deleteShot(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}
	if err := s.shots.Delete(pid, sid); err != nil {
		writeShotError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/projects/{id}/shots/reorder  body { "ids": [3,1,2] }
func (s *Server) reorderShots(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if err := s.shots.Reorder(pid, req.IDs); err != nil {
		writeShotError(w, err)
		return
	}
	items, err := s.shots.List(pid)
	if err != nil {
		logServerError("查询分镜列表", err)
		writeError(w, http.StatusInternalServerError, "读取分镜列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects/{id}/shots/{sid}/takes
// body { "resourceId": 12, "seed": 120934, "note": "..." }
func (s *Server) addShotTake(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}

	var req struct {
		ResourceID int64  `json:"resourceId"`
		Seed       *int64 `json:"seed"`
		Note       string `json:"note"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if req.ResourceID <= 0 {
		writeError(w, http.StatusBadRequest, "请选择一条视频素材作为候选")
		return
	}
	if req.Seed != nil && *req.Seed < 0 {
		writeError(w, http.StatusBadRequest, "种子不能是负数")
		return
	}

	// 候选只能用项目里引用到的素材：素材库里有、但没加进这个项目的不算数。
	a, err := s.assets.Get(req.ResourceID)
	if err != nil {
		handleAssetError(w, err)
		return
	}
	if linked, err := s.assets.IsLinked(pid, a.ID); err != nil {
		logServerError("查询素材引用", err)
		writeError(w, http.StatusInternalServerError, "校验素材引用失败")
		return
	} else if !linked {
		writeError(w, http.StatusBadRequest, "这条素材还没加入项目，先去资源里引用它")
		return
	}

	// 片长探测是尽力而为：没装 ffmpeg 或文件异常时退化成 0，
	// 只影响统计精度，不该挡住「把这条视频挂成候选」这件正事。
	var duration float64
	if info, err := media.ProbeMedia(s.assets.Path(a.Stored)); err == nil {
		duration = info.Duration
	}

	shot, err := s.shots.AddTake(pid, sid, req.ResourceID, req.Seed, req.Note, duration)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

// DELETE /api/projects/{id}/shots/{sid}/takes/{tid}
func (s *Server) deleteShotTake(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}
	tid, ok := pathInt(w, r, "tid", "候选 ID 不合法")
	if !ok {
		return
	}
	shot, err := s.shots.DeleteTake(pid, sid, tid)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

// POST /api/projects/{id}/shots/{sid}/takes/{tid}/primary
func (s *Server) setPrimaryTake(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}
	tid, ok := pathInt(w, r, "tid", "候选 ID 不合法")
	if !ok {
		return
	}
	shot, err := s.shots.SetPrimary(pid, sid, tid)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

func writeShotError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrShotNotFound):
		writeError(w, http.StatusNotFound, "分镜不存在")
	case errors.Is(err, store.ErrTakeNotFound):
		writeError(w, http.StatusNotFound, "候选不存在")
	case errors.Is(err, store.ErrAssetNotFound):
		writeError(w, http.StatusNotFound, "素材不存在")
	default:
		var input store.ShotInputError
		if errors.As(err, &input) {
			writeError(w, http.StatusBadRequest, input.Error())
			return
		}
		logServerError("分镜操作", err)
		writeError(w, http.StatusInternalServerError, "服务端处理失败")
	}
}
