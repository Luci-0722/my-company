package speaking

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"nocode_go/internal/audioio"
	"nocode_go/internal/speech"
)

const (
	outputSampleRate = 24000
	outputChannels   = 1
)

var (
	// ErrSynthesisFailed 表示文字转语音过程失败。
	ErrSynthesisFailed = errors.New("speech synthesis failed")
	// ErrPlaybackFailed 表示 PCM 写入或声卡播放失败。
	ErrPlaybackFailed = errors.New("speech playback failed")
)

// Synthesizer 描述“说”工具依赖的流式语音合成能力。
type Synthesizer interface {
	Stream(ctx context.Context, request speech.SynthesisRequest, handle speech.AudioChunkHandler) error
}

// OutputResolver 把持久化输出设备 ID 解析为当前 AudioToolbox 设备。
type OutputResolver interface {
	ResolveOutput(ctx context.Context, id string) (audioio.ResolvedOutput, error)
}

// OutputSession 表示一条正在接收 PCM 的本机播放进程。
type OutputSession interface {
	Write(chunk []byte) error
	CloseInput() error
	Wait() error
}

// OutputPlayer 启动指定声卡的 PCM 播放进程。
type OutputPlayer interface {
	Start(ctx context.Context, device audioio.ResolvedOutput) (OutputSession, error)
}

// Request 描述一次显式的 Agent 发言。
type Request struct {
	Text           string
	AgentID        string
	OutputDeviceID string
	Synthesizer    Synthesizer
}

// Result 汇总本次播放结果。
type Result struct {
	DeviceName string
	Characters int
}

// Service 串行执行所有显式发言，避免多个员工同时向同一声卡混音。
type Service struct {
	Devices OutputResolver
	Player  OutputPlayer

	once sync.Once
	slot chan struct{}
}

// Speak 合成并播放一次文本，返回时声音已经播放完成。
func (s *Service) Speak(ctx context.Context, request Request) (Result, error) {
	if request.Synthesizer == nil {
		return Result{}, fmt.Errorf("语音合成服务不可用")
	}
	devices := s.Devices
	if devices == nil {
		devices = audioio.Catalog{}
	}
	player := s.Player
	if player == nil {
		player = defaultOutputPlayer()
	}
	if err := s.acquire(ctx); err != nil {
		return Result{}, err
	}
	defer s.release()

	device, err := devices.ResolveOutput(ctx, request.OutputDeviceID)
	if err != nil {
		return Result{}, err
	}
	session, err := player.Start(ctx, device)
	if err != nil {
		if errors.Is(err, audioio.ErrFFmpegNotFound) {
			return Result{}, err
		}
		return Result{}, ErrPlaybackFailed
	}

	var outputErr error
	synthesisErr := request.Synthesizer.Stream(ctx, speech.SynthesisRequest{
		Text:    request.Text,
		AgentID: request.AgentID,
	}, func(chunk []byte) error {
		if len(chunk) == 0 {
			return nil
		}
		if err := session.Write(chunk); err != nil {
			outputErr = err
			return err
		}
		return nil
	})
	closeErr := session.CloseInput()
	waitErr := session.Wait()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if outputErr != nil || closeErr != nil || waitErr != nil {
		return Result{}, ErrPlaybackFailed
	}
	if synthesisErr != nil {
		return Result{}, ErrSynthesisFailed
	}
	return Result{
		DeviceName: device.Name,
		Characters: len([]rune(strings.TrimSpace(request.Text))),
	}, nil
}

func (s *Service) acquire(ctx context.Context) error {
	s.once.Do(func() {
		s.slot = make(chan struct{}, 1)
		s.slot <- struct{}{}
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.slot:
		return nil
	}
}

func (s *Service) release() {
	s.slot <- struct{}{}
}

// PlaybackProcess 是 FFmpeg 播放进程的可测试控制面。
type PlaybackProcess interface {
	Write(chunk []byte) error
	CloseInput() error
	Wait() error
}

// PlaybackCommand 启动一个接收 PCM stdin 的 FFmpeg 进程。
type PlaybackCommand func(ctx context.Context, name string, args ...string) (PlaybackProcess, error)

// FFmpegPlayer 通过 macOS AudioToolbox 把 PCM 写到指定输出声卡。
type FFmpegPlayer struct {
	FFmpegPath string
	RunCommand PlaybackCommand
}

// Start 启动 AudioToolbox 播放进程。
func (p FFmpegPlayer) Start(ctx context.Context, device audioio.ResolvedOutput) (OutputSession, error) {
	path, err := p.ffmpegPath()
	if err != nil {
		return nil, err
	}
	return p.runCommand(ctx, path, p.args(device)...)
}

func (p FFmpegPlayer) args(device audioio.ResolvedOutput) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-f", "s16le",
		"-ar", strconv.Itoa(outputSampleRate),
		"-ac", strconv.Itoa(outputChannels),
		"-i", "pipe:0",
		"-f", "audiotoolbox",
	}
	if device.Index >= 0 {
		args = append(args, "-audio_device_index", strconv.Itoa(device.Index))
	}
	return append(args, "-")
}

func (p FFmpegPlayer) ffmpegPath() (string, error) {
	if p.RunCommand != nil && strings.TrimSpace(p.FFmpegPath) != "" {
		return strings.TrimSpace(p.FFmpegPath), nil
	}
	return audioio.ResolveFFmpegPath(p.FFmpegPath)
}

func (p FFmpegPlayer) runCommand(ctx context.Context, name string, args ...string) (PlaybackProcess, error) {
	if p.RunCommand != nil {
		return p.RunCommand(ctx, name, args...)
	}
	command := exec.CommandContext(ctx, name, args...)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		_ = stdin.Close()
		return nil, err
	}
	return &osPlaybackProcess{command: command, stdin: stdin}, nil
}

type osPlaybackProcess struct {
	command *exec.Cmd
	stdin   io.WriteCloser
}

func (p *osPlaybackProcess) Write(chunk []byte) error {
	if p.stdin == nil {
		return io.ErrClosedPipe
	}
	_, err := p.stdin.Write(chunk)
	return err
}

func (p *osPlaybackProcess) CloseInput() error {
	if p.stdin == nil {
		return nil
	}
	err := p.stdin.Close()
	p.stdin = nil
	return err
}

func (p *osPlaybackProcess) Wait() error {
	if p.command == nil {
		return nil
	}
	return p.command.Wait()
}
