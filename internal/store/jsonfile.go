package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"

	"gopkg.in/yaml.v3"
)

const (
	conversationFile = "conversation.json"
	employeesFile    = "employees.json"
	messagesFile     = "messages.json"
	runsFile         = "runs.json"
	eventsFile       = "events.json"
	selfReviewFile   = "self-review.md"
)

var settingsToolNames = []string{
	"recruit_employee",
	"list_positions",
	"list_employees",
	"send_message",
	"read_message",
	"read",
	"write",
	"edit",
	"glob",
	"grep",
	"bash",
	"web_search",
	"web_fetch",
	"todo_read",
	"todo_write",
	"invoke_skill",
}

// JSONFileStore 将配置写入 YAML，将会话状态按工作区和会话 ID 拆分保存。
type JSONFileStore struct {
	mu         sync.RWMutex
	path       string
	configPath string
	state      jsonState
	settings   domain.Settings
}

type jsonState struct {
	Employees     map[domain.ID]domain.Employee
	Conversations map[domain.ID]domain.Conversation
	Messages      map[domain.ID][]domain.Message
	Runs          map[domain.ID]domain.Run
	Events        map[domain.ID][]domain.Event
}

// NewJSONFileStore 创建并加载目录型 JSON store。
func NewJSONFileStore(path string) (*JSONFileStore, error) {
	return NewJSONFileStoreWithConfig(path, "")
}

// NewJSONFileStoreWithConfig 创建并加载运行状态目录和 YAML 配置文件。
func NewJSONFileStoreWithConfig(path string, configPath string) (*JSONFileStore, error) {
	store := &JSONFileStore{
		path:       path,
		configPath: configPath,
		state:      newJSONState(),
		settings:   domain.DefaultSettings(),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

// CreateEmployee 持久化一个公司员工档案。
func (s *JSONFileStore) CreateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Employees[employee.ID]; ok {
		return ErrAlreadyExists
	}
	s.state.Employees[employee.ID] = employee
	return s.saveEmployeesLocked()
}

// GetEmployee 根据工号加载员工档案。
func (s *JSONFileStore) GetEmployee(ctx context.Context, id domain.ID) (domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return domain.Employee{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	employee, ok := s.state.Employees[id]
	if !ok {
		return domain.Employee{}, ErrNotFound
	}
	return employee, nil
}

// ListEmployees 返回公司员工目录。
func (s *JSONFileStore) ListEmployees(ctx context.Context) ([]domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	employees := make([]domain.Employee, 0, len(s.state.Employees))
	for _, employee := range s.state.Employees {
		employees = append(employees, employee)
	}
	return employees, nil
}

// UpdateEmployee 持久化员工档案变更。
func (s *JSONFileStore) UpdateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Employees[employee.ID]; !ok {
		return ErrNotFound
	}
	s.state.Employees[employee.ID] = employee
	return s.saveEmployeesLocked()
}

// CreateConversation 持久化一个新会话。
func (s *JSONFileStore) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Conversations[conversation.ID] = conversation
	return s.saveConversationLocked(conversation.ID)
}

// GetConversation 根据 ID 加载一个会话。
func (s *JSONFileStore) GetConversation(ctx context.Context, id domain.ID) (domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return domain.Conversation{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conversation, ok := s.state.Conversations[id]
	if !ok {
		return domain.Conversation{}, ErrNotFound
	}
	return conversation, nil
}

// ListConversations 返回所有会话。
func (s *JSONFileStore) ListConversations(ctx context.Context) ([]domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conversations := make([]domain.Conversation, 0, len(s.state.Conversations))
	for _, conversation := range s.state.Conversations {
		conversations = append(conversations, conversation)
	}
	return conversations, nil
}

// UpdateConversation 持久化会话元数据变更。
func (s *JSONFileStore) UpdateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, ok := s.state.Conversations[conversation.ID]
	if !ok {
		return ErrNotFound
	}
	s.state.Conversations[conversation.ID] = conversation
	if err := s.saveConversationLocked(conversation.ID); err != nil {
		return err
	}
	if previous.WorkspacePath != conversation.WorkspacePath {
		_ = os.RemoveAll(s.conversationDir(previous))
	}
	return nil
}

