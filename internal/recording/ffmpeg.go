package recording

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/audioio"
)

const (
	defaultFFmpegAudioDevice     = ":0"
	defaultFFmpegSegmentSeconds  = 5
	defaultFFmpegRecorderPollGap = 250 * time.Millisecond
)

// RecorderProcess 是 ffmpeg 进程在录音器中的最小控制面。
type RecorderProcess interface {
	Interrupt() error
	Wait() error
}

// FFmpegRecorder 使用当前平台的 FFmpeg 输入设备输出分段 WAV。
type FFmpegRecorder struct {
	FFmpegPath     string
	SegmentSeconds int
	PollInterval   time.Duration
	GOOS           string
	RunCommand     func(ctx context.Context, name string, args ...string) (RecorderProcess, error)
}

// Start 启动 ffmpeg 分段录音。
func (r FFmpegRecorder) Start(ctx context.Context, request RecorderStartRequest) (RecorderSession, error) {
	if err := os.MkdirAll(request.SegmentDirectory, 0755); err != nil {
		return nil, err
	}
	ffmpegPath, err := r.ffmpegPath()
	if err != nil {
		return nil, err
	}
	if r.goos() == "windows" && strings.TrimSpace(request.InputDevice) == "" {
		device, err := (audioio.Catalog{FFmpegPath: ffmpegPath}).ResolveInput(ctx, "")
		if err != nil {
			return nil, err
		}
		request.InputDevice = device.Specifier
	}
	process, err := r.runCommand(ctx, ffmpegPath, r.args(request)...)
	if err != nil {
		return nil, err
	}
	session := &ffmpegRecorderSession{
		process:       process,
		segmentDir:    request.SegmentDirectory,
		pollInterval:  r.pollInterval(),
		segments:      make(chan RecordedSegment, 8),
		emitted:       make(map[string]bool),
		done:          make(chan struct{}),
		interruptOnce: sync.Once{},
	}
	go session.watch()
	return session, nil
}

func (r FFmpegRecorder) args(request RecorderStartRequest) []string {
	inputFormat := "avfoundation"
	input := inputDevice(request.InputDevice)
	if r.goos() == "windows" {
		inputFormat = "dshow"
	}
	return []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", inputFormat,
		"-i", input,
		"-ac", "1",
		"-ar", "16000",
		"-f", "segment",
		"-segment_time", strconv.Itoa(r.segmentSeconds()),
		"-reset_timestamps", "1",
		filepath.Join(request.SegmentDirectory, "%06d.wav"),
	}
}

func (r FFmpegRecorder) goos() string {
	if strings.TrimSpace(r.GOOS) != "" {
		return strings.TrimSpace(r.GOOS)
	}
	return runtime.GOOS
}

func (r FFmpegRecorder) runCommand(ctx context.Context, name string, args ...string) (RecorderProcess, error) {
	if r.RunCommand != nil {
		return r.RunCommand(ctx, name, args...)
	}
	return runFFmpegCommand(ctx, name, args...)
}

func (r FFmpegRecorder) ffmpegPath() (string, error) {
	if r.RunCommand != nil && strings.TrimSpace(r.FFmpegPath) != "" {
		return strings.TrimSpace(r.FFmpegPath), nil
	}
	return audioio.ResolveFFmpegPath(r.FFmpegPath)
}

func inputDevice(value string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return defaultFFmpegAudioDevice
}

func (r FFmpegRecorder) segmentSeconds() int {
	if r.SegmentSeconds > 0 {
		return r.SegmentSeconds
	}
	return defaultFFmpegSegmentSeconds
}

func (r FFmpegRecorder) pollInterval() time.Duration {
	if r.PollInterval > 0 {
		return r.PollInterval
	}
	return defaultFFmpegRecorderPollGap
}

type ffmpegRecorderSession struct {
	process       RecorderProcess
	segmentDir    string
	pollInterval  time.Duration
	segments      chan RecordedSegment
	emitted       map[string]bool
	done          chan struct{}
	interruptOnce sync.Once

	errMu         sync.Mutex
	waitErr       error
	stopRequested bool
}

func (s *ffmpegRecorderSession) Segments() <-chan RecordedSegment {
	return s.segments
}

func (s *ffmpegRecorderSession) Stop(ctx context.Context) error {
	s.interruptOnce.Do(func() {
		s.markStopRequested()
		_ = s.process.Interrupt()
	})
	select {
	case <-s.done:
		return s.err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *ffmpegRecorderSession) watch() {
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- s.process.Wait()
	}()
	for {
		select {
		case <-ticker.C:
			s.emitSegments()
		case err := <-waitDone:
			s.setErr(err)
			s.emitSegments()
			close(s.segments)
			close(s.done)
			return
		}
	}
}

func (s *ffmpegRecorderSession) emitSegments() {
	files, err := filepath.Glob(filepath.Join(s.segmentDir, "*.wav"))
	if err != nil {
		return
	}
	for _, path := range files {
		base := filepath.Base(path)
		if s.emitted[base] {
			continue
		}
		index, err := strconv.Atoi(strings.TrimSuffix(base, filepath.Ext(base)))
		if err != nil {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			continue
		}
		s.emitted[base] = true
		when := info.ModTime().UTC()
		s.segments <- RecordedSegment{Index: index, AudioPath: path, StartedAt: when, EndedAt: when}
	}
}

func (s *ffmpegRecorderSession) setErr(err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	s.waitErr = err
}

func (s *ffmpegRecorderSession) err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.stopRequested {
		return nil
	}
	return s.waitErr
}

func (s *ffmpegRecorderSession) markStopRequested() {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	s.stopRequested = true
}

type osRecorderProcess struct {
	command *exec.Cmd
}

func runFFmpegCommand(ctx context.Context, name string, args ...string) (RecorderProcess, error) {
	command := exec.CommandContext(ctx, name, args...)
	if err := command.Start(); err != nil {
		return nil, err
	}
	return &osRecorderProcess{command: command}, nil
}

func (p *osRecorderProcess) Interrupt() error {
	if p.command == nil || p.command.Process == nil {
		return nil
	}
	if err := p.command.Process.Signal(os.Interrupt); err != nil {
		return p.command.Process.Kill()
	}
	return nil
}

func (p *osRecorderProcess) Wait() error {
	if p.command == nil {
		return nil
	}
	return p.command.Wait()
}
