package api

import (
	"fmt"
	"net/http"

	"nocode_go/internal/clipboardfiles"
)

const (
	desktopClipboardHeader = "X-MyCompany-Desktop"
	desktopClipboardValue  = "clipboard-files"
)

// handleDesktopClipboardFiles 只向主前端返回 Finder 或资源管理器提供的本地路径。
func (s *Server) handleDesktopClipboardFiles(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(desktopClipboardHeader) != desktopClipboardValue {
		writeError(w, http.StatusForbidden, fmt.Errorf("该接口仅供桌面主界面使用"))
		return
	}
	reader := s.clipboardFiles
	if reader == nil || !reader.Supported() {
		writeJSON(w, http.StatusOK, map[string]any{"supported": false, "files": []clipboardfiles.FileReference{}})
		return
	}
	files, err := clipboardfiles.Collect(reader)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"supported": true, "files": files})
}
