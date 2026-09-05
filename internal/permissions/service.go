package permissions

import (
	"context"
	"errors"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// ToolSpec 是权限审批界面需要展示的工具信息。
type ToolSpec = domain.PermissionToolSpec

// Request 是一次工具执行前的授权请求。
type Request = domain.PermissionRequest

// Decision 是授权服务返回的决策。
type Decision = domain.PermissionDecision

var (
	// ErrAlreadyResolved 表示权限申请已经进入终态，不能重复处理。
	ErrAlreadyResolved = errors.New("权限申请已经处理")
)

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
	records store.Store
}

type pendingRequest struct {
	request Request
	result  chan Decision
}

// NewInteractiveService 创建一个人工审批服务。
func NewInteractiveService() *InteractiveService {
	return &InteractiveService{pending: make(map[domain.ID]pendingRequest)}
}

// AttachStore 为审批服务接入持久化存储，并使上次进程遗留的待审批申请失效。
func (s *InteractiveService) AttachStore(st store.Store) {
	if s == nil || st == nil {
		return
	}
	s.mu.Lock()
	s.records = st
	active := make(map[domain.ID]Request, len(s.pending))
	for id, item := range s.pending {
		active[id] = item.request
	}
	s.mu.Unlock()

	ctx := context.Background()
	stale, err := st.ListPermissionRecords(ctx, domain.PermissionRecordStatePending)
	if err == nil {
		for _, record := range stale {
			if _, ok := active[record.Request.ID]; ok {
				continue
			}
			record.Status = domain.PermissionRecordCancelled
			record.Reason = "服务已重启，本次权限申请已失效"
			record.ResolvedAt = time.Now().UTC()
			_ = st.UpdatePermissionRecord(ctx, record)
		}
	}
	for _, request := range active {
		if _, err := st.GetPermissionRecord(ctx, request.ID); err == nil {
			continue
		}
		_ = st.CreatePermissionRecord(ctx, domain.PermissionRecord{Request: request, Status: domain.PermissionRecordPending})
	}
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
	st := s.records
	if st != nil {
		if err := st.CreatePermissionRecord(ctx, domain.PermissionRecord{Request: request, Status: domain.PermissionRecordPending}); err != nil {
			s.mu.Unlock()
			return Decision{}, err
		}
	}
	s.pending[request.ID] = pendingRequest{request: request, result: ch}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		_, stillPending := s.pending[request.ID]
		if stillPending {
			delete(s.pending, request.ID)
		}
		st := s.records
		s.mu.Unlock()
		if stillPending && st != nil {
			record, err := st.GetPermissionRecord(context.Background(), request.ID)
			if err == nil && record.Status == domain.PermissionRecordPending {
				record.Status = domain.PermissionRecordCancelled
				record.Reason = "运行已结束，本次权限申请已失效"
				record.ResolvedAt = time.Now().UTC()
				_ = st.UpdatePermissionRecord(context.Background(), record)
			}
		}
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

// Records 返回审批中心需要展示的持久化权限记录。
func (s *InteractiveService) Records(ctx context.Context, state domain.PermissionRecordState) ([]domain.PermissionRecord, error) {
	s.mu.Lock()
	st := s.records
	if st == nil {
		records := make([]domain.PermissionRecord, 0, len(s.pending))
		if state != domain.PermissionRecordStateHandled {
			for _, item := range s.pending {
				records = append(records, domain.PermissionRecord{Request: item.request, Status: domain.PermissionRecordPending})
			}
		}
		s.mu.Unlock()
		return records, nil
	}
	s.mu.Unlock()
	return st.ListPermissionRecords(ctx, state)
}

// Resolve 批准或拒绝一个待审批请求。
func (s *InteractiveService) Resolve(id domain.ID, decision Decision) bool {
	_, err := s.ResolveRecord(context.Background(), id, decision)
	return err == nil
}

// ResolveRecord 原子持久化审批决定，并唤醒正在等待的运行。
func (s *InteractiveService) ResolveRecord(ctx context.Context, id domain.ID, decision Decision) (domain.PermissionRecord, error) {
	s.mu.Lock()
	item, ok := s.pending[id]
	if !ok {
		st := s.records
		s.mu.Unlock()
		if st == nil {
			return domain.PermissionRecord{}, store.ErrNotFound
		}
		record, err := st.GetPermissionRecord(ctx, id)
		if err != nil {
			return domain.PermissionRecord{}, err
		}
		if record.Status != domain.PermissionRecordPending {
			return domain.PermissionRecord{}, ErrAlreadyResolved
		}
		return domain.PermissionRecord{}, store.ErrNotFound
	}
	record := domain.PermissionRecord{Request: item.request, Status: domain.PermissionRecordPending}
	if s.records != nil {
		stored, err := s.records.GetPermissionRecord(ctx, id)
		if err != nil {
			s.mu.Unlock()
			return domain.PermissionRecord{}, err
		}
		if stored.Status != domain.PermissionRecordPending {
			s.mu.Unlock()
			return domain.PermissionRecord{}, ErrAlreadyResolved
		}
		record = stored
	}
	if decision.Allowed {
		record.Status = domain.PermissionRecordApproved
		if decision.Scope == "" {
			decision.Scope = domain.PermissionGrantOnce
		}
		record.GrantedScope = decision.Scope
	} else {
		record.Status = domain.PermissionRecordRejected
	}
	record.Reason = decision.Reason
	record.ResolvedAt = time.Now().UTC()
	if s.records != nil {
		if err := s.records.UpdatePermissionRecord(ctx, record); err != nil {
			s.mu.Unlock()
			return domain.PermissionRecord{}, err
		}
	}
	delete(s.pending, id)
	s.mu.Unlock()
	item.result <- decision
	return record, nil
}
