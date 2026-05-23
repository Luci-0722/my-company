package selfreview

import (
	"context"
	"sync"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

// Input 标识一次会话自审使用的会话和运行设置。
type Input struct {
	RunID           domain.ID `json:"runId"`
	ConversationID  domain.ID `json:"conversationId"`
	AgentID         string    `json:"agentId"`
	ReasoningEffort string    `json:"reasoningEffort"`
	Prompt          string    `json:"prompt"`
}

// Run 从会话管理器拿到当前 agent，fork 后追加自审消息并运行 fork。
func Run(ctx context.Context, rt *runtime.Runtime, input Input) (domain.Run, error) {
	mainAgent, err := rt.SessionManager().GetAgent(ctx, input.ConversationID, agent.Options{
		AgentID:         input.AgentID,
		ReasoningEffort: input.ReasoningEffort,
	})
	if err != nil {
		return domain.Run{}, err
	}
	reviewer := mainAgent.Fork()
	prompt := selfReviewPrompt
	if input.Prompt != "" {
		prompt += "\n\n用户在本次自审中额外要求关注以下问题：\n" + input.Prompt
	}
	reviewer.AppendUserText("self-review-user", prompt)
	reviewState := &selfReviewState{conversationID: input.ConversationID, store: rt.Store}
	reviewRuntime := *rt
	reviewRuntime.LLM = selfReviewLLM{Client: rt.LLM}
	reviewRuntime.Store = &selfReviewStore{Store: rt.Store, state: reviewState}
	reviewRuntime.EventLog = selfReviewReplayStore{ReplayStore: rt.EventLog, state: reviewState}
	reviewRuntime.Events = selfReviewPublisher{Publisher: rt.Events, state: reviewState}
	reviewRuntime.Outbound = nil
	reviewRuntime.Inbox = nil
	reviewer.WithRunner(&reviewRuntime)
	return reviewer.Run(ctx, agent.RunInput{
		RunID: input.RunID,
	})
}

const selfReviewPrompt = `You are running inside the harness I created for you. What feels awkward, inefficient, or worth improving?

Only comment on the harness, runtime, tools, permissions, context management, workflow, and frontend interaction.
Write in natural English, not JSON. Be specific and actionable, and separate high-value improvements from lower-priority experience issues.
Do not evaluate the user's request itself, do not continue the task, and do not request or call tools. For each issue, include evidence where possible, such as tool failures, repeated attempts, missing output, permission friction, context compaction, waiting time, file paths, command results, or UI behavior.`

type selfReviewState struct {
	mu             sync.Mutex
	conversationID domain.ID
	store          store.Store
	text           string
	path           string
	completed      bool
}

func (s *selfReviewState) captureAssistant(message domain.Message) {
	if message.ConversationID != s.conversationID || message.Role != domain.RoleAssistant {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.text = selfReviewMessageText(message.Content)
}

func (s *selfReviewState) complete(ctx context.Context) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.completed {
		return s.text, s.path, nil
	}
	if reviewer, ok := s.store.(store.SelfReviewStore); ok {
		path, err := reviewer.AppendSelfReview(ctx, s.conversationID, s.text)
		if err != nil {
			return s.text, s.path, err
		}
		s.path = path
	}
	s.completed = true
	return s.text, s.path, nil
}

type selfReviewStore struct {
	store.Store
	state *selfReviewState
}

func (s *selfReviewStore) AddMessage(ctx context.Context, message domain.Message) error {
	if message.ConversationID == s.state.conversationID && message.Role == domain.RoleAssistant {
		s.state.captureAssistant(message)
		return nil
	}
	return s.Store.AddMessage(ctx, message)
}

type selfReviewReplayStore struct {
	events.ReplayStore
	state *selfReviewState
}

func (s selfReviewReplayStore) AppendEvent(ctx context.Context, event domain.Event) error {
	if s.ReplayStore == nil {
		return nil
	}
	for _, translated := range s.state.translateEvent(ctx, event) {
		if err := s.ReplayStore.AppendEvent(ctx, translated); err != nil {
			return err
		}
	}
	return nil
}

type selfReviewPublisher struct {
	events.Publisher
	state *selfReviewState
}

func (p selfReviewPublisher) Publish(ctx context.Context, event domain.Event) error {
	if p.Publisher == nil {
		return nil
	}
	for _, translated := range p.state.translateEvent(ctx, event) {
		if err := p.Publisher.Publish(ctx, translated); err != nil {
			return err
		}
	}
	return nil
}

func (s *selfReviewState) translateEvent(ctx context.Context, event domain.Event) []domain.Event {
	switch event.Type {
	case domain.EventRunStarted:
		return []domain.Event{
			event,
			{
				ID:             domain.NewID("evt"),
				Type:           domain.EventSelfReviewStarted,
				RunID:          event.RunID,
				ConversationID: event.ConversationID,
				Payload:        map[string]any{"message": "Self review started"},
				CreatedAt:      event.CreatedAt,
			},
		}
	case domain.EventAssistantDelta:
		return []domain.Event{withEventType(event, domain.EventSelfReviewDelta)}
	case domain.EventAssistantThinking:
		return nil
	case domain.EventAssistantCompleted:
		text, path, err := s.complete(ctx)
		if err != nil {
			return []domain.Event{{
				ID:             domain.NewID("evt"),
				Type:           domain.EventRunFailed,
				RunID:          event.RunID,
				ConversationID: event.ConversationID,
				Payload:        map[string]any{"error": err.Error()},
				CreatedAt:      event.CreatedAt,
			}}
		}
		return []domain.Event{{
			ID:             domain.NewID("evt"),
			Type:           domain.EventSelfReviewCompleted,
			RunID:          event.RunID,
			ConversationID: event.ConversationID,
			Payload:        map[string]any{"path": path, "text": text},
			CreatedAt:      event.CreatedAt,
		}}
	case domain.EventRunCancelled, domain.EventRunFailed:
		s.mu.Lock()
		text := s.text
		s.mu.Unlock()
		return []domain.Event{
			{
				ID:             domain.NewID("evt"),
				Type:           domain.EventSelfReviewCompleted,
				RunID:          event.RunID,
				ConversationID: event.ConversationID,
				Payload:        map[string]any{"path": "", "text": text},
				CreatedAt:      event.CreatedAt,
			},
			event,
		}
	default:
		return []domain.Event{event}
	}
}

func withEventType(event domain.Event, eventType domain.EventType) domain.Event {
	event.Type = eventType
	return event
}

type selfReviewLLM struct {
	llm.Client
}

func selfReviewMessageText(blocks []domain.ContentBlock) string {
	for _, block := range blocks {
		if block.Type == domain.ContentText {
			return block.Text
		}
	}
	return ""
}

func (c selfReviewLLM) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	req.Tools = nil
	stream, err := c.Client.Stream(ctx, req)
	if err != nil {
		return nil, err
	}
	return selfReviewStream{Stream: stream}, nil
}

type selfReviewStream struct {
	llm.Stream
}

func (s selfReviewStream) Recv() (llm.Chunk, error) {
	for {
		chunk, err := s.Stream.Recv()
		if err != nil {
			return chunk, err
		}
		if chunk.Type == llm.ChunkToolCall {
			continue
		}
		return chunk, nil
	}
}
