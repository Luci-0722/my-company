package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"nocode_go/internal/cloudnode"
)

const localSocialBodyLimit = 128 << 10

func (s *Server) handleSocial(w http.ResponseWriter, r *http.Request) {
	if s.cloudNodeManager == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("在线好友服务尚未配置"))
		return
	}
	localPath := strings.TrimPrefix(r.URL.Path, "/api/social")
	switch {
	case r.Method == http.MethodGet && localPath == "/events":
		s.serveFriendEvents(w, r)
		return
	case r.Method == http.MethodGet && localPath == "/session":
		status, err := s.cloudNodeManager.AccountStatus()
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("读取登录状态失败"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": status})
		return
	case r.Method == http.MethodPost && localPath == "/auth/register":
		body, ok := readSocialBody(w, r)
		if !ok {
			return
		}
		response, err := s.cloudNodeManager.RegisterAccount(r.Context(), body)
		s.writeSocialProxyResponse(w, response, err)
		return
	case r.Method == http.MethodPost && localPath == "/auth/login":
		body, ok := readSocialBody(w, r)
		if !ok {
			return
		}
		response, err := s.cloudNodeManager.LoginAccount(r.Context(), body)
		s.writeSocialProxyResponse(w, response, err)
		return
	case r.Method == http.MethodPost && localPath == "/auth/logout":
		if err := s.cloudNodeManager.LogoutAccount(r.Context()); err != nil {
			writeError(w, http.StatusBadGateway, fmt.Errorf("退出在线账号失败"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	case r.Method == http.MethodPost && localPath == "/claim-company":
		response, err := s.cloudNodeManager.ClaimCurrentCompany(r.Context())
		s.writeSocialProxyResponse(w, response, err)
		return
	}
	parts := splitSocialPath(localPath)
	if r.Method == http.MethodPost && len(parts) == 2 && parts[0] == "business-circle" && parts[1] == "images" {
		s.handleLocalBusinessCircleImageUpload(w, r)
		return
	}
	if r.Method == http.MethodPost && len(parts) == 1 && parts[0] == "attachments" {
		s.handleLocalSocialAttachmentUpload(w, r)
		return
	}
	if r.Method == http.MethodGet && len(parts) == 3 && parts[0] == "attachments" && parts[2] == "content" {
		s.handleLocalSocialAttachmentContent(w, r, parts[1])
		return
	}
	if len(parts) == 3 && parts[0] == "friends" && parts[2] == "messages" && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
		s.handleLocalFriendMessages(w, r, parts[1])
		return
	}
	if len(parts) == 3 && parts[0] == "groups" && parts[2] == "messages" && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
		s.handleLocalSocialGroupMessages(w, r, parts[1])
		return
	}
	if len(parts) == 3 && parts[0] == "groups" && parts[2] == "secretary" && r.Method == http.MethodPut {
		s.handleLocalSocialGroupSecretary(w, r, parts[1])
		return
	}

	remotePath, allowed := socialProxyPath(r.Method, localPath)
	if !allowed {
		writeError(w, http.StatusNotFound, fmt.Errorf("在线好友能力不存在"))
		return
	}
	if r.URL.RawQuery != "" {
		remotePath += "?" + r.URL.RawQuery
	}
	var body []byte
	if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
		var ok bool
		body, ok = readSocialBody(w, r)
		if !ok {
			return
		}
	}
	response, err := s.cloudNodeManager.DoSocialRequest(r.Context(), r.Method, remotePath, body)
	if strings.HasPrefix(localPath, "/business-circle") {
		response.Body = rewriteBusinessCircleURLs(response.Body)
	}
	s.writeSocialProxyResponse(w, response, err)
}

