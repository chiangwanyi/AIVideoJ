package api

import (
	"errors"
	"net/http"
	"strconv"

	"aivideoj/server/internal/store"
)

// GET /api/projects?sort=updated|created|name
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	sort := r.URL.Query().Get("sort")
	items, err := s.projects.List(sort)
	if err != nil {
		logServerError("查询项目列表", err)
		writeError(w, http.StatusInternalServerError, "读取项目列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/projects
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		DefaultRatio string `json:"defaultRatio"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	p, err := s.projects.Create(req.Name, req.Description, req.DefaultRatio)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// GET /api/projects/{id}
func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.projects.Get(id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// PATCH /api/projects/{id}
func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var patch store.ProjectPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}

	p, err := s.projects.Update(id, patch)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// DELETE /api/projects/{id}
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.projects.Delete(id); err != nil {
		handleStoreError(w, err)
		return
	}
	// 项目行删掉后，引用由外键级联清掉；素材本体留在素材库里 ——
	// 片子删了不代表素材没用，用户随时可能重开一个项目接着用。
	s.assets.PurgeProject(id)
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
	if errors.Is(err, store.ErrProjectNotFound) {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	logServerError("项目操作", err)
	writeError(w, http.StatusInternalServerError, "服务端处理失败")
}