// UpdateConversationParticipants 在存储锁内原子地修改会话，避免并发读-改-写竞态。
func (s *JSONFileStore) UpdateConversationParticipants(ctx context.Context, conversationID domain.ID, update func(domain.Conversation) (domain.Conversation, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.state.Conversations[conversationID]
	if !ok {
		return ErrNotFound
	}
	previous := conversation
	updated, err := update(conversation)
	if err != nil {
		return err
	}
	s.state.Conversations[conversationID] = updated
	if err := s.saveConversationLocked(conversationID); err != nil {
		return err
	}
	if previous.WorkspacePath != updated.WorkspacePath {
		_ = os.RemoveAll(s.conversationDir(previous))
	}
	return nil
}

// DeleteConversation 删除会话及其消息。
func (s *JSONFileStore) DeleteConversation(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.state.Conversations[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.state.Conversations, id)
	delete(s.state.Messages, id)
	for runID, run := range s.state.Runs {
		if run.ConversationID == id {
			delete(s.state.Runs, runID)
			delete(s.state.Events, runID)
		}
	}
	if s.path == "" {
		return nil
	}
	return os.RemoveAll(s.conversationDir(conversation))
}

// AddMessage 向会话记录追加一条消息。
func (s *JSONFileStore) AddMessage(ctx context.Context, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[message.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Messages[message.ConversationID] = append(s.state.Messages[message.ConversationID], message)
	return s.saveConversationLocked(message.ConversationID)
}

// ReplaceMessages 用修复后的完整消息列表覆盖会话记录。
func (s *JSONFileStore) ReplaceMessages(ctx context.Context, conversationID domain.ID, messages []domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[conversationID]; !ok {
		return ErrNotFound
	}
	s.state.Messages[conversationID] = append([]domain.Message(nil), messages...)
	return s.saveConversationLocked(conversationID)
}

// ListMessages 按写入顺序返回某个会话的消息。
func (s *JSONFileStore) ListMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Message(nil), s.state.Messages[conversationID]...), nil
}

// CreateRun 持久化一个新 run。
func (s *JSONFileStore) CreateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Conversations[run.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Runs[run.ID] = run
	return s.saveConversationLocked(run.ConversationID)
}

// GetRun 根据 ID 加载一个 run。
func (s *JSONFileStore) GetRun(ctx context.Context, id domain.ID) (domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return domain.Run{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.state.Runs[id]
	if !ok {
		return domain.Run{}, ErrNotFound
	}
	return run, nil
}

// UpdateRun 持久化 run 状态或元数据变更。
func (s *JSONFileStore) UpdateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Runs[run.ID]; !ok {
		return ErrNotFound
	}
	if _, ok := s.state.Conversations[run.ConversationID]; !ok {
		return ErrNotFound
	}
	s.state.Runs[run.ID] = run
	return s.saveConversationLocked(run.ConversationID)
}

// ListRunsByConversation 返回某个会话的 run。
func (s *JSONFileStore) ListRunsByConversation(ctx context.Context, conversationID domain.ID) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]domain.Run, 0)
	for _, run := range s.state.Runs {
		if run.ConversationID == conversationID {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// AppendEvent 向事件日志追加一个事件。
func (s *JSONFileStore) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.state.Runs[event.RunID]
	if !ok {
		return ErrNotFound
	}
	s.state.Events[event.RunID] = append(s.state.Events[event.RunID], event)
	return s.saveConversationLocked(run.ConversationID)
}

// ListRunEvents 按追加顺序返回某个 run 的事件。
func (s *JSONFileStore) ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Event(nil), s.state.Events[runID]...), nil
}

// GetSettings 读取 Web 设置。
func (s *JSONFileStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return normalizeSettings(s.settings), nil
}

// SaveSettings 保存 Web 设置。
func (s *JSONFileStore) SaveSettings(ctx context.Context, settings domain.Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = normalizeSettings(settings)
	return s.saveSettingsLocked()
}

// UpdateSettings 在锁内读取最新设置并写回修改后的设置，避免并发读改写互相覆盖。
func (s *JSONFileStore) UpdateSettings(ctx context.Context, update func(domain.Settings) (domain.Settings, error)) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := update(normalizeSettings(s.settings))
	if err != nil {
		return domain.Settings{}, err
	}
	s.settings = normalizeSettings(next)
	if err := s.saveSettingsLocked(); err != nil {
		return domain.Settings{}, err
	}
	return s.settings, nil
}

