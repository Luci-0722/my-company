package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/gateway"
	"nocode_go/internal/store"
)

// rewriteTurnRequest 是重写已取消轮次的请求体，字段与创建消息保持一致。
type rewriteTurnRequest struct {
	Content        string                  `json:"content"`
	Attachments    []compatImageAttachment `json:"attachments"`
	PluginMentions []domain.PluginMention  `json:"plugin_mentions"`
}

// handleRewriteTurn 原子重写一个已取消的人类聊天轮次并启动新 run。
func (s *Server) handleRewriteTurn(w http.ResponseWriter, r *http.Request) {
	conversationID := domain.ID(strings.TrimSpace(r.PathValue("conversationId")))
	turnID := domain.ID(strings.TrimSpace(r.PathValue("turnId")))
	if conversationID == "" || turnID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("缺少会话或轮次 ID"))
		return
	}
	var req rewriteTurnRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	text := strings.TrimSpace(req.Content)
	if text == "" && len(req.Attachments) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入要替换的消息内容"))
		return
	}
	content := []domain.ContentBlock{}
	if text != "" {
		content = append(content, domain.ContentBlock{Type: domain.ContentText, Text: text})
	}
	for _, attachment := range req.Attachments {
		if attachment.Type == "image" && attachment.DataURL != "" {
			content = append(content, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: attachment.DataURL})
		}
	}
	pluginMentions, err := s.validatePluginMentions(r.Context(), req.PluginMentions)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.gateway.RewriteTurn(r.Context(), conversationID, turnID, content, pluginMentions)
	if err != nil {
		writeRewriteError(w, err)
		return
	}
	response := map[string]any{
		"message": messagePayload(result.Message),
		"turn": map[string]any{
			"id": result.TurnID, "conversationId": conversationID, "agentId": result.Message.AgentID, "status": string(domain.RunQueued),
		},
	}
	if result.RunID != "" {
		response["run"] = map[string]any{
			"id":             result.RunID,
			"conversationId": conversationID,
			"agentId":        result.Message.AgentID,
			"status":         string(domain.RunQueued),
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func writeRewriteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, fmt.Errorf("未找到对应的会话或轮次"))
	case errors.Is(err, store.ErrRewriteNotCancelled),
		errors.Is(err, store.ErrRewriteNotHuman),
		errors.Is(err, store.ErrRewriteNotLatest):
		writeError(w, http.StatusConflict, fmt.Errorf("仅能修改当前最新且已中断的用户消息"))
	case errors.Is(err, gateway.ErrTurnRunActive):
		writeError(w, http.StatusConflict, fmt.Errorf("该消息对应的运行尚未结束，暂不能修改"))
	default:
		writeError(w, http.StatusInternalServerError, fmt.Errorf("修改消息失败，请稍后重试"))
	}
}
