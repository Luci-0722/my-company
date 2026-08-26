package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
)

func (s *Server) memoryInspector() extensions.MemoryInspectionContributor {
	if s == nil || s.runtime == nil || s.runtime.Extensions == nil {
		return nil
	}
	return s.runtime.Extensions.MemoryInspector()
}

func (s *Server) memoryExtractor() extensions.MemoryExtractionContributor {
	if s == nil || s.runtime == nil || s.runtime.Extensions == nil {
		return nil
	}
	return s.runtime.Extensions.MemoryExtractor()
}

func (s *Server) memoryAgentInspector() extensions.MemoryAgentInspectionContributor {
	if s == nil || s.runtime == nil || s.runtime.Extensions == nil {
		return nil
	}
	return s.runtime.Extensions.MemoryAgentInspector()
}

func (s *Server) handleLongMemoryOverview(w http.ResponseWriter, r *http.Request) {
	inspector := s.memoryInspector()
	if inspector == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("长期记忆服务尚未初始化"))
		return
	}
	overview, err := inspector.InspectMemory(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	files, err := inspector.ListMemoryFiles(r.Context())
	if err != nil && overview.ActiveGeneration != "" {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"overview": overview, "files": files})
}

func (s *Server) handleStartLongMemoryExtraction(w http.ResponseWriter, r *http.Request) {
	extractor := s.memoryExtractor()
	if extractor == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("长期记忆服务尚未初始化"))
		return
	}
	result, err := extractor.StartMemoryExtraction(r.Context())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	status := http.StatusOK
	if result.Started {
		status = http.StatusAccepted
	}
	writeJSON(w, status, result)
}

func (s *Server) handleLongMemorySettings(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ExtractModelName       *string `json:"extractModelName"`
		ConsolidationModelName *string `json:"consolidationModelName"`
	}
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		if request.ExtractModelName != nil {
			settings.Company.LongMemory.ExtractModelName = strings.TrimSpace(*request.ExtractModelName)
		}
		if request.ConsolidationModelName != nil {
			settings.Company.LongMemory.ConsolidationModelName = strings.TrimSpace(*request.ConsolidationModelName)
		}
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings.Company.LongMemory})
}

func (s *Server) handleLongMemoryAgentSession(w http.ResponseWriter, r *http.Request) {
	inspector := s.memoryAgentInspector()
	if inspector == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("长期记忆整理 Agent 尚未初始化"))
		return
	}
	session, err := inspector.InspectMemoryAgentSession(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if session.ID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"session": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": session})
}

func (s *Server) handleLongMemoryFile(w http.ResponseWriter, r *http.Request) {
	inspector := s.memoryInspector()
	if inspector == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("长期记忆服务尚未初始化"))
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("缺少长期记忆文件路径"))
		return
	}
	content, err := inspector.ReadMemoryFile(r.Context(), path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "content": content})
}

func (s *Server) handleLongMemorySearch(w http.ResponseWriter, r *http.Request) {
	inspector := s.memoryInspector()
	if inspector == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("长期记忆服务尚未初始化"))
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("缺少长期记忆搜索关键词"))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	matches, err := inspector.SearchMemoryFiles(r.Context(), query, r.URL.Query().Get("path"), limit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": matches})
}