// AppendSelfReview 将自审结果追加到会话目录中的 self-review.md。
func (s *JSONFileStore) AppendSelfReview(ctx context.Context, conversationID domain.ID, content string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation, ok := s.state.Conversations[conversationID]
	if !ok {
		return "", ErrNotFound
	}
	if s.path == "" {
		return "", nil
	}
	dir := s.conversationDir(conversation)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, selfReviewFile)
	trimmed := strings.TrimSpace(content)
	entry := fmt.Sprintf("## Self Review %s\n\n%s\n\n", time.Now().Format(time.RFC3339), trimmed)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path, os.WriteFile(path, []byte("# Self Review\n\n"+entry), 0644)
	} else if err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer file.Close()
	_, err = file.WriteString(entry)
	return path, err
}

func (s *JSONFileStore) load() error {
	if err := s.loadSettings(); err != nil {
		return err
	}
	if err := s.loadEmployees(); err != nil {
		return err
	}
	return s.loadConversations()
}

func (s *JSONFileStore) loadSettings() error {
	if s.configPath == "" {
		return nil
	}
	data, err := os.ReadFile(s.configPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	settings := domain.DefaultSettings()
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return err
	}
	normalized := normalizeSettings(settings)
	s.settings = normalized
	if !reflect.DeepEqual(settings, normalized) {
		return s.saveSettingsLocked()
	}
	return nil
}

func (s *JSONFileStore) loadEmployees() error {
	if s.path == "" {
		return nil
	}
	var employees []domain.Employee
	if err := readOptionalJSON(filepath.Join(s.path, employeesFile), &employees); err != nil {
		return err
	}
	for _, employee := range employees {
		if employee.ID != "" {
			s.state.Employees[employee.ID] = employee
		}
	}
	return nil
}

func (s *JSONFileStore) loadConversations() error {
	if s.path == "" {
		return nil
	}
	if _, err := os.Stat(s.path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return filepath.WalkDir(s.path, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Name() != conversationFile {
			return nil
		}
		return s.loadConversationDir(filepath.Dir(path))
	})
}

func (s *JSONFileStore) loadConversationDir(dir string) error {
	var conversation domain.Conversation
	if err := readJSON(filepath.Join(dir, conversationFile), &conversation); err != nil {
		return err
	}
	if conversation.ID == "" {
		return nil
	}
	s.state.Conversations[conversation.ID] = conversation

	var messages []domain.Message
	if err := readOptionalJSON(filepath.Join(dir, messagesFile), &messages); err != nil {
		return err
	}
	s.state.Messages[conversation.ID] = messages

	var runs []domain.Run
	if err := readOptionalJSON(filepath.Join(dir, runsFile), &runs); err != nil {
		return err
	}
	for _, run := range runs {
		s.state.Runs[run.ID] = run
	}

	events := make(map[domain.ID][]domain.Event)
	if err := readOptionalJSON(filepath.Join(dir, eventsFile), &events); err != nil {
		return err
	}
	for runID, runEvents := range events {
		s.state.Events[runID] = runEvents
	}
	return nil
}

func (s *JSONFileStore) saveEmployeesLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	employees := make([]domain.Employee, 0, len(s.state.Employees))
	for _, employee := range s.state.Employees {
		employees = append(employees, employee)
	}
	return writeJSON(filepath.Join(s.path, employeesFile), employees)
}

func (s *JSONFileStore) saveConversationLocked(conversationID domain.ID) error {
	if s.path == "" {
		return nil
	}
	conversation, ok := s.state.Conversations[conversationID]
	if !ok {
		return ErrNotFound
	}
	dir := s.conversationDir(conversation)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, conversationFile), conversation); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, messagesFile), s.state.Messages[conversationID]); err != nil {
		return err
	}
	runs := make([]domain.Run, 0)
	events := make(map[domain.ID][]domain.Event)
	for runID, run := range s.state.Runs {
		if run.ConversationID != conversationID {
			continue
		}
		runs = append(runs, run)
		if runEvents := s.state.Events[runID]; len(runEvents) > 0 {
			events[runID] = runEvents
		}
	}
	if err := writeJSON(filepath.Join(dir, runsFile), runs); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, eventsFile), events)
}

