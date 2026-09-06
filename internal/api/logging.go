package api

import (
	"bufio"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/logging"
	"nocode_go/internal/observability"
)

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *loggingResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *loggingResponseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func (w *loggingResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *loggingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response writer does not support hijacking")
	}
	return hijacker.Hijack()
}

func withRequestLogging(next http.Handler) http.Handler {
	logger := logging.Component("http")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &loggingResponseWriter{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		if !shouldLogRequest(r, status) {
			return
		}
		attrs := []any{
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", status),
			slog.Int("bytes", recorder.bytes),
			logging.DurationMS(start),
			slog.String("remote_addr", r.RemoteAddr),
		}
		if traceparent := observability.Traceparent(r.Context()); traceparent != "" {
			parts := strings.Split(traceparent, "-")
			if len(parts) == 4 {
				attrs = append(attrs, slog.String("trace_id", parts[1]), slog.String("span_id", parts[2]))
			}
		}
		switch {
		case status >= http.StatusInternalServerError:
			logger.Error("HTTP 请求完成", attrs...)
		case status >= http.StatusBadRequest:
			logger.Warn("HTTP 请求完成", attrs...)
		default:
			logger.Info("HTTP 请求完成", attrs...)
		}
	})
}

func shouldLogRequest(r *http.Request, status int) bool {
	if r.Method == http.MethodOptions || r.URL.Path == "/health" {
		return false
	}
	if strings.HasPrefix(r.URL.Path, "/api") || strings.HasPrefix(r.URL.Path, "/v1") {
		return true
	}
	return status >= http.StatusInternalServerError
}
