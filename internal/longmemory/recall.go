package longmemory

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"nocode_go/internal/extensions"
)

var citationPattern = regexp.MustCompile(`(?is)\s*<!--\s*longmemory-rollouts\s*:\s*([^>]*)-->`)

const citationStreamPrefix = "<!--longmemory-rollouts:"

// ContributeThreadContext 注入当前项目和老板偏好的小型导航，不注入其他项目正文。
func (m *Manager) ContributeThreadContext(ctx context.Context, request extensions.ContextRequest) ([]extensions.ContextContribution, error) {
	if !request.Settings.Company.LongMemory.Enabled {
		return nil, nil
	}
	items, err := m.activeArtifactItems(ctx, "memory_summary.md")
	if err != nil {
		if errorsIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	items = accessibleMemoryItems(items, request.Conversation.WorkspacePath)
	if len(items) == 0 {
		return nil, nil
	}
	const maxItems = 40
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	var builder strings.Builder
	builder.WriteString("<memory_summary>\n")
	builder.WriteString("下面是当前项目和老板偏好的长期记忆导航。需要更多细节或来源时使用 memory_search / memory_read；不要把其他项目的记忆用于当前项目。\n")
	for _, item := range items {
		content := strings.TrimSpace(item.Content)
		builder.WriteString("\n[" + item.ID + "; active_source_rollout_ids=" + strings.Join(item.SourceRolloutIDs, ",") + "]\n" + content + "\n")
	}
	builder.WriteString("\n如果最终回答实际使用了某条长期记忆，在回答末尾附加内部标记 <!--longmemory-rollouts: rollout-id-1,rollout-id-2-->。标记不会展示给用户；只填写 memory_search 或 memory_read 返回的 active source_rollout_ids。\n")
	builder.WriteString("</memory_summary>")
	return []extensions.ContextContribution{{Name: "memory_summary", Text: builder.String()}}, nil
}

// ProcessAssistantResponse 隐藏内部来源标记，并只给最终实际引用的 rollout 增加使用次数。
func (m *Manager) ProcessAssistantResponse(ctx context.Context, request extensions.AssistantResponseRequest) (string, error) {
	matches := citationPattern.FindAllStringSubmatch(request.Text, -1)
	clean := strings.TrimSpace(citationPattern.ReplaceAllString(request.Text, ""))
	if !request.Final || !request.Settings.Company.LongMemory.Enabled || len(matches) == 0 {
		return clean, nil
	}
	var ids []string
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		ids = append(ids, strings.FieldsFunc(match[1], func(current rune) bool {
			return current == ',' || current == '，' || unicode.IsSpace(current)
		})...)
	}
	accessible, err := m.store.AccessibleRolloutIDs(ctx, request.Conversation.WorkspacePath, ids)
	if err != nil {
		m.logger.Warn("长期记忆引用校验失败", "run_id", request.Run.ID, "error", err)
		return clean, nil
	}
	if err := m.store.MarkRolloutsUsed(ctx, accessible, string(request.Run.ID), time.Now().UTC()); err != nil {
		m.logger.Warn("长期记忆使用次数记账失败", "run_id", request.Run.ID, "error", err)
	}
	return clean, nil
}

// NewAssistantStreamFilter 在实时 delta 层隐藏长期记忆内部引用。
func (m *Manager) NewAssistantStreamFilter(extensions.AssistantStreamRequest) extensions.AssistantStreamFilter {
	return &citationStreamFilter{}
}

type citationStreamFilter struct {
	pending string
	inside  bool
}

