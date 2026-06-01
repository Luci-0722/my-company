package channels

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/groups"
	"nocode_go/internal/logging"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/teammanager"
	"nocode_go/internal/teams"
)

// RouteResult 描述一条外部消息的路由结果。
type RouteResult struct {
	Kind           string
	Reason         string
	ConversationID domain.ID
	MessageID      domain.ID
	RunID          domain.ID
	ReplyText      string
}

// Router 把外部通道消息路由成本地 conversation、message 和 run。
type Router struct {
	store   store.Store
	runtime *runtime.Runtime
	mu      sync.Mutex
	locks   map[string]*sync.Mutex
	// StartRun 用于启动带取消注册的 run；为 nil 时直接起 goroutine 调用 runtime.Run。
	StartRun func(runID domain.ID, input runtime.RunInput)
}

// NewRouter 创建通道路由器。
func NewRouter(store store.Store, runtime *runtime.Runtime) *Router {
	return &Router{
		store:   store,
		runtime: runtime,
		locks:   map[string]*sync.Mutex{},
	}
}

// RouteMessage 按外部聊天绑定路由消息，并异步启动 agent run。
// 消息以 "/" 开头时按斜杠命令处理，不触发 agent run。
func (r *Router) RouteMessage(ctx context.Context, message ChannelMessage, workspacePath string) (RouteResult, error) {
	lock := r.chatLock(message.Source.ChannelID, message.Source.ExternalChatID)
	lock.Lock()
	defer lock.Unlock()

	initialSettings, err := r.store.GetSettings(ctx)
	if err != nil {
		return RouteResult{}, err
	}
	if IsSeen(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalMessageID) {
		logging.Component("channel").Info("外部消息已跳过",
			"channel", message.Source.ChannelID,
			"reason", "duplicate",
		)
		return RouteResult{Kind: "skipped", Reason: "duplicate"}, nil
	}

	// 斜杠命令处理：/new, /list, /switch
	if cmd, args, isSlash := parseSlashCommand(message.Text); isSlash {
		result, err := r.handleSlashCommand(ctx, message, cmd, args, workspacePath, &initialSettings)
		if err != nil {
			logging.Component("channel").Warn("外部斜杠命令处理失败",
				"channel", message.Source.ChannelID,
				"command", cmd,
				logging.ErrorAttr(err),
			)
			return result, err
		}
		logging.Component("channel").Info("外部斜杠命令处理完成",
			"channel", message.Source.ChannelID,
			"command", cmd,
			"result_kind", result.Kind,
		)
		return result, nil
	}

	binding, ok := GetBinding(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalChatID)
	if ok {
		exists, err := r.conversationExists(ctx, binding.ConversationID)
		if err != nil {
			return RouteResult{}, err
		}
		ok = exists
	}
	if !ok {
		if targetConversation, targetAgentID, targetOk := r.defaultChannelTarget(ctx, initialSettings.Channels); targetOk {
			initialSettings.Channels, binding = BindConversationTarget(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, targetConversation.ID, targetAgentID, targetConversation.WorkspacePath)
		} else {
			resolvedWorkspace, err := resolveWorkspace(resolveWorkspacePath(workspacePath, initialSettings.Channels.DefaultWorkspacePath))
			if err != nil {
				return RouteResult{}, err
			}
			conversation, err := r.newChannelConversation(ctx, message, resolvedWorkspace)
			if err != nil {
				return RouteResult{}, err
			}
			conversation, err = employees.BindConversationParticipants(ctx, r.store, conversation, conversation.CreatedAt)
			if err != nil {
				return RouteResult{}, err
			}
			if err := r.store.CreateConversation(ctx, conversation); err != nil {
				return RouteResult{}, err
			}
			initialSettings.Channels, binding = BindConversationTarget(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, conversation.ID, firstParticipantID(conversation), resolvedWorkspace)
		}
	}

	conversation, err := r.store.GetConversation(ctx, binding.ConversationID)
	if err != nil {
		return RouteResult{}, err
	}
	targetAgentID := ""
	if binding.AgentID != "" && conversationHasParticipant(conversation, binding.AgentID) {
		targetAgentID = binding.AgentID
	} else if len(conversation.Participants) > 0 {
		targetAgentID = conversation.Participants[0].ID
	}
	userMessage := newChannelUserMessage(binding.ConversationID, targetAgentID, message.Text)
	if err := r.store.AddMessage(ctx, userMessage); err != nil {
		return RouteResult{}, err
	}
	initialSettings.Channels, binding = BindConversationTarget(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, binding.ConversationID, targetAgentID, binding.WorkspacePath)
	initialSettings.Channels = SaveBindingContextToken(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, message.ContextToken)
	initialSettings.Channels, _ = MarkSeen(initialSettings.Channels, message.Source.ChannelID, message.Source.ExternalMessageID)
	if err := r.store.SaveSettings(ctx, initialSettings); err != nil {
		return RouteResult{}, err
	}
	runID := domain.NewID("run")
	if r.StartRun != nil {
		r.StartRun(runID, runtime.RunInput{
			RunID:              runID,
			ConversationID:     binding.ConversationID,
			AgentID:            domain.ID(targetAgentID),
			MessageID:          userMessage.ID,
			ToolPermissionMode: runtime.ToolPermissionFullAccess,
		})
	} else {
		go func() {
			if r.runtime == nil {
				return
			}
			_, _ = r.runtime.Run(context.Background(), runtime.RunInput{
				RunID:              runID,
				ConversationID:     binding.ConversationID,
				AgentID:            domain.ID(targetAgentID),
				MessageID:          userMessage.ID,
				ToolPermissionMode: runtime.ToolPermissionFullAccess,
			})
		}()
	}
	logging.Component("channel").Info("外部消息已路由到 run",
		"channel", message.Source.ChannelID,
		"conversation_id", binding.ConversationID,
		"agent_id", targetAgentID,
		"message_id", userMessage.ID,
		"run_id", runID,
	)
	return RouteResult{
		Kind:           "routed",
		ConversationID: binding.ConversationID,
		MessageID:      userMessage.ID,
		RunID:          runID,
	}, nil
}

