package longmemory

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"nocode_go/internal/extensions"
)

var citationPattern = regexp.MustCompile(`(?is)\s*<oai-mem-citation>.*?<rollout_ids>(.*?)</rollout_ids>.*?</oai-mem-citation>`)

const citationStreamPrefix = "<oai-mem-citation>"

// ContributeThreadContext 为一个 Session 注入一份全项目共享导航。
func (m *Manager) ContributeThreadContext(ctx context.Context, request extensions.ContextRequest) ([]extensions.ContextContribution, error) {
	if !request.Settings.Company.LongMemory.Enabled {
		return nil, nil
	}
	suspended, err := m.store.RecallSuspended(ctx)
	if err != nil {
		return nil, err
	}
	if suspended {
		return nil, nil
	}
	content, err := m.workspace.ReadActiveFile(ctx, m.store, "memory_summary.md")
	if err != nil {
		if errorsIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	content = strings.TrimSpace(content)
	if content == "" || content == "v1" {
		return nil, nil
	}
	var builder strings.Builder
	builder.WriteString("<memory_summary>\n")
	builder.WriteString("下面是全公司、全项目共享的长期记忆导航。它只用于定位；需要用记忆支撑回答时，先使用 memory_search / memory_read 读取详细块和来源。\n\n")
	builder.WriteString(content)
	builder.WriteString("\n\n最终回答实际使用详细记忆时，附加 memory 工具返回格式中的隐藏 <oai-mem-citation> 引用；不要为仅注入的导航记账。\n")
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
	accessible, err := m.store.AccessibleRolloutIDs(ctx, ids)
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
			end := strings.Index(f.pending, "</oai-mem-citation>")
			if end < 0 {
				return output.String()
			}
			f.pending = f.pending[end+len("</oai-mem-citation>"):]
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

// Search 在全局 MEMORY.md 中执行轻量文本检索。
func (m *Manager) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	suspended, err := m.store.RecallSuspended(ctx)
	if err != nil || suspended {
		return nil, err
	}
	items, err := m.activeArtifactItems(ctx, "MEMORY.md")
	if err != nil {
		return nil, err
	}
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

func (m *Manager) readMemoryItem(ctx context.Context, id string) (MemoryItem, error) {
	items, err := m.activeArtifactItems(ctx, "MEMORY.md")
	if err != nil {
		return MemoryItem{}, err
	}
	for _, item := range items {
		if item.ID != id {
			continue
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
	known := knownRollouts(rollouts)
	// 已显式遗忘但尚待 Phase 2 清理时，旧 generation 仍可只读展示；
	// 引用计数仍由 phase2_selection 拒绝这些已删除来源。
	for _, match := range rolloutFilePattern.FindAllStringSubmatch(content, -1) {
		if _, ok := known[match[1]]; !ok {
			known[match[1]] = Rollout{ID: match[1], HasDirectHuman: true, DirectHumanMessageIDs: []string{"pending-forget"}}
		}
	}
	return parseMemoryArtifact(content, known, m.now())
}

var _ extensions.ThreadContextContributor = (*Manager)(nil)
var _ extensions.AssistantResponseProcessor = (*Manager)(nil)
var _ extensions.AssistantStreamContributor = (*Manager)(nil)
