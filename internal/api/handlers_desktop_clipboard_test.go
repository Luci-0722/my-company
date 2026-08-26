package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
)

type fakeClipboardReader struct {
	supported bool
	paths     []string
	err       error
}

func (reader fakeClipboardReader) Supported() bool { return reader.supported }
func (reader fakeClipboardReader) ReadPaths() ([]string, error) {
	return reader.paths, reader.err
}

func desktopClipboardRequest(handler http.Handler, withHeader bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/desktop/clipboard-files", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	if withHeader {
		request.Header.Set(desktopClipboardHeader, desktopClipboardValue)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestDesktopClipboardFilesRequiresMainFrontendHeader(t *testing.T) {
	server := NewServer(store.NewMemoryStore(), events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	response := desktopClipboardRequest(server.Routes(), false)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "仅供桌面主界面") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	preflight := httptest.NewRequest(http.MethodOptions, "/api/desktop/clipboard-files", nil)
	preflight.Header.Set("Origin", "https://example.com")
	preflight.Header.Set("Access-Control-Request-Headers", desktopClipboardHeader)
	preflightResponse := httptest.NewRecorder()
	server.Routes().ServeHTTP(preflightResponse, preflight)
	if strings.Contains(strings.ToLower(preflightResponse.Header().Get("Access-Control-Allow-Headers")), strings.ToLower(desktopClipboardHeader)) {
		t.Fatalf("跨站预检不应允许桌面专用请求头: %#v", preflightResponse.Header())
	}
}

func TestDesktopClipboardFilesReturnsFilteredReferences(t *testing.T) {
	directory := t.TempDir()
	filePath := filepath.Join(directory, "计划 文档.md")
	if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := NewServer(store.NewMemoryStore(), events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	server.SetClipboardFileReader(fakeClipboardReader{supported: true, paths: []string{filePath, filePath, directory}})
	response := desktopClipboardRequest(server.Routes(), true)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `"supported":true`) || strings.Count(body, `"type":"local_file"`) != 1 || !strings.Contains(body, `"sizeBytes":5`) {
		t.Fatalf("body=%s", body)
	}
}

func TestDesktopClipboardFilesReportsUnsupportedAndBusyClipboard(t *testing.T) {
	server := NewServer(store.NewMemoryStore(), events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	server.SetClipboardFileReader(fakeClipboardReader{supported: false})
	unsupported := desktopClipboardRequest(server.Routes(), true)
	if unsupported.Code != http.StatusOK || !strings.Contains(unsupported.Body.String(), `"supported":false`) {
		t.Fatalf("unsupported=%s", unsupported.Body.String())
	}
	server.SetClipboardFileReader(fakeClipboardReader{supported: true, err: errors.New("clipboard busy")})
	busy := desktopClipboardRequest(server.Routes(), true)
	if busy.Code != http.StatusServiceUnavailable || !strings.Contains(busy.Body.String(), "clipboard busy") {
		t.Fatalf("status=%d body=%s", busy.Code, busy.Body.String())
	}
}