func (s *JSONFileStore) saveSettingsLocked() error {
	if s.configPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.configPath), 0755); err != nil {
		return err
	}
	data, err := yaml.Marshal(s.settings)
	if err != nil {
		return err
	}
	// Windows: 确保文件可写，避免因只读属性导致写入失败
	if _, err := os.Stat(s.configPath); err == nil {
		os.Chmod(s.configPath, 0600)
	}
	return os.WriteFile(s.configPath, data, 0600)
}

func (s *JSONFileStore) conversationDir(conversation domain.Conversation) string {
	return filepath.Join(s.path, workspaceKey(conversation.WorkspacePath), string(conversation.ID))
}

func workspaceKey(workspacePath string) string {
	cleaned := filepath.Clean(strings.TrimSpace(workspacePath))
	if cleaned == "." {
		cleaned = "default"
	}
	base := sanitizePathPart(filepath.Base(cleaned))
	sum := sha256.Sum256([]byte(cleaned))
	return base + "-" + hex.EncodeToString(sum[:8])
}

func sanitizePathPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "." || value == string(filepath.Separator) {
		return "workspace"
	}
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			builder.WriteRune(r)
			continue
		}
		builder.WriteByte('_')
	}
	if builder.Len() == 0 {
		return "workspace"
	}
	return builder.String()
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func readOptionalJSON(path string, target any) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return readJSON(path, target)
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func newJSONState() jsonState {
	return jsonState{
		Employees:     make(map[domain.ID]domain.Employee),
		Conversations: make(map[domain.ID]domain.Conversation),
		Messages:      make(map[domain.ID][]domain.Message),
		Runs:          make(map[domain.ID]domain.Run),
		Events:        make(map[domain.ID][]domain.Event),
	}
}

func normalizeSettings(settings domain.Settings) domain.Settings {
	defaults := domain.DefaultSettings()
	if settings.Model.Temperature == 0 {
		settings.Model.Temperature = defaults.Model.Temperature
	}
	if settings.Model.MaxOutputTokens == 0 || settings.Model.MaxOutputTokens == 4096 {
		settings.Model.MaxOutputTokens = defaults.Model.MaxOutputTokens
	}
	if settings.Model.Providers == nil {
		settings.Model.Providers = []domain.ProviderSettings{}
	}
	if strings.TrimSpace(settings.Company.Owner.Title) == "" {
		settings.Company.Owner.Title = defaults.Company.Owner.Title
	}
	if strings.TrimSpace(settings.Company.Owner.Appearance) == "" {
		settings.Company.Owner.Appearance = defaults.Company.Owner.Appearance
	}
	if strings.TrimSpace(settings.Company.Assistant.AgentID) == "" {
		settings.Company.Assistant.AgentID = defaults.Company.Assistant.AgentID
	}
	if strings.TrimSpace(settings.Company.Assistant.Title) == "" {
		settings.Company.Assistant.Title = defaults.Company.Assistant.Title
	}
	if strings.TrimSpace(settings.Company.Assistant.Appearance) == "" {
		settings.Company.Assistant.Appearance = defaults.Company.Assistant.Appearance
	}
	if settings.Proxy.NoProxy == nil {
		settings.Proxy.NoProxy = []string{}
	}
	if settings.MCP.Servers == nil {
		settings.MCP.Servers = []domain.McpServerSettings{}
	}
	if settings.Channels.Connections == nil {
		settings.Channels.Connections = []domain.ChannelConnection{}
	}
	if settings.Channels.Bindings == nil {
		settings.Channels.Bindings = []domain.ChannelBinding{}
	}
	if settings.Channels.SeenMessages == nil {
		settings.Channels.SeenMessages = []domain.ChannelSeenMessage{}
	}
	if strings.TrimSpace(settings.Channels.DefaultWorkspacePath) == "" {
		settings.Channels.DefaultWorkspacePath = defaults.Channels.DefaultWorkspacePath
	}
	settings.Agents.Items = mergeBuiltInAgents(settings.Agents.Items)
	settings.Teams.Items = mergeBuiltInTeams(settings.Teams.Items)
	if settings.Teams.DefaultTeamID == "" || !enabledTeamExists(settings.Teams.Items, settings.Teams.DefaultTeamID) {
		settings.Teams.DefaultTeamID = firstEnabledTeamID(settings.Teams.Items)
	}
	return settings
}