func (f *citationStreamFilter) Push(text string) string {
	f.pending += text
	var output strings.Builder
	for f.pending != "" {
		if f.inside {
			end := strings.Index(f.pending, "-->")
			if end < 0 {
				return output.String()
			}
			f.pending = f.pending[end+3:]
			f.inside = false
			continue
		}
		if index := strings.Index(f.pending, citationStreamPrefix); index >= 0 {
			output.WriteString(f.pending[:index])
			f.pending = f.pending[index+len(citationStreamPrefix):]
			f.inside = true
			continue
		}
		keep := partialPrefixLength(f.pending, citationStreamPrefix)
		output.WriteString(f.pending[:len(f.pending)-keep])
		f.pending = f.pending[len(f.pending)-keep:]
		return output.String()
	}
	return output.String()
}

func (f *citationStreamFilter) Finish() string {
	if f.inside {
		f.pending = ""
		return ""
	}
	text := f.pending
	f.pending = ""
	return text
}

func partialPrefixLength(text, prefix string) int {
	max := len(prefix) - 1
	if len(text) < max {
		max = len(text)
	}
	for length := max; length > 0; length-- {
		if strings.HasSuffix(text, prefix[:length]) {
			return length
		}
	}
	return 0
}

// Search 在当前项目和老板偏好中执行轻量文本检索。
func (m *Manager) Search(ctx context.Context, workspacePath, query string, limit int) ([]SearchResult, error) {
	items, err := m.activeArtifactItems(ctx, "MEMORY.md")
	if err != nil {
		return nil, err
	}
	items = accessibleMemoryItems(items, workspacePath)
	query = strings.TrimSpace(strings.ToLower(query))
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	var result []SearchResult
	for _, item := range items {
		score := memoryTextScore(query, strings.ToLower(item.Content))
		if query != "" && score == 0 {
			continue
		}
		result = append(result, SearchResult{Item: item, Score: score})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Score != result[j].Score {
			return result[i].Score > result[j].Score
		}
		return result[i].Item.UpdatedAt.After(result[j].Item.UpdatedAt)
	})
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func memoryTextScore(query, content string) int {
	if query == "" {
		return 1
	}
	score := 0
	if strings.Contains(content, query) {
		score += 100 + len([]rune(query))
	}
	queryTokens := searchTokens(query)
	contentTokens := searchTokens(content)
	for token := range queryTokens {
		if contentTokens[token] {
			score += len([]rune(token))
		}
	}
	return score
}

func searchTokens(text string) map[string]bool {
	result := map[string]bool{}
	fields := strings.FieldsFunc(text, func(current rune) bool {
		return unicode.IsSpace(current) || unicode.IsPunct(current) || unicode.IsSymbol(current)
	})
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		result[field] = true
		runes := []rune(field)
		for index := 0; index+1 < len(runes); index++ {
			result[string(runes[index:index+2])] = true
		}
	}
	return result
}

func errorsIsNotFound(err error) bool {
	return err == errNotFound
}

func (m *Manager) readMemoryItem(ctx context.Context, workspacePath, id string) (MemoryItem, error) {
	items, err := m.activeArtifactItems(ctx, "MEMORY.md")
	if err != nil {
		return MemoryItem{}, err
	}
	for _, item := range items {
		if item.ID != id {
			continue
		}
		if item.Scope != ScopeBossPreference && item.WorkspacePath != workspacePath {
			return MemoryItem{}, fmt.Errorf("该记忆不属于当前项目")
		}
		return item, nil
	}
	return MemoryItem{}, errNotFound
}

func (m *Manager) activeArtifactItems(ctx context.Context, name string) ([]MemoryItem, error) {
	content, err := m.workspace.ReadActiveFile(ctx, m.store, name)
	if err != nil {
		return nil, err
	}
	rollouts, err := m.store.ListAllRollouts(ctx)
	if err != nil {
		return nil, err
	}
	if name == "memory_summary.md" {
		return parseSummaryArtifact(content, knownRollouts(rollouts), m.now())
	}
	return parseMemoryArtifact(content, knownRollouts(rollouts), m.now())
}

var _ extensions.ThreadContextContributor = (*Manager)(nil)
var _ extensions.AssistantResponseProcessor = (*Manager)(nil)
var _ extensions.AssistantStreamContributor = (*Manager)(nil)
