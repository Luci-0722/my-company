package recording

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFFmpegRecorderStartsDefaultMicrophoneSegmentCommand(t *testing.T) {
	ctx := context.Background()
	process := &fakeProcess{wait: make(chan error, 1)}
	var gotName string
	var gotArgs []string
	recorder := FFmpegRecorder{
		FFmpegPath:     "/opt/homebrew/bin/ffmpeg",
		SegmentSeconds: 15,
		PollInterval:   time.Millisecond,
		RunCommand: func(ctx context.Context, name string, args ...string) (RecorderProcess, error) {
			gotName = name
			gotArgs = append([]string(nil), args...)
			return process, nil
		},
	}
	dir := t.TempDir()
	session, err := recorder.Start(ctx, RecorderStartRequest{
		DirectoryPath:    dir,
		SegmentDirectory: filepath.Join(dir, "segments"),
		AudioPath:        filepath.Join(dir, "recording.wav"),
		InputDevice:      ":3",
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if gotName != "/opt/homebrew/bin/ffmpeg" {
		t.Fatalf("ffmpeg path = %q", gotName)
	}
	joined := strings.Join(gotArgs, " ")
	for _, want := range []string{"-f avfoundation", "-i :3", "-segment_time 15", filepath.Join(dir, "segments", "%06d.wav")} {
		if !strings.Contains(joined, want) {
			t.Fatalf("ffmpeg args missing %q: %s", want, joined)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "segments", "000000.wav"), []byte{1, 2, 3}, 0644); err != nil {
		t.Fatal(err)
	}
	select {
	case segment := <-session.Segments():
		if segment.Index != 0 || segment.AudioPath == "" {
			t.Fatalf("segment = %#v", segment)
		}
	case <-time.After(time.Second):
		t.Fatalf("expected segment from completed wav file")
	}
	if err := session.Stop(ctx); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if !process.interrupted {
		t.Fatalf("Stop should interrupt ffmpeg before waiting")
	}
}

func TestFFmpegRecorderDefaultsToSystemInputAndFiveSecondSegments(t *testing.T) {
	recorder := FFmpegRecorder{GOOS: "darwin"}
	args := strings.Join(recorder.args(RecorderStartRequest{}), " ")
	for _, want := range []string{"-i :0", "-segment_time 5"} {
		if !strings.Contains(args, want) {
			t.Fatalf("ffmpeg args missing %q: %s", want, args)
		}
	}
}

func TestFFmpegRecorderUsesDirectShowOnWindows(t *testing.T) {
	recorder := FFmpegRecorder{GOOS: "windows"}
	args := strings.Join(recorder.args(RecorderStartRequest{InputDevice: `audio=@device_cm_microphone`}), " ")
	for _, want := range []string{"-f dshow", `-i audio=@device_cm_microphone`, "-segment_time 5"} {
		if !strings.Contains(args, want) {
			t.Fatalf("ffmpeg args missing %q: %s", want, args)
		}
	}
}

func TestFFmpegRecorderTreatsInterruptExitAsSuccessfulStop(t *testing.T) {
	ctx := context.Background()
	process := &fakeProcess{wait: make(chan error, 1), waitAfterInterrupt: fakeError("signal: interrupt")}
	recorder := FFmpegRecorder{
		FFmpegPath:   "/opt/homebrew/bin/ffmpeg",
		PollInterval: time.Millisecond,
		RunCommand: func(ctx context.Context, name string, args ...string) (RecorderProcess, error) {
			return process, nil
		},
	}
	dir := t.TempDir()
	session, err := recorder.Start(ctx, RecorderStartRequest{
		DirectoryPath:    dir,
		SegmentDirectory: filepath.Join(dir, "segments"),
		AudioPath:        filepath.Join(dir, "recording.wav"),
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := session.Stop(ctx); err != nil {
		t.Fatalf("Stop() should ignore ffmpeg interrupt exit, got %v", err)
	}
}

type fakeProcess struct {
	wait               chan error
	interrupted        bool
	waitAfterInterrupt error
}

func (p *fakeProcess) Interrupt() error {
	p.interrupted = true
	p.wait <- p.waitAfterInterrupt
	return nil
}

func (p *fakeProcess) Wait() error {
	return <-p.wait
}
