package store

import (
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const defaultConversationTurnPageLimit = 50

type conversationTurnSelection struct {
	turns    []domain.ConversationTurn
	turnIDs  map[domain.ID]bool
	pageInfo ConversationTurnPageInfo
}

func selectConversationTurnPage(turns []domain.ConversationTurn, options ConversationTurnPageOptions) conversationTurnSelection {
	limit := options.Limit
	if limit <= 0 {
		limit = defaultConversationTurnPageLimit
	}
	if limit > 100 {
		limit = 100
	}
	sort.SliceStable(turns, func(i, j int) bool {
		if !turns[i].CreatedAt.Equal(turns[j].CreatedAt) {
			return turns[i].CreatedAt.Before(turns[j].CreatedAt)
		}
		return turns[i].ID < turns[j].ID
	})

	beforeTime, beforeID, hasBefore := parseConversationTurnCursor(options.Before)
	filtered := make([]domain.ConversationTurn, 0, len(turns))
	for _, turn := range turns {
		if options.AgentID != "" && turn.AgentID != options.AgentID {
			continue
		}
		if hasBefore && !turnBeforeCursor(turn, beforeTime, beforeID) {
			continue
		}
		filtered = append(filtered, turn)
	}
	start := len(filtered) - limit
	if start < 0 {
		start = 0
	}
	regular := append([]domain.ConversationTurn(nil), filtered[start:]...)
	selected := append([]domain.ConversationTurn(nil), regular...)
	selectedIDs := make(map[domain.ID]bool, len(selected))
	for _, turn := range selected {
		selectedIDs[turn.ID] = true
	}
	// 只有初始恢复需要强制合并全部非终态轮次；加载历史页不重复携带活动轮次。
	if !hasBefore {
		for _, turn := range turns {
			if options.AgentID != "" && turn.AgentID != options.AgentID {
				continue
			}
			if isTerminalRunStatus(turn.Status) || selectedIDs[turn.ID] {
				continue
			}
			selected = append(selected, turn)
			selectedIDs[turn.ID] = true
		}
		sort.SliceStable(selected, func(i, j int) bool {
			if !selected[i].CreatedAt.Equal(selected[j].CreatedAt) {
				return selected[i].CreatedAt.Before(selected[j].CreatedAt)
			}
			return selected[i].ID < selected[j].ID
		})
	}

	pageInfo := ConversationTurnPageInfo{TurnLimit: limit, HasMoreBefore: start > 0}
	if len(regular) > 0 {
		pageInfo.OldestCursor = formatConversationTurnCursor(regular[0])
		pageInfo.NewestCursor = formatConversationTurnCursor(regular[len(regular)-1])
	}
	return conversationTurnSelection{turns: selected, turnIDs: selectedIDs, pageInfo: pageInfo}
}

func buildConversationTurnSnapshots(selection conversationTurnSelection, runs []domain.Run, items []domain.ConversationItem) []ConversationTurnSnapshot {
	runsByTurn := make(map[domain.ID][]domain.Run)
	for _, run := range runs {
		if selection.turnIDs[run.TurnID] {
			runsByTurn[run.TurnID] = append(runsByTurn[run.TurnID], run)
		}
	}
	itemsByTurn := make(map[domain.ID][]domain.ConversationItem)
	for _, item := range items {
		if selection.turnIDs[item.TurnID] {
			itemsByTurn[item.TurnID] = append(itemsByTurn[item.TurnID], item)
		}
	}
	for turnID := range runsByTurn {
		sort.SliceStable(runsByTurn[turnID], func(i, j int) bool {
			if !runsByTurn[turnID][i].CreatedAt.Equal(runsByTurn[turnID][j].CreatedAt) {
				return runsByTurn[turnID][i].CreatedAt.Before(runsByTurn[turnID][j].CreatedAt)
			}
			return runsByTurn[turnID][i].ID < runsByTurn[turnID][j].ID
		})
	}
	for turnID := range itemsByTurn {
		sort.SliceStable(itemsByTurn[turnID], func(i, j int) bool {
			return itemsByTurn[turnID][i].Sequence < itemsByTurn[turnID][j].Sequence
		})
	}
	snapshots := make([]ConversationTurnSnapshot, 0, len(selection.turns))
	for _, turn := range selection.turns {
		snapshots = append(snapshots, ConversationTurnSnapshot{
			Turn: turn, Runs: runsByTurn[turn.ID], Items: itemsByTurn[turn.ID],
		})
	}
	return snapshots
}

// conversationEventsAfter 把游标后的追加项统一还原为 SSE 事件。
// 消息和通知也必须参与补发，否则快照完成到订阅建立之间会出现不可恢复的空窗。
func conversationEventsAfter(items []domain.ConversationItem, sequence int64) []domain.Event {
	out := make([]domain.Event, 0)
	for _, item := range items {
		if item.Sequence <= sequence {
			continue
		}
		if item.Kind == domain.ConversationItemEvent && item.Event != nil {
			event := *item.Event
			event.Sequence = item.Sequence
			out = append(out, event)
			continue
		}
		if (item.Kind == domain.ConversationItemMessage || item.Kind == domain.ConversationItemNotice) && item.Message != nil {
			out = append(out, domain.Event{
				Sequence:       item.Sequence,
				ID:             domain.ID("replay-" + string(item.ID)),
				Type:           domain.EventMessageAdded,
				RunID:          item.RunID,
				ConversationID: item.ConversationID,
				Payload:        map[string]any{"message": *item.Message},
				CreatedAt:      item.CreatedAt,
			})
		}
	}
	return out
}

func formatConversationTurnCursor(turn domain.ConversationTurn) string {
	return turn.CreatedAt.UTC().Format(time.RFC3339Nano) + "|turn:" + string(turn.ID)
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

func turnBeforeCursor(turn domain.ConversationTurn, beforeTime time.Time, beforeID string) bool {
	id := "turn:" + string(turn.ID)
	if turn.CreatedAt.Before(beforeTime) {
		return true
	}
	if turn.CreatedAt.After(beforeTime) {
		return false
	}
	return id < beforeID
}

func isTerminalRunStatus(status domain.RunStatus) bool {
	return status == domain.RunCompleted || status == domain.RunCancelled || status == domain.RunFailed
}
