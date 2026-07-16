package audioio

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const (
	defaultFFmpegPath = "/opt/homebrew/bin/ffmpeg"

	inputDevicePrefix  = "avfoundation:"
	outputDevicePrefix = "audiotoolbox:"
)

var (
	// ErrFFmpegNotFound 表示当前电脑没有找到可执行的 FFmpeg。
	ErrFFmpegNotFound = errors.New("ffmpeg not found")
	// ErrDeviceNotFound 表示已配置的音频设备当前不可用。
	ErrDeviceNotFound = errors.New("audio device not found")

	deviceLinePattern = regexp.MustCompile(`\]\s+\[(\d+)\]\s+(.+)$`)
)

// Device 描述可供设置页选择的本机音频设备。
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Devices 汇总本机可用的录音输入和播放输出设备。
type Devices struct {
	Inputs  []Device `json:"inputs"`
	Outputs []Device `json:"outputs"`
}

// ResolvedInput 是解析到当前 AVFoundation 索引的输入设备。
type ResolvedInput struct {
	ID        string
	Name      string
	Index     int
	Specifier string
}

// ResolvedOutput 是解析到当前 AudioToolbox 索引的输出设备。
type ResolvedOutput struct {
	ID    string
	Name  string
	UID   string
	Index int
}

// CommandRunner 执行一个短生命周期 FFmpeg 命令并返回合并输出。
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Catalog 通过 FFmpeg 枚举和解析 macOS 音频设备。
type Catalog struct {
	FFmpegPath string
	RunCommand CommandRunner
}

// List 返回当前可用的输入和输出设备。
func (c Catalog) List(ctx context.Context) (Devices, error) {
	if runtime.GOOS != "darwin" {
		return Devices{}, fmt.Errorf("当前系统暂不支持本机音频设备选择")
	}
	path, err := c.ffmpegPath()
	if err != nil {
		return Devices{}, err
	}
	inputs, err := c.listInputs(ctx, path)
	if err != nil {
		return Devices{}, err
	}
	outputs, err := c.listOutputs(ctx, path)
	if err != nil {
		return Devices{}, err
	}
	return Devices{Inputs: inputs, Outputs: outputs}, nil
}

// ResolveInput 把持久化输入设备 ID 解析为当前 AVFoundation 索引。
func (c Catalog) ResolveInput(ctx context.Context, id string) (ResolvedInput, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ResolvedInput{Name: "系统默认输入", Index: 0, Specifier: ":0"}, nil
	}
	path, err := c.ffmpegPath()
	if err != nil {
		return ResolvedInput{}, err
	}
	devices, err := c.listInputs(ctx, path)
	if err != nil {
		return ResolvedInput{}, err
	}
	for _, device := range devices {
		if device.ID != id {
			continue
		}
		index, err := inputDeviceIndex(device.ID, devices)
		if err != nil {
			return ResolvedInput{}, err
		}
		return ResolvedInput{
			ID:        device.ID,
			Name:      device.Name,
			Index:     index,
			Specifier: ":" + strconv.Itoa(index),
		}, nil
	}
	return ResolvedInput{}, ErrDeviceNotFound
}

// ResolveOutput 把持久化输出设备 UID 解析为当前 AudioToolbox 索引。
func (c Catalog) ResolveOutput(ctx context.Context, id string) (ResolvedOutput, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ResolvedOutput{Name: "系统默认输出", Index: -1}, nil
	}
	path, err := c.ffmpegPath()
	if err != nil {
		return ResolvedOutput{}, err
	}
	outputs, err := c.outputEntries(ctx, path)
	if err != nil {
		return ResolvedOutput{}, err
	}
	for _, output := range outputs {
		if output.device.ID == id && c.outputAvailable(ctx, path, output.index) {
			return ResolvedOutput{
				ID:    output.device.ID,
				Name:  output.device.Name,
				UID:   output.uid,
				Index: output.index,
			}, nil
		}
	}
	return ResolvedOutput{}, ErrDeviceNotFound
}

func (c Catalog) listInputs(ctx context.Context, path string) ([]Device, error) {
	output, runErr := c.run(ctx, path,
		"-hide_banner",
		"-f", "avfoundation",
		"-list_devices", "true",
		"-i", "",
	)
	devices := parseInputDevices(string(output))
	if len(devices) == 0 {
		if runErr != nil {
			return nil, fmt.Errorf("枚举录音输入设备失败")
		}
		return nil, fmt.Errorf("没有发现可用的录音输入设备")
	}
	return devices, nil
}

func (c Catalog) listOutputs(ctx context.Context, path string) ([]Device, error) {
	entries, err := c.outputEntries(ctx, path)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(entries))
	for _, entry := range entries {
		if c.outputAvailable(ctx, path, entry.index) {
			devices = append(devices, entry.device)
		}
	}
	if len(devices) == 0 {
		return nil, fmt.Errorf("没有发现可用的语音输出设备")
	}
	return devices, nil
}

