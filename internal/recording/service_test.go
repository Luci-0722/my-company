package recording

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
	"nocode_go/internal/store"
)

func TestServiceRecordsSegmentsAndReadsTranscript(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	fakeRecorder := newFakeRecorder()
	fakeTranscriber := &fakeTranscriber{texts: []string{"第一段讨论预算。", "第二段确认排期。"}}
	service := &Service{
		Store:       store.NewMemoryStore(),
		Recorder:    fakeRecorder,
		Transcriber: fakeTranscriber,
		RootPath:    t.TempDir(),
		Now: func() time.Time {
			return now
		},
	}

	recording, err := service.Start(ctx, StartRequest{
		Title:          "现场讨论",
		ConversationID: "conv-1",
		AgentID:        "agent-1",
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if recording.Status != domain.AudioRecordingStatusRecording || recording.ID == "" {
		t.Fatalf("recording = %#v", recording)
	}
	if fakeRecorder.lastRequest.DirectoryPath != recording.DirectoryPath {
		t.Fatalf("recorder request = %#v recording = %#v", fakeRecorder.lastRequest, recording)
	}

	writeSegmentFile(t, fakeRecorder.lastRequest.SegmentDirectory, 0, []byte{1, 2, 3})
	writeSegmentFile(t, fakeRecorder.lastRequest.SegmentDirectory, 1, []byte{4, 5, 6})
	fakeRecorder.session.segments <- RecordedSegment{
		Index:     0,
		AudioPath: filepath.Join(fakeRecorder.lastRequest.SegmentDirectory, "000000.wav"),
		StartedAt: now,
		EndedAt:   now.Add(20 * time.Second),
	}
	fakeRecorder.session.segments <- RecordedSegment{
		Index:     1,
		AudioPath: filepath.Join(fakeRecorder.lastRequest.SegmentDirectory, "000001.wav"),
		StartedAt: now.Add(20 * time.Second),
		EndedAt:   now.Add(40 * time.Second),
	}

	stopped, err := service.Stop(ctx, recording.ID)
	if err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if stopped.Recording.Status != domain.AudioRecordingStatusStopped || stopped.Recording.StoppedAt == nil {
		t.Fatalf("stopped recording = %#v", stopped.Recording)
	}
	if stopped.SegmentCount != 2 {
		t.Fatalf("SegmentCount = %d, want 2", stopped.SegmentCount)
	}
	if fakeTranscriber.calls != 2 {
		t.Fatalf("transcriber calls = %d, want 2", fakeTranscriber.calls)
	}

	status, err := service.Status(ctx, recording.ID)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if status.SegmentCount != 2 || status.Recording.Status != domain.AudioRecordingStatusStopped {
		t.Fatalf("status = %#v", status)
	}

	page, err := service.ReadTranscript(ctx, recording.ID, 0, 10)
	if err != nil {
		t.Fatalf("ReadTranscript() error = %v", err)
	}
	if page.Total != 2 || page.HasMore || len(page.Segments) != 2 {
		t.Fatalf("page = %#v", page)
	}
	if page.Text != "第一段讨论预算。\n第二段确认排期。" {
		t.Fatalf("transcript text = %q", page.Text)
	}
}

func TestServiceMarksRecordingFailedWhenSegmentTranscriptionFails(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	fakeRecorder := newFakeRecorder()
	service := &Service{
		Store:       store.NewMemoryStore(),
		Recorder:    fakeRecorder,
		Transcriber: &fakeTranscriber{err: errFakeTranscription},
		RootPath:    t.TempDir(),
		Now: func() time.Time {
			return now
		},
	}

	recording, err := service.Start(ctx, StartRequest{Title: "失败测试"})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	writeSegmentFile(t, fakeRecorder.lastRequest.SegmentDirectory, 0, []byte{1})
	fakeRecorder.session.segments <- RecordedSegment{
		Index:     0,
		AudioPath: filepath.Join(fakeRecorder.lastRequest.SegmentDirectory, "000000.wav"),
		StartedAt: now,
		EndedAt:   now.Add(time.Second),
	}

	stopped, err := service.Stop(ctx, recording.ID)
	if err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if stopped.Recording.Status != domain.AudioRecordingStatusFailed {
		t.Fatalf("failed recording = %#v", stopped.Recording)
	}
	if stopped.Recording.ErrorMessage != "语音转文字失败，请稍后重试" {
		t.Fatalf("error message = %q", stopped.Recording.ErrorMessage)
	}
}

func TestServiceAutoStopsRecordingAfterDuration(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	fakeRecorder := newFakeRecorder()
	service := &Service{
		Store:       store.NewMemoryStore(),
		Recorder:    fakeRecorder,
		Transcriber: &fakeTranscriber{},
		RootPath:    t.TempDir(),
		Now: func() time.Time {
			return now
		},
	}

	recording, err := service.Start(ctx, StartRequest{
		Title:         "自动停止测试",
		AutoStopAfter: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	var status StatusResult
	waitUntil(t, time.Second, func() bool {
		var statusErr error
		status, statusErr = service.Status(ctx, recording.ID)
		return statusErr == nil && status.Recording.Status == domain.AudioRecordingStatusStopped
	})
	if status.Recording.StoppedAt == nil {
		t.Fatalf("auto stopped recording missing stopped_at: %#v", status.Recording)
	}
	if fakeRecorder.session.stopCount() != 1 {
		t.Fatalf("session stop count = %d, want 1", fakeRecorder.session.stopCount())
	}
}

func TestServiceAutoStopDoesNotStopAgainAfterManualStop(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	fakeRecorder := newFakeRecorder()
	service := &Service{
		Store:       store.NewMemoryStore(),
		Recorder:    fakeRecorder,
		Transcriber: &fakeTranscriber{},
		RootPath:    t.TempDir(),
		Now: func() time.Time {
			return now
		},
	}

	recording, err := service.Start(ctx, StartRequest{
		Title:         "手动停止优先",
		AutoStopAfter: 30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := service.Stop(ctx, recording.ID); err != nil {
		t.Fatalf("manual Stop() error = %v", err)
	}
	time.Sleep(80 * time.Millisecond)
	status, err := service.Status(ctx, recording.ID)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if status.Recording.Status != domain.AudioRecordingStatusStopped {
		t.Fatalf("status = %#v", status)
	}
	if fakeRecorder.session.stopCount() != 1 {
		t.Fatalf("session stop count = %d, want 1", fakeRecorder.session.stopCount())
	}
}

func writeSegmentFile(t *testing.T, dir string, index int, data []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, segmentFilename(index))
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

type fakeRecorder struct {
	lastRequest RecorderStartRequest
	session     *fakeRecorderSession
}

func newFakeRecorder() *fakeRecorder {
	return &fakeRecorder{session: &fakeRecorderSession{segments: make(chan RecordedSegment, 4)}}
}

func (r *fakeRecorder) Start(ctx context.Context, request RecorderStartRequest) (RecorderSession, error) {
	r.lastRequest = request
	return r.session, nil
}

type fakeRecorderSession struct {
	segments chan RecordedSegment
	stopOnce sync.Once
	mu       sync.Mutex
	stops    int
}

func (s *fakeRecorderSession) Segments() <-chan RecordedSegment {
	return s.segments
}

func (s *fakeRecorderSession) Stop(ctx context.Context) error {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stops++
		s.mu.Unlock()
		close(s.segments)
	})
	return nil
}

func (s *fakeRecorderSession) stopCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stops
}

func waitUntil(t *testing.T, timeout time.Duration, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("condition was not met within %s", timeout)
}

type fakeTranscriber struct {
	texts []string
	err   error
	calls int
}

var errFakeTranscription = fakeError("上游失败")

func (t *fakeTranscriber) Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error) {
	t.calls++
	if t.err != nil {
		return "", t.err
	}
	if len(t.texts) == 0 {
		return "", nil
	}
	text := t.texts[0]
	t.texts = t.texts[1:]
	return text, nil
}

type fakeError string

func (e fakeError) Error() string {
	return string(e)
}
