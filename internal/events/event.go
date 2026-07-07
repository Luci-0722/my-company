package events

import (
	"context"

	"nocode_go/internal/domain"
)

// Publisher 将实时事件发布给 SSE 等订阅者。
type Publisher interface {
	// Publish 发布一个事件。
	Publish(ctx context.Context, event domain.Event) error
}

// LivePublisher 只把事件发送给当前订阅者，不进入回放或持久化日志。
type LivePublisher interface {
	// PublishLive 发布仅当前连接可见的实时事件。
	PublishLive(ctx context.Context, event domain.Event) error
}

// ReplayStore 持久化并回放 run 事件。
type ReplayStore interface {
	// AppendEvent 向事件日志追加一个事件。
	AppendEvent(ctx context.Context, event domain.Event) error
	// ListRunEvents 按追加顺序返回某个 run 的事件。
	ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error)
}
