package api

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"nocode_go/internal/cloudnode"

	qrcode "github.com/skip2/go-qrcode"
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
	case r.Method == http.MethodGet && localPath == "/card-qr":
		status, err := s.cloudNodeManager.AccountStatus()
		friendCode, _ := status.Profile["friend_code"].(string)
		if err != nil || !status.LoggedIn || strings.TrimSpace(friendCode) == "" {
			writeError(w, http.StatusUnauthorized, fmt.Errorf("请先登录在线账号"))
			return
		}
		image, err := qrcode.Encode("my-company://friends/add?code="+friendCode, qrcode.Medium, 256)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("生成好友二维码失败"))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(image)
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
	if len(parts) == 3 && parts[0] == "friends" && parts[2] == "messages" && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
		s.handleLocalFriendMessages(w, r, parts[1])
		return
	}

	remotePath, allowed := socialProxyPath(r.Method, localPath)
	if !allowed {
		writeError(w, http.StatusNotFound, fmt.Errorf("在线好友能力不存在"))
		return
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
	s.writeSocialProxyResponse(w, response, err)
}

func socialProxyPath(method, localPath string) (string, bool) {
	exact := map[string]map[string]string{
		http.MethodGet: {
			"/companies":           "/v1/companies",
			"/profile":             "/v1/me/profile",
			"/friend-requests":     "/v1/friend-requests",
			"/friends":             "/v1/friends",
			"/visitable-companies": "/v1/visitable-companies",
			"/visitor-invitations": "/v1/visitor-invitations",
		},
		http.MethodPatch: {
			"/profile": "/v1/me/profile",
		},
		http.MethodPost: {
			"/friend-code/reset": "/v1/me/friend-code/reset",
			"/friend-requests":   "/v1/friend-requests",
		},
	}
	if path := exact[method][localPath]; path != "" {
		return path, true
	}
	parts := splitSocialPath(localPath)
	switch {
	case method == http.MethodPost && len(parts) == 3 && parts[0] == "friend-requests" && (parts[2] == "accept" || parts[2] == "reject"):
		return "/v1/friend-requests/" + parts[1] + "/" + parts[2], true
	case method == http.MethodDelete && len(parts) == 2 && parts[0] == "friends":
		return "/v1/friends/" + parts[1], true
	case method == http.MethodPost && len(parts) == 4 && parts[0] == "companies" && parts[2] == "visitor-invitations":
		return "/v1/companies/" + parts[1] + "/visitor-invitations/" + parts[3], true
	case method == http.MethodPost && len(parts) == 3 && parts[0] == "visitor-invitations" && (parts[2] == "accept" || parts[2] == "reject"):
		return "/v1/visitor-invitations/" + parts[1] + "/" + parts[2], true
	case method == http.MethodGet && len(parts) == 3 && parts[0] == "companies" && parts[2] == "visitor-grants":
		return "/v1/companies/" + parts[1] + "/visitor-grants", true
	case (method == http.MethodGet || method == http.MethodPut) && len(parts) == 3 && parts[0] == "companies" && parts[2] == "visitor-reception":
		return "/v1/companies/" + parts[1] + "/visitor-reception", true
	case (method == http.MethodPut || method == http.MethodDelete) && len(parts) == 4 && parts[0] == "companies" && parts[2] == "visitor-grants":
		return "/v1/companies/" + parts[1] + "/visitor-grants/" + parts[3], true
	case method == http.MethodGet && len(parts) == 4 && parts[0] == "visitor" && parts[1] == "companies" && parts[3] == "snapshot":
		return "/v1/visitor/companies/" + parts[2] + "/snapshot", true
	case (method == http.MethodPost || method == http.MethodDelete) && len(parts) == 4 && parts[0] == "visitor" && parts[1] == "companies" && parts[3] == "presence":
		return "/v1/visitor/companies/" + parts[2] + "/presence", true
	case method == http.MethodGet && len(parts) == 5 && parts[0] == "visitor" && parts[1] == "companies" && parts[3] == "conversations":
		return "/v1/visitor/companies/" + parts[2] + "/conversations/" + parts[4], true
	case method == http.MethodPost && len(parts) == 8 && parts[0] == "visitor" && parts[1] == "companies" &&
		parts[3] == "conversations" && parts[5] == "targets" && parts[7] == "messages":
		return "/v1/visitor/companies/" + parts[2] + "/conversations/" + parts[4] + "/targets/" + parts[6] + "/messages", true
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
