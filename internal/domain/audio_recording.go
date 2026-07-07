package domain

import "time"

// AudioRecordingStatus 表示一条本机录音的生命周期状态。
type AudioRecordingStatus string

const (
	// AudioRecordingStatusRecording 表示录音进程仍在接收麦克风音频。
	AudioRecordingStatusRecording AudioRecordingStatus = "recording"
	// AudioRecordingStatusStopped 表示录音已正常停止。
	AudioRecordingStatusStopped AudioRecordingStatus = "stopped"
	// AudioRecordingStatusFailed 表示录音或转写流程失败。
	AudioRecordingStatusFailed AudioRecordingStatus = "failed"
)

// AudioRecording 描述一次由 Agent 工具启动的本机录音。
type AudioRecording struct {
	ID             ID                   `json:"id"`
	Title          string               `json:"title,omitempty"`
	Status         AudioRecordingStatus `json:"status"`
	ConversationID ID                   `json:"conversationId,omitempty"`
	AgentID        string               `json:"agentId,omitempty"`
	DirectoryPath  string               `json:"directoryPath"`
	AudioPath      string               `json:"audioPath"`
	ErrorMessage   string               `json:"errorMessage,omitempty"`
	StartedAt      time.Time            `json:"startedAt"`
	StoppedAt      *time.Time           `json:"stoppedAt,omitempty"`
	UpdatedAt      time.Time            `json:"updatedAt"`
}

// AudioRecordingSegment 保存录音中的一个短音频分段及其转写结果。
type AudioRecordingSegment struct {
	ID          ID        `json:"id"`
	RecordingID ID        `json:"recordingId"`
	Index       int       `json:"index"`
	AudioPath   string    `json:"audioPath"`
	Text        string    `json:"text"`
	StartedAt   time.Time `json:"startedAt"`
	EndedAt     time.Time `json:"endedAt"`
	CreatedAt   time.Time `json:"createdAt"`
}

// AudioRecordingFilter 描述录音列表过滤条件。
type AudioRecordingFilter struct {
	Status AudioRecordingStatus
}