func socialProxyPath(method, localPath string) (string, bool) {
	exact := map[string]map[string]string{
		http.MethodGet: {
			"/companies":          "/v1/companies",
			"/profile":            "/v1/me/profile",
			"/secretary-presence": "/v1/me/secretary-presence",
			"/friend-candidates":  "/v1/friend-candidates",
			"/friend-requests":    "/v1/friend-requests",
			"/friends":            "/v1/friends",
			"/groups":             "/v1/social-groups",
			"/group-invitations":  "/v1/social-group-invitations",
		},
		http.MethodPatch: {
			"/profile": "/v1/me/profile",
		},
		http.MethodPut: {
			"/secretary-presence": "/v1/me/secretary-presence",
		},
		http.MethodPost: {
			"/friend-requests": "/v1/friend-requests",
			"/groups":          "/v1/social-groups",
		},
	}
	if path := exact[method][localPath]; path != "" {
		return path, true
	}
	parts := splitSocialPath(localPath)
	switch {
	case len(parts) >= 2 && parts[0] == "business-circle":
		remote := "/v1/business-circle/" + strings.Join(parts[1:], "/")
		switch {
		case method == http.MethodGet && len(parts) == 2 && parts[1] == "posts":
			return remote, true
		case method == http.MethodPost && len(parts) == 2 && parts[1] == "posts":
			return remote, true
		case (method == http.MethodGet || method == http.MethodDelete) && len(parts) == 3 && parts[1] == "posts":
			return remote, true
		case method == http.MethodPost && len(parts) == 4 && parts[1] == "posts" && parts[3] == "comments":
			return remote, true
		case method == http.MethodDelete && len(parts) == 3 && parts[1] == "comments":
			return remote, true
		case (method == http.MethodPut || method == http.MethodDelete) && len(parts) == 4 && parts[1] == "reactions" && (parts[2] == "post" || parts[2] == "comment"):
			return remote, true
		case method == http.MethodGet && len(parts) == 4 && parts[1] == "images" && parts[3] == "content":
			return remote, true
		}
		return "", false
	case method == http.MethodPost && len(parts) == 3 && parts[0] == "friend-requests" && (parts[2] == "accept" || parts[2] == "reject"):
		return "/v1/friend-requests/" + parts[1] + "/" + parts[2], true
	case method == http.MethodDelete && len(parts) == 2 && parts[0] == "friends":
		return "/v1/friends/" + parts[1], true
	case method == http.MethodGet && len(parts) == 2 && parts[0] == "groups":
		return "/v1/social-groups/" + parts[1], true
	case method == http.MethodPatch && len(parts) == 2 && parts[0] == "groups":
		return "/v1/social-groups/" + parts[1], true
	case method == http.MethodPost && len(parts) == 3 && parts[0] == "groups" && parts[2] == "invitations":
		return "/v1/social-groups/" + parts[1] + "/invitations", true
	case method == http.MethodDelete && len(parts) == 3 && parts[0] == "groups" && parts[2] == "secretary":
		return "/v1/social-groups/" + parts[1] + "/secretary", true
	case method == http.MethodPost && len(parts) == 3 && parts[0] == "group-invitations" && (parts[2] == "accept" || parts[2] == "reject"):
		return "/v1/social-group-invitations/" + parts[1] + "/" + parts[2], true
	default:
		return "", false
	}
}

func splitSocialPath(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")
	for _, part := range raw {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "%?#") {
			return nil
		}
	}
	return raw
}

func readSocialBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, localSocialBodyLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求内容过大或无效"))
		return nil, false
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}
	return body, true
}

func (s *Server) writeSocialProxyResponse(w http.ResponseWriter, response cloudnode.SocialResponse, err error) {
	if err != nil {
		if errors.Is(err, cloudnode.ErrAccountSessionExpired) {
			writeError(w, http.StatusUnauthorized, fmt.Errorf("在线登录已过期，请重新登录"))
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Errorf("在线好友服务暂时不可用"))
		return
	}
	status := response.Status
	if status < 100 || status > 599 {
		status = http.StatusBadGateway
	}
	contentType := strings.TrimSpace(response.ContentType)
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(response.Body)
}
