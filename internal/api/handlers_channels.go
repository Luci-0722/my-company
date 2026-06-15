package api

import (
	"context"
	"net/http"
	"strings"

	"nocode_go/internal/channels"
	"nocode_go/internal/domain"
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
	var connectRequest compatConnectWeixinRequest
	isConnect := strings.HasSuffix(r.URL.Path, "/connect")
	isDisconnect := strings.HasSuffix(r.URL.Path, "/disconnect")
	switch {
	case isConnect:
		if err := readJSON(r, &connectRequest); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		switch {
		case isConnect:
			settings.Channels = channels.ConnectWeixin(r.Context(), settings.Channels, connectRequest.BotToken)
		case isDisconnect:
			settings.Channels = channels.DisconnectWeixin(settings.Channels)
		}
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if isDisconnect && s.weixinPoller != nil {
		s.weixinPoller.Stop()
	}
	s.startWeixinPollerIfConnected()
	connection := channels.PublicConnections(settings.Channels)[0]
	writeJSON(w, http.StatusOK, map[string]any{"channel": connection})
}

func (s *Server) handleCompatWeixinPoll(w http.ResponseWriter, r *http.Request) {
	var status map[string]any
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		var next domain.ChannelSettings
		next, status = channels.PollWeixinLogin(r.Context(), settings.Channels)
		settings.Channels = next
		return settings, nil
	})
	if err != nil {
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

// RestoreWeixinConnection 在进程启动时恢复已经保存的微信远程连接。
func (s *Server) RestoreWeixinConnection(ctx context.Context) bool {
	if s == nil || s.store == nil {
		return false
	}
	connected := false
	_, err := s.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		if channels.WeixinBotToken(settings.Channels) != "" {
			connected = true
			return settings, nil
		}
		var next domain.ChannelSettings
		next, _ = channels.PollWeixinLogin(ctx, settings.Channels)
		settings.Channels = next
		connected = channels.WeixinBotToken(next) != ""
		return settings, nil
	})
	if err != nil || !connected {
		return false
	}
	s.startWeixinPollerIfConnected()
	return true
}

type compatChannelSettingsRequest struct {
	DefaultWorkspacePath  string    `json:"defaultWorkspacePath"`
	DefaultConversationID domain.ID `json:"defaultConversationId"`
	DefaultAgentID        string    `json:"defaultAgentId"`
}

func (s *Server) handleCompatChannelSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"defaultWorkspacePath":  settings.Channels.DefaultWorkspacePath,
		"defaultConversationId": settings.Channels.DefaultConversationID,
		"defaultAgentId":        settings.Channels.DefaultAgentID,
	})
}

func (s *Server) handleCompatSaveChannelSettings(w http.ResponseWriter, r *http.Request) {
	var req compatChannelSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, err := s.store.UpdateSettings(r.Context(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Channels.DefaultWorkspacePath = strings.TrimSpace(req.DefaultWorkspacePath)
		settings.Channels.DefaultConversationID = req.DefaultConversationID
		settings.Channels.DefaultAgentID = strings.TrimSpace(req.DefaultAgentID)
		return settings, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"defaultWorkspacePath":  settings.Channels.DefaultWorkspacePath,
		"defaultConversationId": settings.Channels.DefaultConversationID,
		"defaultAgentId":        settings.Channels.DefaultAgentID,
	})
}
