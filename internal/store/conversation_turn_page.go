package store

import (
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const defaultConversationTurnPageLimit = 20

type conversationTurn struct {
	id        string
	createdAt time.Time
	messageID domain.ID
	runIDs    []domain.ID
}

type conversationTurnSelection struct {
	messages []domain.Message
	runs     []domain.Run
	runIDs   []domain.ID
	pageInfo ConversationTurnPageInfo
}

func selectConversationTurnPage(messages []domain.Message, runs []domain.Run, options ConversationTurnPageOptions) conversationTurnSelection {
	limit := options.Limit
	if limit <= 0 {
		limit = defaultConversationTurnPageLimit
	}
	sortMessages(messages)
	sortRuns(runs)

	userMessagesByID := make(map[domain.ID]domain.Message)
	runsByID := make(map[domain.ID]domain.Run, len(runs))
	runsByUserMessage := make(map[domain.ID][]domain.ID)
	for _, message := range messages {
		if message.Role == domain.RoleUser {
			userMessagesByID[message.ID] = message
		}
	}
	for _, run := range runs {
		runsByID[run.ID] = run
		if options.AgentID != "" && run.AgentID != options.AgentID {
			continue
		}
		if _, ok := userMessagesByID[run.UserMessageID]; ok {
			runsByUserMessage[run.UserMessageID] = append(runsByUserMessage[run.UserMessageID], run.ID)
		}
	}
	for messageID := range runsByUserMessage {
		sort.SliceStable(runsByUserMessage[messageID], func(i, j int) bool {
			return runLess(runsByID[runsByUserMessage[messageID][i]], runsByID[runsByUserMessage[messageID][j]])
		})
	}

	turns := make([]conversationTurn, 0, len(userMessagesByID))
	for _, message := range messages {
		if message.Role != domain.RoleUser {
			continue
		}
		messageRunIDs := runsByUserMessage[message.ID]
		if options.AgentID != "" && message.AgentID != options.AgentID && len(messageRunIDs) == 0 {
			continue
		}
		turn := conversationTurn{
			id:        "message:" + string(message.ID),
			createdAt: message.CreatedAt,
			messageID: message.ID,
			runIDs:    append([]domain.ID(nil), messageRunIDs...),
		}
		turns = append(turns, turn)
	}
	sort.SliceStable(turns, func(i, j int) bool {
		if !turns[i].createdAt.Equal(turns[j].createdAt) {
			return turns[i].createdAt.Before(turns[j].createdAt)
		}
		return turns[i].id < turns[j].id
	})

	beforeTime, beforeID, hasBefore := parseConversationTurnCursor(options.Before)
	filtered := make([]conversationTurn, 0, len(turns))
	for _, turn := range turns {
		if hasBefore && !turnBeforeCursor(turn, beforeTime, beforeID) {
			continue
		}
		filtered = append(filtered, turn)
	}
	start := len(filtered) - limit
	if start < 0 {
		start = 0
	}
	selected := append([]conversationTurn(nil), filtered[start:]...)
	selectedRunIDs := make(map[domain.ID]bool)
	selectedUserMessageIDs := make(map[domain.ID]bool)
	for _, turn := range selected {
		selectedUserMessageIDs[turn.messageID] = true
		for _, runID := range turn.runIDs {
			selectedRunIDs[runID] = true
		}
	}
	for _, run := range runs {
		if isTerminalRunStatus(run.Status) || selectedRunIDs[run.ID] {
			continue
		}
		if options.AgentID != "" && run.AgentID != options.AgentID {
			continue
		}
		if _, ok := userMessagesByID[run.UserMessageID]; !ok {
			continue
		}
		selectedRunIDs[run.ID] = true
		selectedUserMessageIDs[run.UserMessageID] = true
	}
	for userMessageID := range selectedUserMessageIDs {
		for _, runID := range runsByUserMessage[userMessageID] {
			selectedRunIDs[runID] = true
		}
	}

	selectedMessages := make([]domain.Message, 0)
	for _, message := range messages {
		if selectedUserMessageIDs[message.ID] {
			selectedMessages = append(selectedMessages, message)
			continue
		}
		if message.Role != domain.RoleTool && message.RunID != "" && selectedRunIDs[message.RunID] {
			selectedMessages = append(selectedMessages, message)
		}
	}

	selectedRuns := make([]domain.Run, 0, len(selectedRunIDs))
	for _, run := range runs {
		if selectedRunIDs[run.ID] {
			selectedRuns = append(selectedRuns, run)
		}
	}

	pageInfo := ConversationTurnPageInfo{TurnLimit: limit}
	if len(selected) > 0 {
		pageInfo.OldestCursor = formatConversationTurnCursor(selected[0])
		pageInfo.NewestCursor = formatConversationTurnCursor(selected[len(selected)-1])
	}
	pageInfo.HasMoreBefore = start > 0

	runIDs := make([]domain.ID, 0, len(selectedRuns))
	for _, run := range selectedRuns {
		runIDs = append(runIDs, run.ID)
	}
	return conversationTurnSelection{
		messages: selectedMessages,
		runs:     selectedRuns,
		runIDs:   runIDs,
		pageInfo: pageInfo,
	}
}

func sortMessages(messages []domain.Message) {
	sort.SliceStable(messages, func(i, j int) bool {
		if !messages[i].CreatedAt.Equal(messages[j].CreatedAt) {
			return messages[i].CreatedAt.Before(messages[j].CreatedAt)
		}
		return messages[i].ID < messages[j].ID
	})
}

func sortRuns(runs []domain.Run) {
	sort.SliceStable(runs, func(i, j int) bool {
		return runLess(runs[i], runs[j])
	})
}

func runLess(left domain.Run, right domain.Run) bool {
	if !left.CreatedAt.Equal(right.CreatedAt) {
		return left.CreatedAt.Before(right.CreatedAt)
	}
	return left.ID < right.ID
}

func isTerminalRunStatus(status domain.RunStatus) bool {
	return status == domain.RunCompleted || status == domain.RunCancelled || status == domain.RunFailed
}

func formatConversationTurnCursor(turn conversationTurn) string {
	return turn.createdAt.UTC().Format(time.RFC3339Nano) + "|" + turn.id
}

func parseConversationTurnCursor(cursor string) (time.Time, string, bool) {
	parts := strings.SplitN(cursor, "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", false
	}
	parsed, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", false
	}
	return parsed, parts[1], true
}

func turnBeforeCursor(turn conversationTurn, beforeTime time.Time, beforeID string) bool {
	if turn.createdAt.Before(beforeTime) {
		return true
	}
	if turn.createdAt.After(beforeTime) {
		return false
	}
	return turn.id < beforeID
}
