package audioio

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const (
	defaultFFmpegPath = "/opt/homebrew/bin/ffmpeg"

	inputDevicePrefix         = "avfoundation:"
	outputDevicePrefix        = "audiotoolbox:"
	directShowInputPrefix     = "dshow-audio:"
	directShowVideoPrefix     = "dshow-video:"
	windowsOutputDevicePrefix = "wasapi:"
)

var (
	// ErrFFmpegNotFound 表示当前电脑没有找到可执行的 FFmpeg。
	ErrFFmpegNotFound = errors.New("ffmpeg not found")
	// ErrDeviceNotFound 表示已配置的音频设备当前不可用。
	ErrDeviceNotFound = errors.New("audio device not found")

	deviceLinePattern            = regexp.MustCompile(`\]\s+\[(\d+)\]\s+(.+)$`)
	directShowDevicePattern      = regexp.MustCompile(`"(.+)"\s+\((audio|video)\)$`)
	directShowAlternativePattern = regexp.MustCompile(`Alternative name "(.+)"$`)

	listWindowsOutputDevices = func() ([]Device, error) {
		return nil, fmt.Errorf("当前系统暂不支持 Windows 音频输出设备")
	}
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

// ResolvedInput 是解析到当前平台录音输入的设备。
type ResolvedInput struct {
	ID        string
	Name      string
	Index     int
	Specifier string
}

// ResolvedOutput 是解析到当前平台语音输出的设备。
type ResolvedOutput struct {
	ID    string
	Name  string
	UID   string
	Index int
}

// CommandRunner 执行一个短生命周期 FFmpeg 命令并返回合并输出。
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Catalog 通过 FFmpeg 和平台原生接口枚举、解析本机音频设备。
type Catalog struct {
	FFmpegPath string
	RunCommand CommandRunner
}

// List 返回当前可用的输入和输出设备。
func (c Catalog) List(ctx context.Context) (Devices, error) {
	switch runtime.GOOS {
	case "darwin":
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
	case "windows":
		path, err := c.ffmpegPath()
		if err != nil {
			return Devices{}, err
		}
		inputs, _, err := c.listDirectShowDevices(ctx, path)
		if err != nil {
			return Devices{}, err
		}
		outputs, err := listWindowsOutputDevices()
		if err != nil {
			return Devices{}, err
		}
		return Devices{Inputs: inputs, Outputs: outputs}, nil
	default:
		return Devices{}, fmt.Errorf("当前系统暂不支持本机音频设备选择")
	}
}

// ResolveInput 把持久化输入设备 ID 解析为当前平台录音输入。
func (c Catalog) ResolveInput(ctx context.Context, id string) (ResolvedInput, error) {
	id = strings.TrimSpace(id)
	if runtime.GOOS == "windows" {
		path, err := c.ffmpegPath()
		if err != nil {
			return ResolvedInput{}, err
		}
		devices, entries, err := c.listDirectShowDevices(ctx, path)
		if err != nil {
			return ResolvedInput{}, err
		}
		if id == "" && len(entries) > 0 {
			entry := entries[0]
			return ResolvedInput{ID: devices[0].ID, Name: entry.name, Index: 0, Specifier: "audio=" + entry.specifier}, nil
		}
		for index, device := range devices {
			if device.ID == id {
				entry := entries[index]
				return ResolvedInput{ID: id, Name: entry.name, Index: index, Specifier: "audio=" + entry.specifier}, nil
			}
		}
		return ResolvedInput{}, ErrDeviceNotFound
	}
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

// ResolveOutput 把持久化输出设备 ID 解析为当前平台语音输出。
func (c Catalog) ResolveOutput(ctx context.Context, id string) (ResolvedOutput, error) {
	id = strings.TrimSpace(id)
	if runtime.GOOS == "windows" {
		if id == "" {
			return ResolvedOutput{Name: "系统默认输出", Index: -1}, nil
		}
		devices, err := listWindowsOutputDevices()
		if err != nil {
			return ResolvedOutput{}, err
		}
		for _, device := range devices {
			if device.ID == id {
				uid, err := decodeWindowsOutputDeviceID(id)
				if err != nil {
					return ResolvedOutput{}, ErrDeviceNotFound
				}
				return ResolvedOutput{ID: id, Name: device.Name, UID: uid, Index: -1}, nil
			}
		}
		return ResolvedOutput{}, ErrDeviceNotFound
	}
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

type directShowDevice struct {
	name        string
	kind        string
	alternative string
	specifier   string
}

func (c Catalog) listDirectShowDevices(ctx context.Context, path string) ([]Device, []directShowDevice, error) {
	audioEntries, _, err := c.directShowEntries(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	if len(audioEntries) == 0 {
		return nil, nil, fmt.Errorf("没有发现可用的录音输入设备")
	}
	return directShowDevices(audioEntries, directShowInputPrefix), audioEntries, nil
}

// ListVideoInputs 返回 Windows DirectShow 摄像头设备。
func (c Catalog) ListVideoInputs(ctx context.Context) ([]Device, error) {
	if runtime.GOOS != "windows" {
		return nil, fmt.Errorf("当前系统暂不支持 Windows 摄像头枚举")
	}
	path, err := c.ffmpegPath()
	if err != nil {
		return nil, err
	}
	_, videoEntries, err := c.directShowEntries(ctx, path)
	if err != nil {
		return nil, err
	}
	if len(videoEntries) == 0 {
		return nil, fmt.Errorf("没有发现可用的摄像头")
	}
	return directShowDevices(videoEntries, directShowVideoPrefix), nil
}

// ResolveVideoInput 把 Windows 摄像头 ID、名称或 default 解析为 DirectShow 输入参数。
func (c Catalog) ResolveVideoInput(ctx context.Context, value string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("当前系统暂不支持 Windows 摄像头枚举")
	}
	path, err := c.ffmpegPath()
	if err != nil {
		return "", err
	}
	_, entries, err := c.directShowEntries(ctx, path)
	if err != nil {
		return "", err
	}
	devices := directShowDevices(entries, directShowVideoPrefix)
	value = strings.TrimSpace(value)
	if (value == "" || value == "default") && len(entries) > 0 {
		return "video=" + entries[0].specifier, nil
	}
	for index, device := range devices {
		if device.ID == value || device.Name == value {
			return "video=" + entries[index].specifier, nil
		}
	}
	return "", ErrDeviceNotFound
}

func (c Catalog) directShowEntries(ctx context.Context, path string) ([]directShowDevice, []directShowDevice, error) {
	output, runErr := c.run(ctx, path,
		"-hide_banner",
		"-list_devices", "true",
		"-f", "dshow",
		"-i", "dummy",
	)
	audioEntries, videoEntries := parseDirectShowDevices(string(output))
	if len(audioEntries) == 0 && len(videoEntries) == 0 && runErr != nil {
		return nil, nil, fmt.Errorf("枚举 Windows 音视频设备失败")
	}
	for index := range audioEntries {
		prepareDirectShowSpecifier(&audioEntries[index])
	}
	for index := range videoEntries {
		prepareDirectShowSpecifier(&videoEntries[index])
	}
	return audioEntries, videoEntries, nil
}

func directShowDevices(entries []directShowDevice, prefix string) []Device {
	devices := make([]Device, 0, len(entries))
	nameCounts := map[string]int{}
	for index := range entries {
		entry := &entries[index]
		prepareDirectShowSpecifier(entry)
		nameCounts[entry.name]++
		stableValue := entry.alternative
		if stableValue == "" {
			stableValue = fmt.Sprintf("%s#%d", entry.name, nameCounts[entry.name]-1)
		}
		devices = append(devices, Device{ID: prefix + url.QueryEscape(stableValue), Name: entry.name})
	}
	return devices
}

func prepareDirectShowSpecifier(entry *directShowDevice) {
	entry.specifier = entry.alternative
	if entry.specifier == "" {
		entry.specifier = entry.name
	}
}

func parseDirectShowDevices(output string) (audio []directShowDevice, video []directShowDevice) {
	var current *directShowDevice
	for _, line := range strings.Split(output, "\n") {
		if match := directShowDevicePattern.FindStringSubmatch(strings.TrimSpace(line)); len(match) == 3 {
			entry := directShowDevice{name: strings.TrimSpace(match[1]), kind: match[2]}
			if entry.kind == "audio" {
				audio = append(audio, entry)
				current = &audio[len(audio)-1]
			} else {
				video = append(video, entry)
				current = &video[len(video)-1]
			}
			continue
		}
		if match := directShowAlternativePattern.FindStringSubmatch(strings.TrimSpace(line)); len(match) == 2 && current != nil {
			current.alternative = strings.TrimSpace(match[1])
		}
	}
	return audio, video
}

func windowsOutputDeviceID(endpointID string) string {
	return windowsOutputDevicePrefix + url.QueryEscape(endpointID)
}

func decodeWindowsOutputDeviceID(id string) (string, error) {
	if !strings.HasPrefix(id, windowsOutputDevicePrefix) {
		return "", ErrDeviceNotFound
	}
	value, err := url.QueryUnescape(strings.TrimPrefix(id, windowsOutputDevicePrefix))
	if err != nil || strings.TrimSpace(value) == "" {
		return "", ErrDeviceNotFound
	}
	return value, nil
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

// ResolveFFmpegPath 按显式配置、应用内置版本、环境变量、PATH 和 Homebrew 默认位置查找 FFmpeg。
func ResolveFFmpegPath(configured string) (string, error) {
	executablePath, _ := os.Executable()
	return resolveFFmpegPath(configured, executablePath, runtime.GOOS, os.Getenv, exec.LookPath)
}

func resolveFFmpegPath(
	configured string,
	executablePath string,
	goos string,
	getenv func(string) string,
	lookPath func(string) (string, error),
) (string, error) {
	if path := strings.TrimSpace(configured); path != "" {
		if executableFile(path, goos) {
			return path, nil
		}
		return "", ErrFFmpegNotFound
	}
	if path := bundledFFmpegPath(executablePath, goos); path != "" && executableFile(path, goos) {
		return path, nil
	}
	if path := strings.TrimSpace(getenv("NOCODE_FFMPEG_PATH")); path != "" {
		if executableFile(path, goos) {
			return path, nil
		}
		return "", ErrFFmpegNotFound
	}
	if path, err := lookPath(bundledFFmpegName(goos)); err == nil && executableFile(path, goos) {
		return path, nil
	}
	if goos == "darwin" && executableFile(defaultFFmpegPath, goos) {
		return defaultFFmpegPath, nil
	}
	return "", ErrFFmpegNotFound
}

func bundledFFmpegPath(executablePath string, goos string) string {
	if strings.TrimSpace(executablePath) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(executablePath), bundledFFmpegName(goos))
}

func bundledFFmpegName(goos string) string {
	if goos == "windows" {
		return "ffmpeg.exe"
	}
	return "ffmpeg"
}

func executableFile(path string, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return goos == "windows" || info.Mode()&0o111 != 0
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
