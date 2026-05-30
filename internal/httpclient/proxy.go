package httpclient

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

// New 创建会使用应用内代理设置的 HTTP client。
func New(proxy domain.ProxySettings, timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxyFunc(proxy)
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

func proxyFunc(settings domain.ProxySettings) func(*http.Request) (*url.URL, error) {
	return func(request *http.Request) (*url.URL, error) {
		if request == nil || request.URL == nil || noProxyMatch(request.URL.Hostname(), settings.NoProxy) {
			return nil, nil
		}
		raw := proxyURLForScheme(settings, request.URL.Scheme)
		if raw == "" {
			return http.ProxyFromEnvironment(request)
		}
		return url.Parse(raw)
	}
}

func proxyURLForScheme(settings domain.ProxySettings, scheme string) string {
	httpProxy := strings.TrimSpace(settings.HTTP)
	httpsProxy := strings.TrimSpace(settings.HTTPS)
	if scheme == "https" {
		if httpsProxy != "" {
			return httpsProxy
		}
		return httpProxy
	}
	if httpProxy != "" {
		return httpProxy
	}
	return httpsProxy
}

func noProxyMatch(host string, rules []string) bool {
	host = strings.ToLower(strings.TrimSpace(trimPort(host)))
	if host == "" {
		return false
	}
	for _, rule := range rules {
		rule = strings.ToLower(strings.TrimSpace(rule))
		if rule == "" {
			continue
		}
		if rule == "*" || rule == host {
			return true
		}
		if strings.HasPrefix(rule, ".") && strings.HasSuffix(host, rule) {
			return true
		}
		if strings.HasPrefix(rule, "*.") && strings.HasSuffix(host, strings.TrimPrefix(rule, "*")) {
			return true
		}
	}
	return false
}

func trimPort(host string) string {
	if withoutPort, _, err := net.SplitHostPort(host); err == nil {
		return withoutPort
	}
	return host
}
