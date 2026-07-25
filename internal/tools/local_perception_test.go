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
	if !strings.Contains(result.Content, "摄像头组件不可用") {
		t.Fatalf("content = %q", result.Content)
	}
	if strings.Contains(result.Content, localPerceptionFFmpegPath) {
		t.Fatalf("content should not leak ffmpeg path: %q", result.Content)
	}
}

func TestWindowsCameraCaptureUsesDirectShow(t *testing.T) {
	args := cameraCaptureArgs("windows", `video=@device_pnp_camera`, `C:\Temp\camera.png`)
	if !containsArgSequence(args, "-f", "dshow", "-framerate", "30", "-i", `video=@device_pnp_camera`) {
		t.Fatalf("ffmpeg args = %#v", args)
	}
}

func TestWindowsScreenCaptureUsesSelectedDisplayBounds(t *testing.T) {
	original := windowsDisplayBounds
	windowsDisplayBounds = func(index int) (displayBounds, error) {
		if index != 2 {
			t.Fatalf("display index = %d", index)
		}
		return displayBounds{x: -1920, y: 0, width: 1920, height: 1080}, nil
	}
	defer func() { windowsDisplayBounds = original }()
	args, err := windowsScreenCaptureArgs("2", `C:\Temp\screen.png`)
	if err != nil {
		t.Fatal(err)
	}
	if !containsArgSequence(args, "-f", "gdigrab", "-framerate", "1") ||
		!containsArgSequence(args, "-offset_x", "-1920", "-offset_y", "0", "-video_size", "1920x1080") ||
		!containsArgSequence(args, "-i", "desktop", "-frames:v", "1") {
		t.Fatalf("ffmpeg args = %#v", args)
	}
}

func TestCaptureCameraUsesSupportedAVFoundationFramerate(t *testing.T) {
	ffmpegPath := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(ffmpegPath, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	original := localPerceptionFFmpegPath
	localPerceptionFFmpegPath = ffmpegPath
	defer func() { localPerceptionFFmpegPath = original }()

	var gotArgs []string
	restore := stubLocalPerceptionCommand(t, func(ctx context.Context, name string, args ...string) error {
		gotArgs = append([]string(nil), args...)
		outputPath := args[len(args)-1]
		return os.WriteFile(outputPath, testPNGBytes(t), 0o600)
	})
	defer restore()

	result, err := CaptureCameraTool{}.Execute(context.Background(), Execution{
		Call: domain.ToolCall{ID: "tool-1", Name: "capture_camera"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("result should not be error: %#v", result)
	}
	if !containsArgSequence(gotArgs, "-f", "avfoundation", "-framerate", "30", "-i", "0") {
		t.Fatalf("ffmpeg args = %#v", gotArgs)
	}
}

func stubLocalPerceptionCommand(t *testing.T, fn func(context.Context, string, ...string) error) func() {
	t.Helper()
	original := localPerceptionRunCommand
	localPerceptionRunCommand = fn
	return func() { localPerceptionRunCommand = original }
}

func containsArgSequence(args []string, want ...string) bool {
	for i := 0; i+len(want) <= len(args); i++ {
		match := true
		for j := range want {
			if args[i+j] != want[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgYGD4DwABBAEAghp9vgAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	return data
}
