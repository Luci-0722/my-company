package api

import (
	"context"
	"net/http"
	"strings"

	"nocode_go/internal/channels"
)

func (s *Server) handleCompatChannels(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": channels.PublicConnections(settings.Channels)})
}

func (s *Server) handleCompatWeixin(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/connect"):
		var req compatConnectWeixinRequest
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		settings.Channels = channels.ConnectWeixin(r.Context(), settings.Channels, req.BotToken)
	case strings.HasSuffix(r.URL.Path, "/disconnect"):
		settings.Channels = channels.DisconnectWeixin(settings.Channels)
		if s.weixinPoller != nil {
			s.weixinPoller.Stop()
		}
	}
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.startWeixinPollerIfConnected()
	connection := channels.PublicConnections(settings.Channels)[0]
	writeJSON(w, http.StatusOK, map[string]any{"channel": connection})
}

func (s *Server) handleCompatWeixinPoll(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	next, status := channels.PollWeixinLogin(r.Context(), settings.Channels)
	settings.Channels = next
	if err := s.store.SaveSettings(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.startWeixinPollerIfConnected()
	connection := channels.PublicConnections(settings.Channels)[0]
	writeJSON(w, http.StatusOK, map[string]any{"channel": connection, "status": status})
}

func (s *Server) startWeixinPollerIfConnected() {
	if s.weixinPoller == nil {
		return
	}
	_ = s.weixinPoller.Start(context.Background())
}
