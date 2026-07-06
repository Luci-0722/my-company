package tools

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const (
	CaptureScreenToolName = "capture_screen"
	CaptureCameraToolName = "capture_camera"
)

var (
	localPerceptionRunCommand        = runLocalPerceptionCommand
	localPerceptionScreenCapturePath = "/usr/sbin/screencapture"
	localPerceptionFFmpegPath        = "/opt/homebrew/bin/ffmpeg"
)

// CaptureScreenTool 截取当前 macOS 屏幕单帧，并把图片以内存形式交给后续模型调用。
type CaptureScreenTool struct{}

// Spec 返回工具规格。
func (CaptureScreenTool) Spec() Spec {
	return Spec{
		Name:           CaptureScreenToolName,
		Description:    "截取当前 macOS 屏幕单帧，帮助你理解用户当前屏幕正在显示什么。只描述可见内容，不猜测屏幕外信息。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"display": map[string]any{"type": "string", "description": "可选屏幕编号；为空时使用 macOS 默认截屏范围。"},
		}, nil),
	}
}

// Execute 执行工具。
func (CaptureScreenTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if runtime.GOOS != "darwin" {
		return localPerceptionError(exec.Call, "当前本机感知工具第一版只支持 macOS。"), nil
	}
	outputPath, cleanup, err := localPerceptionTempPNG("nocode-screen-*.png")
	if err != nil {
		return localPerceptionError(exec.Call, "创建临时截图文件失败。"), nil
	}
	defer cleanup()

	args := []string{"-x", "-t", "png"}
	if display := strings.TrimSpace(stringArg(exec.Call.Arguments, "display")); display != "" {
		args = append(args, "-D", display)
	}
	args = append(args, outputPath)
	if err := localPerceptionRunCommand(ctx, localPerceptionScreenCapturePath, args...); err != nil {
		return localPerceptionError(exec.Call, "截取屏幕失败，请确认已授予 macOS 屏幕录制权限。"), nil
	}
	return localPerceptionImageResult(exec.Call, outputPath, "已截取当前屏幕")
}

// CaptureCameraTool 通过 ffmpeg/avfoundation 抓拍 macOS 摄像头单帧。
type CaptureCameraTool struct{}

// Spec 返回工具规格。
func (CaptureCameraTool) Spec() Spec {
	return Spec{
		Name:           CaptureCameraToolName,
		Description:    "抓拍当前 macOS 摄像头单帧，帮助你描述用户可见的表情或姿态。只描述画面可见现象，不做身份识别、健康诊断或真实情绪断言。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"device": map[string]any{"type": "string", "description": "可选 avfoundation 摄像头设备编号或名称；为空或 default 时使用默认摄像头。"},
		}, nil),
	}
}

// Execute 执行工具。
func (CaptureCameraTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if runtime.GOOS != "darwin" {
		return localPerceptionError(exec.Call, "当前本机感知工具第一版只支持 macOS。"), nil
	}
	if _, err := os.Stat(localPerceptionFFmpegPath); err != nil {
		return localPerceptionError(exec.Call, "未找到 ffmpeg，请先安装 ffmpeg 后再使用摄像头抓拍。"), nil
	}
	outputPath, cleanup, err := localPerceptionTempPNG("nocode-camera-*.png")
	if err != nil {
		return localPerceptionError(exec.Call, "创建临时摄像头图片文件失败。"), nil
	}
	defer cleanup()

	device := strings.TrimSpace(stringArg(exec.Call.Arguments, "device"))
	if device == "" || device == "default" {
		device = "0"
	}
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", "avfoundation",
		"-framerate", "30",
		"-i", device,
		"-frames:v", "1",
		outputPath,
	}
	if err := localPerceptionRunCommand(ctx, localPerceptionFFmpegPath, args...); err != nil {
		return localPerceptionError(exec.Call, "摄像头抓拍失败，请确认摄像头可用且已授予 macOS 摄像头权限。"), nil
	}
	return localPerceptionImageResult(exec.Call, outputPath, "已通过摄像头抓拍当前画面")
}

func runLocalPerceptionCommand(ctx context.Context, name string, args ...string) error {
	runCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	command := exec.CommandContext(runCtx, name, args...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if runCtx.Err() != nil {
			return fmt.Errorf("命令执行超时")
		}
		return fmt.Errorf("命令执行失败")
	}
	return nil
}

func localPerceptionTempPNG(pattern string) (string, func(), error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", func() {}, err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", func() {}, err
	}
	return path, func() { _ = os.Remove(path) }, nil
}

func localPerceptionImageResult(call domain.ToolCall, path string, prefix string) (domain.ToolResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return localPerceptionError(call, "读取采集图片失败。"), nil
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return localPerceptionError(call, "采集结果不是有效的 PNG 图片。"), nil
	}
	return domain.ToolResult{
		ToolCallID:        call.ID,
		Name:              call.Name,
		Content:           fmt.Sprintf("%s，尺寸 %dx%d，图片已交给模型分析。", prefix, config.Width, config.Height),
		TransientImageURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(data),
	}, nil
}

func localPerceptionError(call domain.ToolCall, message string) domain.ToolResult {
	return domain.ToolResult{
		ToolCallID: call.ID,
		Name:       call.Name,
		Content:    message,
		IsError:    true,
	}
}
