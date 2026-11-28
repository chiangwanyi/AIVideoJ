package main

import (
	"errors"
	"net/http"
	"strconv"
)

// GET /api/projects?sort=updated|created|name
func (s *server) listProjects(w http.ResponseWriter, r *http.Request) {
	sort := r.URL.Query().Get("sort")
	items, err := s.projects.list(sort)
	if err != nil {
		logServerError("查询项目列表", err)
		writeError(w, http.StatusInternalServerError, "读取项目列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects
func (s *server) createProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		DefaultRatio string `json:"defaultRatio"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	p, err := s.projects.create(req.Name, req.Description, req.DefaultRatio)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// GET /api/projects/{id}
func (s *server) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.projects.get(id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// PATCH /api/projects/{id}
func (s *server) updateProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var patch projectPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	p, err := s.projects.update(id, patch)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// DELETE /api/projects/{id}
func (s *server) deleteProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.projects.delete(id); err != nil {
		handleStoreError(w, err)
		return
	}
	// 项目行删掉后，资源记录由外键级联清掉；磁盘目录得手动清，不然视频会一直躺在硬盘里。
	s.resources.purge(id)
	w.WriteHeader(http.StatusNoContent)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "项目 ID 不合法")
		return 0, false
	}
	return id, true
}

func handleStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, errProjectNotFound) {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	logServerError("项目操作", err)
	writeError(w, http.StatusInternalServerError, "服务端处理失败")
}
