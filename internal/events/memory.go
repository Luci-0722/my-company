package events

import (
	"context"
	"log/slog"
	"sync"

	"nocode_go/internal/domain"
)

// MemoryBus 是用于开发和测试的内存事件总线。
type MemoryBus struct {
	mu                      sync.RWMutex
	events                  []domain.Event
	runSubscribers          map[domain.ID]map[chan domain.Event]struct{}
	conversationSubscribers map[domain.ID]map[chan domain.Event]struct{}
}

// NewMemoryBus 创建一个空的内存事件总线。
func NewMemoryBus() *MemoryBus {
	return &MemoryBus{
		runSubscribers:          make(map[domain.ID]map[chan domain.Event]struct{}),
		conversationSubscribers: make(map[domain.ID]map[chan domain.Event]struct{}),
	}
}

// Publish 发布一个事件。
func (b *MemoryBus) Publish(ctx context.Context, event domain.Event) error {
	return b.AppendEvent(ctx, event)
}

// PublishLive 只向当前订阅者发布事件，不写入内存事件列表。
func (b *MemoryBus) PublishLive(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.RLock()
	subscribers := b.subscribersForEventLocked(event)
	b.mu.RUnlock()
	publishToSubscribers(event, subscribers)
	return nil
}

// AppendEvent 向事件日志追加一个事件。
func (b *MemoryBus) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	b.events = append(b.events, event)
	subscribers := b.subscribersForEventLocked(event)
	b.mu.Unlock()

	publishToSubscribers(event, subscribers)
	return nil
}

func (b *MemoryBus) subscribersForEventLocked(event domain.Event) []chan domain.Event {
	subscribers := make([]chan domain.Event, 0, len(b.runSubscribers[event.RunID])+len(b.conversationSubscribers[event.ConversationID]))
	for subscriber := range b.runSubscribers[event.RunID] {
		subscribers = append(subscribers, subscriber)
	}
	if event.ConversationID != "" {
		for subscriber := range b.conversationSubscribers[event.ConversationID] {
			subscribers = append(subscribers, subscriber)
		}
	}
	return subscribers
}

func publishToSubscribers(event domain.Event, subscribers []chan domain.Event) {
	for _, subscriber := range subscribers {
		select {
		case subscriber <- event:
		default:
			slog.Warn("事件订阅者缓冲已满，事件被丢弃",
				"event_type", event.Type,
				"run_id", event.RunID,
				"conversation_id", event.ConversationID,
			)
		}
	}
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
	ch := make(chan domain.Event, 256)
	b.mu.Lock()
	if b.runSubscribers == nil {
		b.runSubscribers = make(map[domain.ID]map[chan domain.Event]struct{})
	}
	if b.runSubscribers[runID] == nil {
		b.runSubscribers[runID] = make(map[chan domain.Event]struct{})
	}
	b.runSubscribers[runID][ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if subscribers := b.runSubscribers[runID]; subscribers != nil {
			delete(subscribers, ch)
			if len(subscribers) == 0 {
				delete(b.runSubscribers, runID)
			}
		}
	}
	return ch, cancel
}

// SubscribeConversation 订阅指定会话的后续事件。
func (b *MemoryBus) SubscribeConversation(conversationID domain.ID) (<-chan domain.Event, func()) {
	ch := make(chan domain.Event, 512)
	b.mu.Lock()
	if b.conversationSubscribers == nil {
		b.conversationSubscribers = make(map[domain.ID]map[chan domain.Event]struct{})
	}
	if b.conversationSubscribers[conversationID] == nil {
		b.conversationSubscribers[conversationID] = make(map[chan domain.Event]struct{})
	}
	b.conversationSubscribers[conversationID][ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if subscribers := b.conversationSubscribers[conversationID]; subscribers != nil {
			delete(subscribers, ch)
			if len(subscribers) == 0 {
				delete(b.conversationSubscribers, conversationID)
			}
		}
	}
	return ch, cancel
}
