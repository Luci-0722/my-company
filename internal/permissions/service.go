package permissions

import (
	"context"
	"sync"
	"time"

	"nocode_go/internal/domain"
)

// ToolSpec 是权限审批界面需要展示的工具信息。
type ToolSpec struct {
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	Parameters     map[string]any `json:"parameters"`
	PermissionMode string         `json:"permissionMode"`
}

// Request 是一次工具执行前的授权请求。
type Request struct {
	ID            domain.ID       `json:"id"`
	RunID         domain.ID       `json:"runId"`
	ToolCall      domain.ToolCall `json:"toolCall"`
	ToolSpec      ToolSpec        `json:"toolSpec"`
	WorkspacePath string          `json:"workspacePath"`
	CreatedAt     time.Time       `json:"createdAt"`
}

// Decision 是授权服务返回的决策。
type Decision struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason,omitempty"`
}

// Service 决定工具调用是否允许执行。
type Service interface {
	Decide(ctx context.Context, request Request) (Decision, error)
}

// AllowAll 是开发阶段使用的宽松授权服务。
type AllowAll struct{}

// Decide 始终允许执行。
func (AllowAll) Decide(ctx context.Context, request Request) (Decision, error) {
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	return Decision{Allowed: true}, nil
}

// Pending 表示一个正在等待人工处理的授权请求。
type Pending struct {
	Request Request `json:"request"`
}

// InteractiveService 是内存中的人工审批服务。
type InteractiveService struct {
	mu      sync.Mutex
	pending map[domain.ID]pendingRequest
}

type pendingRequest struct {
	request Request
	result  chan Decision
}

// NewInteractiveService 创建一个人工审批服务。
func NewInteractiveService() *InteractiveService {
	return &InteractiveService{pending: make(map[domain.ID]pendingRequest)}
}

// Decide 创建待审批请求并阻塞等待批准或拒绝。
func (s *InteractiveService) Decide(ctx context.Context, request Request) (Decision, error) {
	if request.ID == "" {
		request.ID = domain.NewID("perm")
	}
	if request.CreatedAt.IsZero() {
		request.CreatedAt = time.Now().UTC()
	}
	ch := make(chan Decision, 1)
	s.mu.Lock()
	if s.pending == nil {
		s.pending = make(map[domain.ID]pendingRequest)
	}
	s.pending[request.ID] = pendingRequest{request: request, result: ch}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.pending, request.ID)
		s.mu.Unlock()
	}()

	select {
	case <-ctx.Done():
		return Decision{}, ctx.Err()
	case decision := <-ch:
		return decision, nil
	}
}

// List 返回当前待审批请求。
func (s *InteractiveService) List() []Pending {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]Pending, 0, len(s.pending))
	for _, item := range s.pending {
		items = append(items, Pending{Request: item.request})
	}
	return items
}

// Resolve 批准或拒绝一个待审批请求。
func (s *InteractiveService) Resolve(id domain.ID, decision Decision) bool {
	s.mu.Lock()
	item, ok := s.pending[id]
	if ok {
		delete(s.pending, id)
	}
	s.mu.Unlock()
	if !ok {
		return false
	}
	item.result <- decision
	return true
}
