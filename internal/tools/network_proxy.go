package tools

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

type restrictedNetworkProxy struct {
	server      *http.Server
	listener    net.Listener
	domains     []string
	proxy       domain.ProxySettings
	once        sync.Once
	mu          sync.Mutex
	connections map[net.Conn]struct{}
	closing     bool
}

func startRestrictedNetworkProxy(ctx context.Context, domains []string, proxy domain.ProxySettings) (*restrictedNetworkProxy, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("启动受限网络代理失败: %w", err)
	}
	item := &restrictedNetworkProxy{
		listener: listener, domains: append([]string(nil), domains...), proxy: proxy,
		connections: make(map[net.Conn]struct{}),
	}
	item.server = &http.Server{Handler: item, ReadHeaderTimeout: 15 * time.Second}
	go func() {
		_ = item.server.Serve(listener)
	}()
	go func() {
		<-ctx.Done()
		item.Close()
	}()
	return item, nil
}

func (p *restrictedNetworkProxy) URL() string {
	if p == nil || p.listener == nil {
		return ""
	}
	return "http://" + p.listener.Addr().String()
}

func (p *restrictedNetworkProxy) Port() string {
	if p == nil || p.listener == nil {
		return ""
	}
	_, port, _ := net.SplitHostPort(p.listener.Addr().String())
	return port
}

func (p *restrictedNetworkProxy) Close() {
	if p == nil {
		return
	}
	p.once.Do(func() {
		p.mu.Lock()
		p.closing = true
		connections := make([]net.Conn, 0, len(p.connections))
		for connection := range p.connections {
			connections = append(connections, connection)
		}
		p.mu.Unlock()
		_ = p.server.Close()
		_ = p.listener.Close()
		for _, connection := range connections {
			_ = connection.Close()
		}
	})
}

func (p *restrictedNetworkProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Hostname()
	if host == "" {
		host = requestHostname(r.Host)
	}
	if !p.allows(host) {
		http.Error(w, "目标域名未获得授权", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodConnect {
		p.serveConnect(w, r)
		return
	}
	p.serveHTTP(w, r)
}

func (p *restrictedNetworkProxy) allows(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, allowed := range p.domains {
		if domainPermissionMatches(allowed, host) {
			return true
		}
	}
	return false
}

func (p *restrictedNetworkProxy) serveHTTP(w http.ResponseWriter, r *http.Request) {
	request := r.Clone(r.Context())
	request.RequestURI = ""
	request.Header.Del("Proxy-Authorization")
	transport := &http.Transport{
		Proxy:                 p.upstreamProxy,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	defer transport.CloseIdleConnections()
	response, err := transport.RoundTrip(request)
	if err != nil {
		http.Error(w, "连接目标失败", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	copyHeader(w.Header(), response.Header)
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}

func (p *restrictedNetworkProxy) serveConnect(w http.ResponseWriter, r *http.Request) {
	serverConn, err := p.dialConnectTarget(r.Context(), r.Host)
	if err != nil {
		http.Error(w, "连接目标失败", http.StatusBadGateway)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		serverConn.Close()
		http.Error(w, "当前连接不支持隧道", http.StatusInternalServerError)
		return
	}
	clientConn, buffered, err := hijacker.Hijack()
	if err != nil {
		serverConn.Close()
		return
	}
	_, _ = buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
	_ = buffered.Flush()
	if !p.trackConnections(clientConn, serverConn) {
		return
	}
	go p.proxyCopy(clientConn, serverConn)
	go p.proxyCopy(serverConn, clientConn)
}

func (p *restrictedNetworkProxy) trackConnections(connections ...net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closing {
		for _, connection := range connections {
			_ = connection.Close()
		}
		return false
	}
	for _, connection := range connections {
		p.connections[connection] = struct{}{}
	}
	return true
}

func (p *restrictedNetworkProxy) proxyCopy(destination net.Conn, source net.Conn) {
	defer destination.Close()
	defer source.Close()
	defer p.forgetConnections(destination, source)
	_, _ = io.Copy(destination, source)
}

func (p *restrictedNetworkProxy) forgetConnections(connections ...net.Conn) {
	p.mu.Lock()
	for _, connection := range connections {
		delete(p.connections, connection)
	}
	p.mu.Unlock()
}

func (p *restrictedNetworkProxy) upstreamProxy(request *http.Request) (*url.URL, error) {
	value := strings.TrimSpace(p.proxy.HTTP)
	if request.URL.Scheme == "https" && strings.TrimSpace(p.proxy.HTTPS) != "" {
		value = strings.TrimSpace(p.proxy.HTTPS)
	}
	if value == "" {
		return nil, nil
	}
	return url.Parse(value)
}

func (p *restrictedNetworkProxy) dialConnectTarget(ctx context.Context, target string) (net.Conn, error) {
	if _, _, err := net.SplitHostPort(target); err != nil {
		target = net.JoinHostPort(target, "443")
	}
	upstream := strings.TrimSpace(p.proxy.HTTPS)
	if upstream == "" {
		upstream = strings.TrimSpace(p.proxy.HTTP)
	}
	if upstream == "" {
		return (&net.Dialer{}).DialContext(ctx, "tcp", target)
	}
	proxyURL, err := url.Parse(upstream)
	if err != nil {
		return nil, err
	}
	proxyAddress := proxyURL.Host
	if _, _, err := net.SplitHostPort(proxyAddress); err != nil {
		proxyAddress = net.JoinHostPort(proxyAddress, "80")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", proxyAddress)
	if err != nil {
		return nil, err
	}
	request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: make(http.Header)}
	if proxyURL.User != nil {
		password, _ := proxyURL.User.Password()
		token := base64.StdEncoding.EncodeToString([]byte(proxyURL.User.Username() + ":" + password))
		request.Header.Set("Proxy-Authorization", "Basic "+token)
	}
	if err := request.WriteProxy(conn); err != nil {
		conn.Close()
		return nil, err
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		conn.Close()
		return nil, err
	}
	_ = response.Body.Close()
	if response.StatusCode/100 != 2 {
		conn.Close()
		return nil, fmt.Errorf("上游代理拒绝连接")
	}
	if reader.Buffered() > 0 {
		return &bufferedNetworkConn{Conn: conn, reader: reader}, nil
	}
	return conn, nil
}

type bufferedNetworkConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedNetworkConn) Read(buffer []byte) (int, error) {
	return c.reader.Read(buffer)
}

func requestHostname(value string) string {
	if host, _, err := net.SplitHostPort(value); err == nil {
		return host
	}
	return strings.Trim(value, "[]")
}

func copyHeader(destination http.Header, source http.Header) {
	for key, values := range source {
		for _, value := range values {
			destination.Add(key, value)
		}
	}
}
