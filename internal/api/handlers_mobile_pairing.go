package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

const mobilePairingPayloadType = "nocode.mobile.secretary.pairing"

type mobilePairingResponse struct {
	Enabled   bool   `json:"enabled"`
	ServerURL string `json:"serverUrl,omitempty"`
	Payload   string `json:"payload,omitempty"`
	QRURL     string `json:"qrUrl,omitempty"`
	Message   string `json:"message,omitempty"`
}

type mobilePairingPayload struct {
	Type        string `json:"type"`
	Version     int    `json:"version"`
	ServerURL   string `json:"serverURL"`
	MobileToken string `json:"mobileToken"`
}

// handleMobilePairing 返回手机 App 扫码连接所需的二维码。
func (s *Server) handleMobilePairing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, fmt.Errorf("请求方法不支持"))
		return
	}
	if strings.TrimSpace(s.mobileAccessToken) == "" {
		writeJSON(w, http.StatusOK, mobilePairingResponse{
			Enabled: false,
			Message: "手机访问尚未启用，请先配置 NOCODE_MOBILE_ACCESS_TOKEN。",
		})
		return
	}
	serverURL, message := s.mobilePairingServerURL()
	if serverURL == "" {
		writeJSON(w, http.StatusOK, mobilePairingResponse{
			Enabled: false,
			Message: message,
		})
		return
	}
	payloadBytes, err := json.Marshal(mobilePairingPayload{
		Type:        mobilePairingPayloadType,
		Version:     1,
		ServerURL:   serverURL,
		MobileToken: strings.TrimSpace(s.mobileAccessToken),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("生成手机连接信息失败"))
		return
	}
	qr, err := qrcode.Encode(string(payloadBytes), qrcode.Medium, 280)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("生成手机连接二维码失败"))
		return
	}
	writeJSON(w, http.StatusOK, mobilePairingResponse{
		Enabled:   true,
		ServerURL: serverURL,
		Payload:   string(payloadBytes),
		QRURL:     "data:image/png;base64," + base64.StdEncoding.EncodeToString(qr),
		Message:   message,
	})
}

func (s *Server) mobilePairingServerURL() (string, string) {
	if publicURL := normalizeMobilePublicURL(s.mobilePublicURL); publicURL != "" {
		return publicURL, "正在使用固定公网地址。"
	}

	port := strings.TrimSpace(s.mobilePort)
	if port == "" {
		port = "8766"
	}
	host := strings.TrimSpace(s.mobileHost)
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		ip := firstPrivateIPv4()
		if ip == "" {
			return "", "未找到可供 iPhone 访问的局域网地址；可以配置 NOCODE_MOBILE_PUBLIC_URL 后再生成二维码。"
		}
		return "http://" + net.JoinHostPort(ip, port), "正在使用局域网地址，请确保 iPhone 和 Mac 在同一网络。"
	}
	if host == "127.0.0.1" || strings.EqualFold(host, "localhost") || host == "::1" || host == "[::1]" {
		return "", "手机入口当前只监听本机回环地址；局域网扫码请用 NOCODE_MOBILE_HOST=0.0.0.0 启动，公网访问请配置 NOCODE_MOBILE_PUBLIC_URL。"
	}
	return "http://" + net.JoinHostPort(strings.Trim(host, "[]"), port), "正在使用自定义手机入口地址。"
}

func normalizeMobilePublicURL(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.Path = strings.TrimRight(parsed.EscapedPath(), "/")
	return parsed.String()
}

func firstPrivateIPv4() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			prefix, ok := address.(*net.IPNet)
			if !ok {
				continue
			}
			ip := prefix.IP.To4()
			if ip == nil || !isPrivateIPv4(ip) {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

func isPrivateIPv4(ip net.IP) bool {
	return ip[0] == 10 ||
		(ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127) ||
		(ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) ||
		(ip[0] == 192 && ip[1] == 168)
}
