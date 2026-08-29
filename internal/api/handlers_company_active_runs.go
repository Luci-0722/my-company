package api

import (
	"net/http"

	"nocode_go/internal/domain"
)

// handleCompanyActiveRuns 返回公司内仍有员工执行中的会话，供通讯目录展示全局运行提示。
func (s *Server) handleCompanyActiveRuns(w http.ResponseWriter, r *http.Request) {
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	activeRuns, err := s.store.ListActiveRuns(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	activeConversationIDs := make(map[domain.ID]struct{}, len(activeRuns))
	for _, run := range activeRuns {
		activeConversationIDs[run.ConversationID] = struct{}{}
	}

	conversationIDs := make([]domain.ID, 0, len(activeConversationIDs))
	for _, conversation := range conversations {
		if conversation.ArchivedAt != nil {
			continue
		}
		if _, running := activeConversationIDs[conversation.ID]; running {
			conversationIDs = append(conversationIDs, conversation.ID)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"conversationIds": conversationIDs})
}
