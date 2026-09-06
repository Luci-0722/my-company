package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/observability"
	"nocode_go/internal/store"
)

const cloudNodeRelayResponseLimit = 6 << 20

var errCloudNodeRelayResponseTooLarge = errors.New("云端中继响应内容过大")

// HandleCloudNodeRequest 执行云端允许访问的手机通讯能力。
// 这里使用硬编码分派，不经过通用 Routes，避免暴露文件、终端或完整设置接口。
func (s *Server) HandleCloudNodeRequest(ctx context.Context, request cloudnode.RelayRequest) cloudnode.RelayResponse {
	w := newCloudNodeRelayWriter(cloudNodeRelayResponseLimit)
	if s.observability != nil {
		var span *observability.Span
		ctx, span = s.observability.Start(ctx, "HTTP cloud.relay", observability.Meta{Kind: "http", Purpose: "cloud_relay", Attributes: map[string]any{"http.request.method": request.Method, "http.route": "cloud_relay"}})
		defer func() {
			span.SetAttributes(map[string]any{"http.response.status_code": w.status})
			outcome := observability.Outcome{Status: "succeeded"}
			if w.status >= 500 {
				outcome.Status, outcome.ErrorType = "failed", "internal"
			}
			span.End(outcome)
		}()
	}
	r, err := http.NewRequestWithContext(ctx, request.Method, "http://local"+request.Path, bytes.NewReader(request.Body))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("云端请求内容无效"))
		return w.response(request.RequestID)
	}
	if request.Method == http.MethodPost {
		r.Header.Set("Content-Type", "application/json")
	}

	switch {
	case request.Method == http.MethodGet && request.Path == "/api/mobile/directory":
		s.handleMobileCompanyDirectory(w, r)
	case request.Method == http.MethodGet && request.Path == "/api/mobile/secretary":
		s.handleMobileSecretary(w, r)
	case request.Method == http.MethodPost && request.Path == "/api/mobile/secretary/messages":
		s.handleMobileSecretaryMessage(w, r)
	case request.Method == http.MethodPost && request.Path == "/api/mobile/secretary/transcriptions":
		s.handleMobileSecretaryTranscription(w, r)
	case request.Method == http.MethodGet && request.Path == "/api/mobile/secretary/avatar":
		_, secretary, err := s.mobileSecretaryConversation(ctx)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, fmt.Errorf("请先在 Mac 上初始化董事长秘书"))
			break
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("读取秘书头像失败，请稍后重试"))
			break
		}
		r.URL.Path = mobileSecretaryAvatarURL(secretary)
		s.handleMobileSecretaryAvatar(w, r)
	case strings.HasPrefix(request.Path, "/api/mobile/conversations/"):
		conversationID, targetID, ok := mobileCompanyConversationRoute(request.Path)
		if !ok {
			writeError(w, http.StatusNotFound, fmt.Errorf("云端请求的本地能力不存在"))
			break
		}
		if request.Method == http.MethodGet {
			s.handleMobileCompanyConversation(w, r, conversationID, targetID)
		} else if request.Method == http.MethodPost && strings.HasSuffix(request.Path, "/messages") {
			s.handleMobileCompanyMessage(w, r, conversationID, targetID)
		} else {
			writeError(w, http.StatusNotFound, fmt.Errorf("云端请求的本地能力不存在"))
		}
	case strings.HasPrefix(request.Path, "/api/mobile/employees/"):
		if request.Method == http.MethodGet {
			if employeeID, ok := mobileEmployeeAvatarRoute(request.Path); ok {
				s.handleMobileEmployeeAvatar(w, r, employeeID)
				break
			}
		}
		employeeID, ok := mobileEmployeeConfigurationRoute(request.Path)
		if !ok || (request.Method != http.MethodGet && request.Method != http.MethodPatch) {
			writeError(w, http.StatusNotFound, fmt.Errorf("云端请求的本地能力不存在"))
			break
		}
		s.handleMobileEmployeeConfiguration(w, r, employeeID)
	default:
		writeError(w, http.StatusNotFound, fmt.Errorf("云端请求的本地能力不存在"))
	}
	return w.response(request.RequestID)
}

type cloudNodeRelayWriter struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	limit    int
	exceeded bool
}

func newCloudNodeRelayWriter(limit int) *cloudNodeRelayWriter {
	return &cloudNodeRelayWriter{header: make(http.Header), limit: limit}
}

func (w *cloudNodeRelayWriter) Header() http.Header {
	return w.header
}

func (w *cloudNodeRelayWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *cloudNodeRelayWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.body.Len()+len(data) > w.limit {
		w.exceeded = true
		return 0, errCloudNodeRelayResponseTooLarge
	}
	return w.body.Write(data)
}

func (w *cloudNodeRelayWriter) response(requestID string) cloudnode.RelayResponse {
	if w.exceeded {
		return cloudnode.RelayResponse{
			RequestID:   requestID,
			Status:      http.StatusRequestEntityTooLarge,
			ContentType: "application/json",
			Body:        []byte(`{"error":"本地节点响应内容过大"}`),
		}
	}
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	contentType := strings.TrimSpace(w.header.Get("Content-Type"))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return cloudnode.RelayResponse{
		RequestID:   requestID,
		Status:      status,
		ContentType: contentType,
		Body:        append([]byte(nil), w.body.Bytes()...),
	}
}