// resolveWorkspacePath 按优先级返回工作区路径：显式值 > 渠道默认值 > "."
func resolveWorkspacePath(explicit, defaultPath string) string {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		return explicit
	}
	if defaultPath = strings.TrimSpace(defaultPath); defaultPath != "" {
		return defaultPath
	}
	return "."
}

// parseSlashCommand 解析斜杠命令，返回命令名和参数字符串。
func parseSlashCommand(text string) (command string, args string, ok bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "/") {
		return "", "", false
	}
	parts := strings.Fields(t)
	if len(parts) == 0 {
		return "", "", false
	}
	command = strings.ToLower(parts[0])
	if len(parts) > 1 {
		args = strings.Join(parts[1:], " ")
	}
	return command, args, true
}

// handleSlashCommand 执行斜杠命令并返回路由结果。
func (r *Router) handleSlashCommand(ctx context.Context, message ChannelMessage, cmd, args, workspacePath string, settings *domain.Settings) (RouteResult, error) {
	var replyText string
	var cmdErr error

	switch cmd {
	case "/new":
		replyText, cmdErr = r.cmdNew(ctx, message, args, workspacePath, settings)
	case "/list":
		replyText, cmdErr = r.cmdList(ctx, message, settings)
	case "/switch":
		replyText, cmdErr = r.cmdSwitch(ctx, message, args, settings)
	default:
		replyText = fmt.Sprintf("未知命令: %s\n支持的命令: /new, /list, /switch", cmd)
	}

	// 标记已读并保存上下文 Token
	settings.Channels, _ = MarkSeen(settings.Channels, message.Source.ChannelID, message.Source.ExternalMessageID)
	settings.Channels = SaveBindingContextToken(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, message.ContextToken)
	if saveErr := r.store.SaveSettings(ctx, *settings); saveErr != nil {
		return RouteResult{}, saveErr
	}

	if cmdErr != nil {
		return RouteResult{Kind: "command_error", ReplyText: replyText}, cmdErr
	}
	return RouteResult{Kind: "command", ReplyText: replyText}, nil
}

