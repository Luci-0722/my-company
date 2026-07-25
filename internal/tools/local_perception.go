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
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/audioio"
	"nocode_go/internal/domain"
)

const (
	CaptureScreenToolName = "capture_screen"
	CaptureCameraToolName = "capture_camera"
)

var (
	localPerceptionRunCommand        = runLocalPerceptionCommand
	localPerceptionScreenCapturePath = "/usr/sbin/screencapture"
	localPerceptionFFmpegPath        = ""
	windowsDisplayBounds             = func(int) (displayBounds, error) {
		return displayBounds{}, fmt.Errorf("当前系统暂不支持 Windows 显示器枚举")
	}
)

type displayBounds struct {
	x      int
	y      int
	width  int
	height int
}

// CaptureScreenTool 截取当前电脑屏幕单帧，并把图片以内存形式交给后续模型调用。
type CaptureScreenTool struct{}

// Spec 返回工具规格。
func (CaptureScreenTool) Spec() Spec {
	return Spec{
		Name:           CaptureScreenToolName,
		Description:    "截取当前电脑屏幕单帧，帮助你理解用户当前屏幕正在显示什么。只描述可见内容，不猜测屏幕外信息。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"display": map[string]any{"type": "string", "description": "可选屏幕编号；为空时截取默认范围。"},
		}, nil),
	}
}

// Execute 执行工具。
func (CaptureScreenTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return localPerceptionError(exec.Call, "当前系统暂不支持屏幕截取。"), nil
	}
	outputPath, cleanup, err := localPerceptionTempPNG("nocode-screen-*.png")
	if err != nil {
		return localPerceptionError(exec.Call, "创建临时截图文件失败。"), nil
	}
	defer cleanup()

	display := strings.TrimSpace(stringArg(exec.Call.Arguments, "display"))
	if runtime.GOOS == "darwin" {
		args := []string{"-x", "-t", "png"}
		if display != "" {
			args = append(args, "-D", display)
		}
		args = append(args, outputPath)
		if err := localPerceptionRunCommand(ctx, localPerceptionScreenCapturePath, args...); err != nil {
			return localPerceptionError(exec.Call, "截取屏幕失败，请确认已授予屏幕录制权限。"), nil
		}
		return localPerceptionImageResult(exec.Call, outputPath, "已截取当前屏幕")
	}

	ffmpegPath, err := audioio.ResolveFFmpegPath(localPerceptionFFmpegPath)
	if err != nil {
		return localPerceptionError(exec.Call, "屏幕截取组件不可用，请重新安装 My Company。"), nil
	}
	args, err := windowsScreenCaptureArgs(display, outputPath)
	if err != nil {
		return localPerceptionError(exec.Call, "屏幕编号不可用，请选择当前存在的显示器。"), nil
	}
	if err := localPerceptionRunCommand(ctx, ffmpegPath, args...); err != nil {
		return localPerceptionError(exec.Call, "截取屏幕失败，请确认屏幕当前可用。"), nil
	}
	return localPerceptionImageResult(exec.Call, outputPath, "已截取当前屏幕")
}

// CaptureCameraTool 通过 FFmpeg 抓拍当前电脑摄像头单帧。
type CaptureCameraTool struct{}

// Spec 返回工具规格。
func (CaptureCameraTool) Spec() Spec {
	return Spec{
		Name:           CaptureCameraToolName,
		Description:    "抓拍当前电脑摄像头单帧，帮助你描述用户可见的表情或姿态。只描述画面可见现象，不做身份识别、健康诊断或真实情绪断言。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"device": map[string]any{"type": "string", "description": "可选摄像头设备编号、ID 或名称；为空或 default 时使用默认摄像头。"},
		}, nil),
	}
}

// Execute 执行工具。
func (CaptureCameraTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return localPerceptionError(exec.Call, "当前系统暂不支持摄像头抓拍。"), nil
	}
	ffmpegPath, err := audioio.ResolveFFmpegPath(localPerceptionFFmpegPath)
	if err != nil {
		return localPerceptionError(exec.Call, "摄像头组件不可用，请重新安装 My Company。"), nil
	}
	outputPath, cleanup, err := localPerceptionTempPNG("nocode-camera-*.png")
	if err != nil {
		return localPerceptionError(exec.Call, "创建临时摄像头图片文件失败。"), nil
	}
	defer cleanup()

	device := strings.TrimSpace(stringArg(exec.Call.Arguments, "device"))
	if runtime.GOOS == "windows" {
		device, err = (audioio.Catalog{FFmpegPath: ffmpegPath}).ResolveVideoInput(ctx, device)
		if err != nil {
			return localPerceptionError(exec.Call, "没有找到可用的摄像头，请检查设备连接和系统权限。"), nil
		}
	}
	args := cameraCaptureArgs(runtime.GOOS, device, outputPath)
	if err := localPerceptionRunCommand(ctx, ffmpegPath, args...); err != nil {
		return localPerceptionError(exec.Call, "摄像头抓拍失败，请确认摄像头可用且已授予摄像头权限。"), nil
	}
	return localPerceptionImageResult(exec.Call, outputPath, "已通过摄像头抓拍当前画面")
}

func cameraCaptureArgs(goos string, device string, outputPath string) []string {
	inputFormat := "avfoundation"
	if device == "" || device == "default" {
		device = "0"
	}
	if goos == "windows" {
		inputFormat = "dshow"
	}
	return []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", inputFormat,
		"-framerate", "30",
		"-i", device,
		"-frames:v", "1",
		outputPath,
	}
}

func windowsScreenCaptureArgs(display string, outputPath string) ([]string, error) {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", "gdigrab",
		"-framerate", "1",
	}
	if strings.TrimSpace(display) != "" {
		index, err := strconv.Atoi(strings.TrimSpace(display))
		if err != nil || index < 1 {
			return nil, fmt.Errorf("屏幕编号不正确")
		}
		bounds, err := windowsDisplayBounds(index)
		if err != nil {
			return nil, err
		}
		args = append(args,
			"-offset_x", strconv.Itoa(bounds.x),
			"-offset_y", strconv.Itoa(bounds.y),
			"-video_size", fmt.Sprintf("%dx%d", bounds.width, bounds.height),
		)
	}
	return append(args, "-i", "desktop", "-frames:v", "1", outputPath), nil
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