type outputEntry struct {
	device Device
	uid    string
	index  int
}

func (c Catalog) outputEntries(ctx context.Context, path string) ([]outputEntry, error) {
	output, runErr := c.run(ctx, path,
		"-hide_banner",
		"-f", "lavfi",
		"-i", "anullsrc=r=24000:cl=mono",
		"-t", "0.001",
		"-f", "audiotoolbox",
		"-list_devices", "true",
		"-",
	)
	entries := parseOutputDevices(string(output))
	if len(entries) == 0 {
		if runErr != nil {
			return nil, fmt.Errorf("枚举语音输出设备失败")
		}
		return nil, fmt.Errorf("没有发现可用的语音输出设备")
	}
	return entries, nil
}

func (c Catalog) outputAvailable(ctx context.Context, path string, index int) bool {
	_, err := c.run(ctx, path,
		"-hide_banner",
		"-loglevel", "error",
		"-f", "lavfi",
		"-i", "anullsrc=r=24000:cl=mono",
		"-t", "0.001",
		"-f", "audiotoolbox",
		"-audio_device_index", strconv.Itoa(index),
		"-",
	)
	return err == nil
}

func (c Catalog) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if c.RunCommand != nil {
		return c.RunCommand(ctx, name, args...)
	}
	command := exec.CommandContext(ctx, name, args...)
	return command.CombinedOutput()
}

func (c Catalog) ffmpegPath() (string, error) {
	if path := strings.TrimSpace(c.FFmpegPath); path != "" {
		if c.RunCommand != nil {
			return path, nil
		}
	}
	return ResolveFFmpegPath(c.FFmpegPath)
}

// ResolveFFmpegPath 按显式配置、环境变量、PATH 和 Homebrew 默认位置查找 FFmpeg。
func ResolveFFmpegPath(configured string) (string, error) {
	if path := strings.TrimSpace(configured); path != "" {
		if executableFile(path) {
			return path, nil
		}
		return "", ErrFFmpegNotFound
	}
	if path := strings.TrimSpace(os.Getenv("NOCODE_FFMPEG_PATH")); path != "" {
		if executableFile(path) {
			return path, nil
		}
		return "", ErrFFmpegNotFound
	}
	if path, err := exec.LookPath("ffmpeg"); err == nil && executableFile(path) {
		return path, nil
	}
	if executableFile(defaultFFmpegPath) {
		return defaultFFmpegPath, nil
	}
	return "", ErrFFmpegNotFound
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func parseInputDevices(output string) []Device {
	inAudioSection := false
	nameCounts := map[string]int{}
	devices := []Device{}
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.Contains(line, "AVFoundation audio devices:"):
			inAudioSection = true
			continue
		case strings.Contains(line, "AVFoundation video devices:"):
			inAudioSection = false
			continue
		}
		if !inAudioSection {
			continue
		}
		match := deviceLinePattern.FindStringSubmatch(line)
		if len(match) != 3 {
			continue
		}
		name := strings.TrimSpace(match[2])
		if name == "" {
			continue
		}
		occurrence := nameCounts[name]
		nameCounts[name] = occurrence + 1
		devices = append(devices, Device{
			ID:   inputDeviceID(name, occurrence),
			Name: name,
		})
	}
	return devices
}

func parseOutputDevices(output string) []outputEntry {
	inAudioSection := false
	entries := []outputEntry{}
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "CoreAudio devices:") {
			inAudioSection = true
			continue
		}
		if !inAudioSection {
			continue
		}
		match := deviceLinePattern.FindStringSubmatch(line)
		if len(match) != 3 {
			continue
		}
		index, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		description := strings.TrimSpace(match[2])
		comma := strings.LastIndex(description, ",")
		if comma < 0 {
			continue
		}
		name := strings.TrimSpace(description[:comma])
		uid := strings.TrimSpace(description[comma+1:])
		if uid == "" {
			continue
		}
		if name == "" || name == "(null)" {
			name = outputDeviceFallbackName(uid)
		}
		entries = append(entries, outputEntry{
			device: Device{ID: outputDeviceID(uid), Name: name},
			uid:    uid,
			index:  index,
		})
	}
	return entries
}

func inputDeviceID(name string, occurrence int) string {
	return inputDevicePrefix + url.QueryEscape(name) + ":" + strconv.Itoa(occurrence)
}

func outputDeviceID(uid string) string {
	return outputDevicePrefix + url.QueryEscape(uid)
}

func inputDeviceIndex(id string, devices []Device) (int, error) {
	for index, device := range devices {
		if device.ID == id {
			return index, nil
		}
	}
	return 0, ErrDeviceNotFound
}

func outputDeviceFallbackName(uid string) string {
	switch uid {
	case "BuiltInSpeakerDevice":
		return "Mac 内建扬声器"
	default:
		return uid
	}
}