// cmdNew 处理 /new [path] — 新建会话并切换到该会话。
func (r *Router) cmdNew(ctx context.Context, message ChannelMessage, args, workspacePath string, settings *domain.Settings) (string, error) {
	wsPath := strings.TrimSpace(args)
	if wsPath == "" {
		wsPath = resolveWorkspacePath(workspacePath, settings.Channels.DefaultWorkspacePath)
	}
	resolvedWorkspace, err := resolveWorkspace(wsPath)
	if err != nil {
		return fmt.Sprintf("工作区路径无法解析: %s", err), nil
	}

	now := time.Now().UTC()
	conversationTeam, participants, err := r.defaultConversationTeam(ctx, now)
	if err != nil {
		return "", err
	}
	conversation := domain.Conversation{
		ID:            domain.NewID("conv"),
		Kind:          domain.ConversationKindTeam,
		Title:         channelConversationTitle(message),
		ThreadID:      domain.NewID("thread"),
		Team:          conversationTeam,
		Participants:  participants,
		WorkspacePath: resolvedWorkspace,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	conversation, err = groups.AssignConversationGroupID(ctx, r.store, conversation)
	if err != nil {
		return "", fmt.Errorf("分配群号失败: %w", err)
	}
	conversation, err = teams.AssignTeamNumber(ctx, r.store, conversation)
	if err != nil {
		return "", fmt.Errorf("分配团队编号失败: %w", err)
	}
	conversation, err = employees.BindConversationParticipants(ctx, r.store, conversation, now)
	if err != nil {
		return "", fmt.Errorf("创建员工档案失败: %w", err)
	}
	if err := r.store.CreateConversation(ctx, conversation); err != nil {
		return "", fmt.Errorf("创建会话失败: %w", err)
	}

	settings.Channels, _ = BindConversationTarget(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, conversation.ID, firstParticipantID(conversation), resolvedWorkspace)
	return fmt.Sprintf("已创建新会话 %s 并切换到该会话。\n工作区: %s", conversation.ID, resolvedWorkspace), nil
}

// cmdList 处理 /list — 列出所有会话。
func (r *Router) cmdList(ctx context.Context, message ChannelMessage, settings *domain.Settings) (string, error) {
	conversations, err := r.store.ListConversations(ctx)
	if err != nil {
		return "", fmt.Errorf("获取会话列表失败: %w", err)
	}

	if len(conversations) == 0 {
		return "当前没有会话。使用 /new 创建一个新会话。", nil
	}

	curBinding, curBindingOk := GetBinding(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("你的会话列表 (共 %d 个):\n", len(conversations)))
	for i, conv := range conversations {
		current := ""
		if curBindingOk && conv.ID == curBinding.ConversationID {
			current = " (当前)"
		}
		workspace := conv.WorkspacePath
		if workspace == "" {
			workspace = "."
		}
		updated := conv.UpdatedAt.Format("01-02 15:04")
		b.WriteString(fmt.Sprintf("%d. %s    %s    %s%s\n", i+1, conv.ID, updated, workspace, current))
	}
	b.WriteString("\n使用 /switch <序号或ID> 切换会话")
	return b.String(), nil
}

// cmdSwitch 处理 /switch <序号或ID> — 切换当前绑定到另一个会话。
func (r *Router) cmdSwitch(ctx context.Context, message ChannelMessage, arg string, settings *domain.Settings) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "请指定会话 ID 或序号。\n使用 /list 查看所有会话。", nil
	}

	conversations, err := r.store.ListConversations(ctx)
	if err != nil {
		return "", fmt.Errorf("获取会话列表失败: %w", err)
	}

	var targetConv *domain.Conversation

	// 先按 ID 匹配
	for i, conv := range conversations {
		if string(conv.ID) == arg {
			targetConv = &conversations[i]
			break
		}
	}

	// 再按序号匹配
	if targetConv == nil {
		for i := range conversations {
			if fmt.Sprintf("%d", i+1) == arg {
				targetConv = &conversations[i]
				break
			}
		}
	}

	if targetConv == nil {
		return fmt.Sprintf("未找到会话: %s\n使用 /list 查看所有会话。", arg), nil
	}

	settings.Channels, _ = BindConversationTarget(settings.Channels, message.Source.ChannelID, message.Source.ExternalChatID, targetConv.ID, firstParticipantID(*targetConv), targetConv.WorkspacePath)
	wp := targetConv.WorkspacePath
	if wp == "" {
		wp = "."
	}
	return fmt.Sprintf("已切换到会话 %s\n工作区: %s", targetConv.ID, wp), nil
}

