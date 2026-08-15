package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/openaicodex"
)

type openAICodexLoginRequest struct {
	Method openaicodex.LoginMethod `json:"method"`
}

func (s *Server) handleOpenAICodexStatus(w http.ResponseWriter, r *http.Request) {
	if s.openAICodex == nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": openaicodex.Status{Available: false}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": s.openAICodex.Status(r.Context())})
}

func (s *Server) handleOpenAICodexLogin(w http.ResponseWriter, r *http.Request) {
	if s.openAICodex == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("当前环境无法使用 ChatGPT 登录"))
		return
	}
	var request openAICodexLoginRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("登录请求格式不正确"))
		return
	}
	session, err := s.openAICodex.StartLogin(r.Context(), request.Method)
	if err != nil {
		writeOpenAICodexError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"login": session})
}

func (s *Server) handleOpenAICodexLoginStatus(w http.ResponseWriter, r *http.Request) {
	if s.openAICodex == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("当前环境无法使用 ChatGPT 登录"))
		return
	}
	id := strings.TrimSpace(r.PathValue("loginId"))
	session, ok := s.openAICodex.LoginStatus(id)
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("没有找到这次登录任务"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"login": session})
}

func (s *Server) handleOpenAICodexLogout(w http.ResponseWriter, r *http.Request) {
	if s.openAICodex == nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": openaicodex.Status{Available: false}})
		return
	}
	if err := s.openAICodex.Logout(r.Context()); err != nil {
		writeOpenAICodexError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": s.openAICodex.Status(r.Context())})
}

func (s *Server) handleOpenAICodexModels(w http.ResponseWriter, r *http.Request) {
	if s.openAICodex == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("当前环境无法使用 Codex 模型"))
		return
	}
	ctx, cancel := contextWithTimeout(r, 20*time.Second)
	defer cancel()
	models, err := s.openAICodex.Models(ctx)
	if err != nil {
		var userErr *openaicodex.UserError
		if errors.As(err, &userErr) && userErr.StatusCode == http.StatusUnauthorized {
			writeOpenAICodexError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": models, "warning": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func writeOpenAICodexError(w http.ResponseWriter, err error) {
	var userErr *openaicodex.UserError
	if errors.As(err, &userErr) {
		status := userErr.StatusCode
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		writeError(w, status, errors.New(userErr.Message))
		return
	}
	writeError(w, http.StatusInternalServerError, errors.New("Codex 服务暂时不可用，请稍后重试"))
}

func contextWithTimeout(r *http.Request, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), timeout)
}
