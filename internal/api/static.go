package api

import (
	"io/fs"
	"net/http"
	"strings"
)

// registerStaticRoutes 注册内嵌前端静态资源路由。
func (s *Server) registerStaticRoutes(mux *http.ServeMux) {
	if s.staticFiles == nil {
		return
	}
	mux.HandleFunc("GET /", s.handleStatic)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api") || strings.HasPrefix(r.URL.Path, "/v1") {
		http.NotFound(w, r)
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}

	if stat, err := fs.Stat(s.staticFiles, name); err == nil && !stat.IsDir() {
		http.ServeFileFS(w, r, s.staticFiles, name)
		return
	}

	if _, err := fs.Stat(s.staticFiles, "index.html"); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, s.staticFiles, "index.html")
}

func (s *Server) handleMobileSecretaryAvatar(w http.ResponseWriter, r *http.Request) {
	if s.staticFiles == nil {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	stat, err := fs.Stat(s.staticFiles, name)
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, s.staticFiles, name)
}
