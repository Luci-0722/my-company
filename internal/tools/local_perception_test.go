package tools

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestCaptureScreenReturnsTransientImageWithoutPersistentPath(t *testing.T) {
	restore := stubLocalPerceptionCommand(t, func(ctx context.Context, name string, args ...string) error {
		outputPath := args[len(args)-1]
		return os.WriteFile(outputPath, testPNGBytes(t), 0o600)
	})
	defer restore()

	result, err := CaptureScreenTool{}.Execute(context.Background(), Execution{
		Call: domain.ToolCall{ID: "tool-1", Name: "capture_screen"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("result should not be error: %#v", result)
	}
	if !strings.Contains(result.Content, "已截取当前屏幕") || !strings.Contains(result.Content, "1x1") {
		t.Fatalf("content = %q", result.Content)
	}
	if strings.Contains(result.Content, os.TempDir()) {
		t.Fatalf("content should not leak temp path: %q", result.Content)
	}
	if !strings.HasPrefix(result.TransientImageURL, "data:image/png;base64,") {
		t.Fatalf("TransientImageURL = %q", result.TransientImageURL)
	}
}

func TestCaptureCameraMissingFFmpegReturnsChineseError(t *testing.T) {
	original := localPerceptionFFmpegPath
	localPerceptionFFmpegPath = filepath.Join(t.TempDir(), "ffmpeg")
	defer func() { localPerceptionFFmpegPath = original }()

	result, err := CaptureCameraTool{}.Execute(context.Background(), Execution{
		Call: domain.ToolCall{ID: "tool-1", Name: "capture_camera"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("result should be error: %#v", result)
	}
	if !strings.Contains(result.Content, "未找到 ffmpeg") {
		t.Fatalf("content = %q", result.Content)
	}
	if strings.Contains(result.Content, localPerceptionFFmpegPath) {
		t.Fatalf("content should not leak ffmpeg path: %q", result.Content)
	}
}

func stubLocalPerceptionCommand(t *testing.T, fn func(context.Context, string, ...string) error) func() {
	t.Helper()
	original := localPerceptionRunCommand
	localPerceptionRunCommand = fn
	return func() { localPerceptionRunCommand = original }
}

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgYGD4DwABBAEAghp9vgAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	return data
}
