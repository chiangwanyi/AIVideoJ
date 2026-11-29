package main

import (
	"errors"
	"net/http"
)

// 分镜与候选的 HTTP 层。所有路径都带项目 ID，
// 避免出现「拿到别人的分镜 ID 就能改」这种跨项目越权 —— 本地单机也守这条线。

// GET /api/projects/{id}/shots
func (s *server) listShots(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.get(pid); err != nil {
		handleStoreError(w, err)
		return
	}
	items, err := s.shots.list(pid)
	if err != nil {
		logServerError("查询分镜列表", err)
		writeError(w, http.StatusInternalServerError, "读取分镜列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects/{id}/shots
func (s *server) createShot(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	project, err := s.projects.get(pid)
	if err != nil {
		handleStoreError(w, err)
		return
	}

	var in shotInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	shot, err := s.shots.create(pid, in, project.DefaultRatio)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, shot)
}

// PATCH /api/projects/{id}/shots/{sid}
func (s *server) updateShot(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}

	var patch shotPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	shot, err := s.shots.update(pid, sid, patch)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

// DELETE /api/projects/{id}/shots/{sid}
func (s *server) deleteShot(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(w, r)
	if !ok {
		return
	}
	sid, ok := pathInt(w, r, "sid", "分镜 ID 不合法")
	if !ok {
		return
	}
	if err := s.shots.delete(pid, sid); err != nil {
		writeShotError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/projects/{id}/shots/reorder  body { "ids": [3,1,2] }
func (s *server) reorderShots(w http.ResponseWriter, r *http.Request) {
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
	if err := s.shots.reorder(pid, req.IDs); err != nil {
		writeShotError(w, err)
		return
	}
	items, err := s.shots.list(pid)
	if err != nil {
		logServerError("查询分镜列表", err)
		writeError(w, http.StatusInternalServerError, "读取分镜列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects/{id}/shots/{sid}/takes
// body { "resourceId": 12, "seed": 120934, "note": "..." }
func (s *server) addShotTake(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusBadRequest, "请选择一条视频资源作为候选")
		return
	}
	if req.Seed != nil && *req.Seed < 0 {
		writeError(w, http.StatusBadRequest, "种子不能是负数")
		return
	}

	// 片长探测是尽力而为：没装 ffmpeg 或文件异常时退化成 0，
	// 只影响统计精度，不该挡住「把这条视频挂成候选」这件正事。
	res, err := s.resources.get(pid, req.ResourceID)
	if err != nil {
		handleResourceError(w, err)
		return
	}
	var duration float64
	if info, err := probeMedia(s.resources.filePath(res.ProjectID, res.Stored)); err == nil {
		duration = info.Duration
	}

	shot, err := s.shots.addTake(pid, sid, req.ResourceID, req.Seed, req.Note, duration)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

// DELETE /api/projects/{id}/shots/{sid}/takes/{tid}
func (s *server) deleteShotTake(w http.ResponseWriter, r *http.Request) {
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
	shot, err := s.shots.deleteTake(pid, sid, tid)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

// POST /api/projects/{id}/shots/{sid}/takes/{tid}/primary
func (s *server) setPrimaryTake(w http.ResponseWriter, r *http.Request) {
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
	shot, err := s.shots.setPrimary(pid, sid, tid)
	if err != nil {
		writeShotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shot)
}

func writeShotError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errShotNotFound):
		writeError(w, http.StatusNotFound, "分镜不存在")
	case errors.Is(err, errTakeNotFound):
		writeError(w, http.StatusNotFound, "候选不存在")
	case errors.Is(err, errResourceNotFound):
		writeError(w, http.StatusNotFound, "资源不存在")
	default:
		var input shotInputError
		if errors.As(err, &input) {
			writeError(w, http.StatusBadRequest, input.Error())
			return
		}
		logServerError("分镜操作", err)
		writeError(w, http.StatusInternalServerError, "服务端处理失败")
	}
}
