package events

import (
	"context"
	"sync"

	"nocode_go/internal/domain"
)

// MemoryBus 是用于开发和测试的内存事件总线。
type MemoryBus struct {
	mu          sync.RWMutex
	events      []domain.Event
	subscribers map[domain.ID]map[chan domain.Event]struct{}
}

// NewMemoryBus 创建一个空的内存事件总线。
func NewMemoryBus() *MemoryBus {
	return &MemoryBus{
		subscribers: make(map[domain.ID]map[chan domain.Event]struct{}),
	}
}

// Publish 发布一个事件。
func (b *MemoryBus) Publish(ctx context.Context, event domain.Event) error {
	return b.AppendEvent(ctx, event)
}

// AppendEvent 向事件日志追加一个事件。
func (b *MemoryBus) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	b.events = append(b.events, event)
	subscribers := make([]chan domain.Event, 0, len(b.subscribers[event.RunID]))
	for subscriber := range b.subscribers[event.RunID] {
		subscribers = append(subscribers, subscriber)
	}
	b.mu.Unlock()

	for _, subscriber := range subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
	return nil
}

// ListRunEvents 按追加顺序返回某个 run 的事件。
func (b *MemoryBus) ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	events := make([]domain.Event, 0)
	for _, event := range b.events {
		if event.RunID == runID {
			events = append(events, event)
		}
	}
	return events, nil
}

// Events 返回所有已发布事件，主要用于测试。
func (b *MemoryBus) Events() []domain.Event {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return append([]domain.Event(nil), b.events...)
}

// Subscribe 订阅指定 run 的后续事件。
func (b *MemoryBus) Subscribe(runID domain.ID) (<-chan domain.Event, func()) {
	ch := make(chan domain.Event, 32)
	b.mu.Lock()
	if b.subscribers == nil {
		b.subscribers = make(map[domain.ID]map[chan domain.Event]struct{})
	}
	if b.subscribers[runID] == nil {
		b.subscribers[runID] = make(map[chan domain.Event]struct{})
	}
	b.subscribers[runID][ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if subscribers := b.subscribers[runID]; subscribers != nil {
			delete(subscribers, ch)
			if len(subscribers) == 0 {
				delete(b.subscribers, runID)
			}
		}
	}
	return ch, cancel
}
