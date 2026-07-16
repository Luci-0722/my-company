package recording

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
	"nocode_go/internal/store"
)

// Transcriber 描述录音服务依赖的短音频转写能力。
type Transcriber interface {
	Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error)
}

// Recorder 负责启动本机录音进程并持续产出短音频分段。
type Recorder interface {
	Start(ctx context.Context, request RecorderStartRequest) (RecorderSession, error)
}

// RecorderStartRequest 描述底层录音器需要的输出路径。
type RecorderStartRequest struct {
	RecordingID      domain.ID
	DirectoryPath    string
	AudioPath        string
	SegmentDirectory string
	InputDevice      string
}

// RecordedSegment 描述底层录音器完成的一段音频。
type RecordedSegment struct {
	Index     int
	AudioPath string
	StartedAt time.Time
	EndedAt   time.Time
}

// RecorderSession 表示一条正在运行的录音进程。
type RecorderSession interface {
	Segments() <-chan RecordedSegment
	Stop(ctx context.Context) error
}

// Service 管理 Agent 工具启动的本机录音生命周期。
type Service struct {
	Store       store.Store
	Recorder    Recorder
	Transcriber Transcriber
	RootPath    string
	Now         func() time.Time

	mu     sync.Mutex
	active map[domain.ID]*activeRecording
}

type activeRecording struct {
	session RecorderSession
	done    chan struct{}
}

// StartRequest 描述一次录音启动请求。
type StartRequest struct {
	Title          string
	ConversationID domain.ID
	AgentID        string
	AutoStopAfter  time.Duration
	InputDevice    string
}

// StatusResult 汇总录音记录和当前分段数量。
type StatusResult struct {
	Recording    domain.AudioRecording
	SegmentCount int
}

// StopResult 汇总停止后的录音记录和当前分段数量。
type StopResult = StatusResult

// TranscriptPage 是供 Agent 分页读取的转写内容。
type TranscriptPage struct {
	RecordingID domain.ID
	Offset      int
	Limit       int
	Total       int
	HasMore     bool
	Text        string
	Segments    []domain.AudioRecordingSegment
}

// Start 启动一条新的后台录音。
func (s *Service) Start(ctx context.Context, request StartRequest) (domain.AudioRecording, error) {
	if s.Store == nil {
		return domain.AudioRecording{}, fmt.Errorf("录音服务没有可用的存储")
	}
	if s.Recorder == nil {
		return domain.AudioRecording{}, fmt.Errorf("录音服务没有可用的录音器")
	}
	if s.Transcriber == nil {
		return domain.AudioRecording{}, fmt.Errorf("录音服务没有可用的语音转文字配置")
	}
	now := s.now()
	id := domain.NewID("rec")
	dir := filepath.Join(s.rootPath(), string(id))
	segmentDir := filepath.Join(dir, "segments")
	if err := os.MkdirAll(segmentDir, 0755); err != nil {
		return domain.AudioRecording{}, fmt.Errorf("创建录音目录失败")
	}
	recording := domain.AudioRecording{
		ID:             id,
		Title:          strings.TrimSpace(request.Title),
		Status:         domain.AudioRecordingStatusRecording,
		ConversationID: request.ConversationID,
		AgentID:        strings.TrimSpace(request.AgentID),
		DirectoryPath:  dir,
		AudioPath:      filepath.Join(dir, "recording.wav"),
		StartedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.Store.CreateAudioRecording(ctx, recording); err != nil {
		return domain.AudioRecording{}, err
	}
	session, err := s.Recorder.Start(ctx, RecorderStartRequest{
		RecordingID:      id,
		DirectoryPath:    dir,
		AudioPath:        recording.AudioPath,
		SegmentDirectory: segmentDir,
		InputDevice:      request.InputDevice,
	})
	if err != nil {
		recording.Status = domain.AudioRecordingStatusFailed
		recording.ErrorMessage = "启动录音失败，请确认麦克风可用并已授权。"
		recording.UpdatedAt = s.now()
		_ = s.Store.UpdateAudioRecording(context.Background(), recording)
		return domain.AudioRecording{}, errors.New(recording.ErrorMessage)
	}
	active := &activeRecording{session: session, done: make(chan struct{})}
	s.mu.Lock()
	if s.active == nil {
		s.active = make(map[domain.ID]*activeRecording)
	}
	s.active[id] = active
	s.mu.Unlock()
	go s.consumeSegments(id, session, active.done)
	if request.AutoStopAfter > 0 {
		go s.autoStopRecording(id, active.done, request.AutoStopAfter)
	}
	return recording, nil
}

// Status 返回录音状态。
func (s *Service) Status(ctx context.Context, recordingID domain.ID) (StatusResult, error) {
	recording, err := s.Store.GetAudioRecording(ctx, recordingID)
	if err != nil {
		return StatusResult{}, err
	}
	return s.statusForRecording(ctx, recording)
}

// Stop 停止一条录音并等待已完成分段转写落盘。
func (s *Service) Stop(ctx context.Context, recordingID domain.ID) (StopResult, error) {
	active := s.activeRecording(recordingID)
	if active != nil {
		if err := active.session.Stop(ctx); err != nil {
			s.markFailed(context.Background(), recordingID, "停止录音失败，请稍后重试。")
			return StopResult{}, fmt.Errorf("停止录音失败，请稍后重试。")
		}
		<-active.done
		s.removeActive(recordingID)
	}
	recording, err := s.Store.GetAudioRecording(ctx, recordingID)
	if err != nil {
		return StopResult{}, err
	}
	if recording.Status == domain.AudioRecordingStatusRecording {
		now := s.now()
		recording.Status = domain.AudioRecordingStatusStopped
		recording.StoppedAt = &now
		recording.UpdatedAt = now
		if err := s.Store.UpdateAudioRecording(ctx, recording); err != nil {
			return StopResult{}, err
		}
	}
	return s.statusForRecording(ctx, recording)
}

// ReadTranscript 分页读取录音转写内容。
func (s *Service) ReadTranscript(ctx context.Context, recordingID domain.ID, offset int, limit int) (TranscriptPage, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}
	segments, err := s.Store.ListAudioRecordingSegments(ctx, recordingID)
	if err != nil {
		return TranscriptPage{}, err
	}
	total := len(segments)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	pageSegments := append([]domain.AudioRecordingSegment(nil), segments[offset:end]...)
	parts := make([]string, 0, len(pageSegments))
	for _, segment := range pageSegments {
		text := strings.TrimSpace(segment.Text)
		if text != "" {
			parts = append(parts, text)
		}
	}
	return TranscriptPage{
		RecordingID: recordingID,
		Offset:      offset,
		Limit:       limit,
		Total:       total,
		HasMore:     end < total,
		Text:        strings.Join(parts, "\n"),
		Segments:    pageSegments,
	}, nil
}