func (r *Router) conversationExists(ctx context.Context, conversationID domain.ID) (bool, error) {
	if conversationID == "" {
		return false, nil
	}
	if _, err := r.store.GetConversation(ctx, conversationID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *Router) defaultChannelTarget(ctx context.Context, settings domain.ChannelSettings) (domain.Conversation, string, bool) {
	if settings.DefaultConversationID != "" && settings.DefaultAgentID != "" {
		conversation, err := r.store.GetConversation(ctx, settings.DefaultConversationID)
		if err == nil && conversationHasParticipant(conversation, settings.DefaultAgentID) {
			return conversation, settings.DefaultAgentID, true
		}
	}
	conversations, err := r.store.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, "", false
	}
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		if participantID := firstParticipantID(conversation); participantID != "" {
			return conversation, participantID, true
		}
	}
	return domain.Conversation{}, "", false
}

func conversationHasParticipant(conversation domain.Conversation, agentID string) bool {
	for _, participant := range conversation.Participants {
		if participant.ID == agentID {
			return true
		}
	}
	return false
}

func firstParticipantID(conversation domain.Conversation) string {
	if len(conversation.Participants) == 0 {
		return ""
	}
	return conversation.Participants[0].ID
}

func (r *Router) chatLock(channelID string, externalChatID string) *sync.Mutex {
	key := channelID + ":" + externalChatID
	r.mu.Lock()
	defer r.mu.Unlock()
	lock := r.locks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		r.locks[key] = lock
	}
	return lock
}

func (r *Router) newChannelConversation(ctx context.Context, message ChannelMessage, workspacePath string) (domain.Conversation, error) {
	now := time.Now().UTC()
	conversationTeam, participants, err := r.defaultConversationTeam(ctx, now)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation := domain.Conversation{
		ID:            domain.NewID("conv"),
		Kind:          domain.ConversationKindTeam,
		Title:         channelConversationTitle(message),
		ThreadID:      domain.NewID("thread"),
		Team:          conversationTeam,
		Participants:  participants,
		WorkspacePath: workspacePath,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	conversation, err = groups.AssignConversationGroupID(ctx, r.store, conversation)
	if err != nil {
		return conversation, err
	}
	return teams.AssignTeamNumber(ctx, r.store, conversation)
}

func (r *Router) defaultConversationTeam(ctx context.Context, now time.Time) (domain.ConversationTeam, []domain.ConversationAgent, error) {
	manager := teammanager.New(r.store)
	config, err := manager.Resolve(ctx, "")
	if err == nil {
		if team, err := manager.ConversationTeamFromConfig(ctx, config); err == nil {
			if participants, err := manager.InitialParticipants(ctx, team, now); err == nil {
				return team, participants, nil
			}
		}
	}
	return domain.ConversationTeam{}, nil, fmt.Errorf("请先创建并启用团队和岗位")
}

func newChannelUserMessage(conversationID domain.ID, agentID string, text string) domain.Message {
	return domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        agentID,
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: text}},
		CreatedAt:      time.Now().UTC(),
	}
}

func channelConversationTitle(message ChannelMessage) string {
	source := message.Source
	if source.ChatType == "group" {
		label := source.SenderName
		if label == "" {
			label = lastRunes(source.ExternalChatID, 8)
		}
		return source.Label + "群聊 · " + label
	}
	if source.SenderName != "" {
		return source.Label + " · " + source.SenderName
	}
	return source.Label + " DM"
}

func resolveWorkspace(workspacePath string) (string, error) {
	path := strings.TrimSpace(workspacePath)
	if path == "" {
		path = "."
	}
	return filepath.Abs(path)
}

func lastRunes(value string, n int) string {
	runes := []rune(value)
	if len(runes) <= n {
		return value
	}
	return string(runes[len(runes)-n:])
}
