package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nocode_go/internal/logging"
)

func TestWithRequestLoggingRecordsAPIRequest(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	logging.Setup(logging.Config{Level: "info", Format: "json", Writer: &out})
	defer slog.SetDefault(old)

	handler := withRequestLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/things", nil))

	text := out.String()
	for _, want := range []string{`"component":"http"`, `"method":"POST"`, `"path":"/api/things"`, `"status":201`, `"bytes":2`} {
		if !strings.Contains(text, want) {
			t.Fatalf("log missing %s: %s", want, text)
		}
	}
}

func TestWithRequestLoggingSkipsHealth(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	logging.Setup(logging.Config{Level: "info", Format: "json", Writer: &out})
	defer slog.SetDefault(old)

	handler := withRequestLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))

	if out.Len() != 0 {
		t.Fatalf("health request should not be logged: %s", out.String())
	}
}
