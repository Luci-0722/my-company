package speaking

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/audioio"
	"nocode_go/internal/speech"
)

func TestServiceStreamsPCMToResolvedOutput(t *testing.T) {
	process := &fakePlaybackProcess{}
	player := &fakeOutputPlayer{process: process}
	service := &Service{
		Devices: fakeOutputResolver{device: audioio.ResolvedOutput{ID: "output-1", Name: "虚拟说设备", Index: 3}},
		Player:  player,
	}
	result, err := service.Speak(context.Background(), Request{
		Text:           " 你好，会议开始。 ",
		AgentID:        "agent-1",
		OutputDeviceID: "output-1",
		Synthesizer: fakeSynthesizer{chunks: [][]byte{
			{1, 2},
			{3, 4},
		}},
	})
	if err != nil {
		t.Fatalf("Speak() error = %v", err)
	}
	if result.DeviceName != "虚拟说设备" || result.Characters != 8 {
		t.Fatalf("result = %#v", result)
	}
	if got := process.bytes(); string(got) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("pcm = %#v", got)
	}
	if !process.closed || !process.waited {
		t.Fatalf("process = %#v", process)
	}
	if player.device.Index != 3 {
		t.Fatalf("device = %#v", player.device)
	}
}

func TestServiceSerializesConcurrentSpeech(t *testing.T) {
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	player := &serialOutputPlayer{firstStarted: firstStarted, releaseFirst: releaseFirst}
	service := &Service{
		Devices: fakeOutputResolver{device: audioio.ResolvedOutput{Name: "虚拟说设备", Index: 1}},
		Player:  player,
	}
	done := make(chan error, 2)
	go func() {
		_, err := service.Speak(context.Background(), Request{Text: "第一句", Synthesizer: fakeSynthesizer{}})
		done <- err
	}()
	<-firstStarted
	go func() {
		_, err := service.Speak(context.Background(), Request{Text: "第二句", Synthesizer: fakeSynthesizer{}})
		done <- err
	}()
	time.Sleep(30 * time.Millisecond)
	if player.starts() != 1 {
		t.Fatalf("concurrent starts = %d", player.starts())
	}
	close(releaseFirst)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatalf("Speak() error = %v", err)
		}
	}
	if player.starts() != 2 || player.maxActive() != 1 {
		t.Fatalf("starts=%d maxActive=%d", player.starts(), player.maxActive())
	}
}

func TestFFmpegPlayerUsesSelectedAudioToolboxIndex(t *testing.T) {
	process := &fakePlaybackProcess{}
	var gotName string
	var gotArgs []string
	player := FFmpegPlayer{
		FFmpegPath: "/fake/ffmpeg",
		RunCommand: func(ctx context.Context, name string, args ...string) (PlaybackProcess, error) {
			gotName = name
			gotArgs = append([]string(nil), args...)
			return process, nil
		},
	}
	session, err := player.Start(context.Background(), audioio.ResolvedOutput{Index: 5})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if session != process || gotName != "/fake/ffmpeg" {
		t.Fatalf("session=%#v name=%q", session, gotName)
	}
	args := strings.Join(gotArgs, " ")
	for _, want := range []string{"-f s16le", "-ar 24000", "-ac 1", "-i pipe:0", "-f audiotoolbox", "-audio_device_index 5"} {
		if !strings.Contains(args, want) {
			t.Fatalf("args missing %q: %s", want, args)
		}
	}
}

type fakeSynthesizer struct {
	chunks [][]byte
}

func (f fakeSynthesizer) Stream(ctx context.Context, request speech.SynthesisRequest, handle speech.AudioChunkHandler) error {
	for _, chunk := range f.chunks {
		if err := handle(chunk); err != nil {
			return err
		}
	}
	return nil
}

type fakeOutputResolver struct {
	device audioio.ResolvedOutput
}

func (f fakeOutputResolver) ResolveOutput(ctx context.Context, id string) (audioio.ResolvedOutput, error) {
	return f.device, nil
}

type fakeOutputPlayer struct {
	device  audioio.ResolvedOutput
	process *fakePlaybackProcess
}

func (p *fakeOutputPlayer) Start(ctx context.Context, device audioio.ResolvedOutput) (OutputSession, error) {
	p.device = device
	return p.process, nil
}

type fakePlaybackProcess struct {
	mu     sync.Mutex
	data   []byte
	closed bool
	waited bool
}

func (p *fakePlaybackProcess) Write(chunk []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.data = append(p.data, chunk...)
	return nil
}

func (p *fakePlaybackProcess) CloseInput() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return nil
}

func (p *fakePlaybackProcess) Wait() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.waited = true
	return nil
}

func (p *fakePlaybackProcess) bytes() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]byte(nil), p.data...)
}

type serialOutputPlayer struct {
	mu           sync.Mutex
	active       int
	startCount   int
	maxCount     int
	firstStarted chan struct{}
	releaseFirst chan struct{}
}

func (p *serialOutputPlayer) Start(ctx context.Context, device audioio.ResolvedOutput) (OutputSession, error) {
	p.mu.Lock()
	p.startCount++
	p.active++
	if p.active > p.maxCount {
		p.maxCount = p.active
	}
	index := p.startCount
	p.mu.Unlock()
	if index == 1 {
		close(p.firstStarted)
	}
	return &serialOutputSession{player: p, wait: func() {
		if index == 1 {
			<-p.releaseFirst
		}
	}}, nil
}

func (p *serialOutputPlayer) starts() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.startCount
}

func (p *serialOutputPlayer) maxActive() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.maxCount
}

type serialOutputSession struct {
	player *serialOutputPlayer
	wait   func()
}

func (s *serialOutputSession) Write(chunk []byte) error {
	return nil
}

func (s *serialOutputSession) CloseInput() error {
	return nil
}

func (s *serialOutputSession) Wait() error {
	s.wait()
	s.player.mu.Lock()
	s.player.active--
	s.player.mu.Unlock()
	return nil
}
