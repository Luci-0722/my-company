package api

import (
	"io"
	"net/http"
	"strings"

	"nocode_go/internal/domain"
)

func (s *Server) handlePlugins(w http.ResponseWriter, r *http.Request) {
	if s.plugins == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"settings": domain.PluginSettings{Installations: []domain.PluginInstallation{}, Grants: []domain.PluginGrant{}},
			"official": []any{},
		})
		return
	}
	settings, err := s.plugins.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	official, err := s.plugins.OfficialCatalog()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "official": official})
}

func (s *Server) handlePluginAction(w http.ResponseWriter, r *http.Request) {
	if s.plugins == nil {
		writeError(w, http.StatusServiceUnavailable, errServiceUnavailable("插件服务尚未启用"))
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/plugins/"), "/"), "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		writeError(w, http.StatusNotFound, errServiceUnavailable("插件操作不存在"))
		return
	}
	pluginID, action := parts[0], parts[1]
	switch {
	case r.Method == http.MethodPost && action == "install":
		installation, _, err := s.plugins.InstallOfficial(r.Context(), pluginID)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if settings, err := s.store.GetSettings(r.Context()); err == nil {
			s.refreshRuntimeTools(r.Context(), settings.MCP)
		}
		writeJSON(w, http.StatusOK, map[string]any{"installation": installation})
	case r.Method == http.MethodDelete && action == "install":
		if err := s.plugins.Uninstall(r.Context(), pluginID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if settings, err := s.store.GetSettings(r.Context()); err == nil {
			s.refreshRuntimeTools(r.Context(), settings.MCP)
		}
		writeJSON(w, http.StatusOK, map[string]any{"removed": true})
	case r.Method == http.MethodPut && action == "grant":
		var req struct {
			SubjectType string `json:"subjectType"`
			SubjectID   string `json:"subjectId"`
			Enabled     *bool  `json:"enabled"`
		}
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		var settings domain.PluginSettings
		var err error
		if req.Enabled == nil {
			settings, err = s.plugins.ClearGrant(r.Context(), pluginID, req.SubjectType, req.SubjectID)
		} else {
			settings, err = s.plugins.SetGrant(r.Context(), domain.PluginGrant{PluginID: pluginID, SubjectType: req.SubjectType, SubjectID: req.SubjectID, Enabled: *req.Enabled})
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if current, loadErr := s.store.GetSettings(r.Context()); loadErr == nil {
			s.refreshRuntimeTools(r.Context(), current.MCP)
		}
		writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
	default:
		writeError(w, http.StatusNotFound, errServiceUnavailable("插件操作不存在"))
	}
}

func (s *Server) handlePluginImport(w http.ResponseWriter, r *http.Request) {
	if s.plugins == nil {
		writeError(w, http.StatusServiceUnavailable, errServiceUnavailable("插件服务尚未启用"))
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, errServiceUnavailable("无法读取插件包"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, errServiceUnavailable("请选择插件 ZIP 文件"))
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (64<<20)+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, errServiceUnavailable("读取插件包失败"))
		return
	}
	installation, _, err := s.plugins.InstallZip(r.Context(), raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if settings, err := s.store.GetSettings(r.Context()); err == nil {
		s.refreshRuntimeTools(r.Context(), settings.MCP)
	}
	writeJSON(w, http.StatusOK, map[string]any{"installation": installation})
}

type serviceUnavailableError string

func (e serviceUnavailableError) Error() string { return string(e) }

func errServiceUnavailable(message string) error { return serviceUnavailableError(message) }