func mergeBuiltInAgents(items []domain.AgentConfig) []domain.AgentConfig {
	defaults := resources.BuiltInAgentConfigs()
	if len(items) == 0 {
		return defaults
	}
	defaultByKey := make(map[string]domain.AgentConfig, len(defaults))
	for _, item := range defaults {
		defaultByKey[item.BuiltInKey] = item
		defaultByKey[item.ID] = item
	}
	seen := make(map[string]bool, len(items))
	out := make([]domain.AgentConfig, 0, len(items)+len(defaults))
	for _, item := range items {
		if item.BuiltInKey != "" {
			seen[item.BuiltInKey] = true
		}
		seen[item.ID] = true
		if item.BuiltIn {
			key := item.BuiltInKey
			if key == "" {
				key = item.ID
			}
			if builtin, ok := defaultByKey[key]; ok {
				out = append(out, builtin)
				continue
			}
			continue
		}
		defaultToolbox := domain.AgentToolboxConfig{}
		if defaultAgent, ok := defaultByKey[item.BuiltInKey]; ok {
			defaultToolbox = defaultAgent.Toolbox
		}
		item.Toolbox = normalizeAgentToolbox(item.Toolbox, defaultToolbox)
		out = append(out, item)
	}
	for _, item := range defaults {
		if seen[item.BuiltInKey] || seen[item.ID] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func mergeBuiltInTeams(items []domain.TeamConfig) []domain.TeamConfig {
	defaults := resources.BuiltInTeamConfigs()
	if len(items) == 0 {
		return defaults
	}
	defaultByKey := make(map[string]domain.TeamConfig, len(defaults))
	for _, item := range defaults {
		defaultByKey[item.BuiltInKey] = item
		defaultByKey[item.ID] = item
	}
	seen := make(map[string]bool, len(items))
	out := append([]domain.TeamConfig(nil), items...)
	for index, item := range out {
		if item.BuiltInKey != "" {
			seen[item.BuiltInKey] = true
		}
		seen[item.ID] = true
		if item.BuiltIn {
			key := item.BuiltInKey
			if key == "" {
				key = item.ID
			}
			if builtin, ok := defaultByKey[key]; ok {
				builtin.UserIdentity = item.UserIdentity
				out[index] = builtin
			}
		}
	}
	for _, item := range defaults {
		if seen[item.BuiltInKey] || seen[item.ID] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func enabledTeamExists(items []domain.TeamConfig, id string) bool {
	for _, item := range items {
		if item.ID == id && item.Enabled {
			return true
		}
	}
	return false
}

func firstEnabledTeamID(items []domain.TeamConfig) string {
	for _, item := range items {
		if item.Enabled {
			return item.ID
		}
	}
	return ""
}

func normalizeAgentToolbox(current domain.AgentToolboxConfig, defaults domain.AgentToolboxConfig) domain.AgentToolboxConfig {
	var removedUnknownTools bool
	current.Tools, removedUnknownTools = filterRegisteredTools(current.Tools)
	if removedUnknownTools && len(defaults.Tools) > 0 {
		current.Tools = appendMissingStrings(current.Tools, defaults.Tools)
	}
	if len(current.Tools) == 0 {
		current.Tools = cloneStrings(defaults.Tools)
	}
	if len(current.Skills) == 0 {
		current.Skills = cloneStrings(defaults.Skills)
	}
	if len(current.MCPServers) == 0 {
		current.MCPServers = cloneStrings(defaults.MCPServers)
	}
	return current
}

func filterRegisteredTools(values []string) ([]string, bool) {
	valid := registeredToolNames()
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	removed := false
	for _, raw := range values {
		name := strings.TrimSpace(raw)
		if name == "" {
			removed = true
			continue
		}
		if name != "*" && !valid[name] {
			removed = true
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, removed
}

func registeredToolNames() map[string]bool {
	names := make(map[string]bool, len(settingsToolNames))
	for _, name := range settingsToolNames {
		names[name] = true
	}
	return names
}

func appendMissingStrings(values []string, defaults []string) []string {
	seen := make(map[string]bool, len(values)+len(defaults))
	for _, value := range values {
		seen[value] = true
	}
	out := append([]string(nil), values...)
	for _, value := range defaults {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, len(values))
	copy(out, values)
	return out
}