func (s *Service) consumeSegments(recordingID domain.ID, session RecorderSession, done chan<- struct{}) {
	defer close(done)
	for segment := range session.Segments() {
		if err := s.transcribeSegment(context.Background(), recordingID, segment); err != nil {
			s.markFailed(context.Background(), recordingID, "语音转文字失败，请稍后重试")
		}
	}
}

func (s *Service) autoStopRecording(recordingID domain.ID, done <-chan struct{}, after time.Duration) {
	timer := time.NewTimer(after)
	defer timer.Stop()
	select {
	case <-timer.C:
		_, _ = s.Stop(context.Background(), recordingID)
	case <-done:
		return
	}
}

func (s *Service) transcribeSegment(ctx context.Context, recordingID domain.ID, segment RecordedSegment) error {
	audio, err := os.ReadFile(segment.AudioPath)
	if err != nil {
		return err
	}
	text, err := s.Transcriber.Transcribe(ctx, speech.TranscriptionRequest{
		Audio:      audio,
		Format:     "wav",
		SampleRate: 16000,
		Languages:  []string{"zh", "en"},
	})
	if err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return s.Store.AddAudioRecordingSegment(ctx, domain.AudioRecordingSegment{
		ID:          domain.NewID("seg"),
		RecordingID: recordingID,
		Index:       segment.Index,
		AudioPath:   segment.AudioPath,
		Text:        text,
		StartedAt:   segment.StartedAt,
		EndedAt:     segment.EndedAt,
		CreatedAt:   s.now(),
	})
}

func (s *Service) markFailed(ctx context.Context, recordingID domain.ID, message string) {
	recording, err := s.Store.GetAudioRecording(ctx, recordingID)
	if err != nil {
		return
	}
	recording.Status = domain.AudioRecordingStatusFailed
	recording.ErrorMessage = message
	recording.UpdatedAt = s.now()
	_ = s.Store.UpdateAudioRecording(ctx, recording)
}

func (s *Service) statusForRecording(ctx context.Context, recording domain.AudioRecording) (StatusResult, error) {
	segments, err := s.Store.ListAudioRecordingSegments(ctx, recording.ID)
	if err != nil {
		return StatusResult{}, err
	}
	return StatusResult{Recording: recording, SegmentCount: len(segments)}, nil
}

func (s *Service) activeRecording(recordingID domain.ID) *activeRecording {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil {
		return nil
	}
	return s.active[recordingID]
}

func (s *Service) removeActive(recordingID domain.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, recordingID)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) rootPath() string {
	if strings.TrimSpace(s.RootPath) != "" {
		return s.RootPath
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".nocode", "recordings")
	}
	return filepath.Join(home, ".nocode", "recordings")
}

func segmentFilename(index int) string {
	return fmt.Sprintf("%06d.wav", index)
}
