package memory

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/go-ego/gse"

	"nocode_go/internal/resources"
)

const memoryAnalyzerMaxTokenFrequency = 20

var (
	memoryAnalyzerCodeTokenPattern = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._:/-]*`)
	memoryAnalyzerHanPattern       = regexp.MustCompile(`[\p{Han}]+`)
	memoryAnalyzerCache            sync.Map
	defaultMemoryAnalyzer          MemoryAnalyzer = NewMemoryAnalyzer(resources.MemoryDomainDictionary())
)

// MemoryAnalyzer 负责把 query 和 Markdown 内容切成可供 BM25 统计的 token。
type MemoryAnalyzer interface {
	Analyze(text string) []string
}

// CJKBigramAnalyzer 使用连续双字窗口做中文兜底召回。
type CJKBigramAnalyzer struct{}

func (CJKBigramAnalyzer) Analyze(text string) []string {
	matches := memoryAnalyzerHanPattern.FindAllString(text, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		out = append(out, memorySearchHanWindows(match)...)
	}
	return out
}

type GSEMemoryAnalyzer struct {
	segmenter   gse.Segmenter
	domainTerms []string
	fallback    CJKBigramAnalyzer
}

// NewMemoryAnalyzer 创建用于记忆搜索的分词器。
func NewMemoryAnalyzer(domainDictionary string) MemoryAnalyzer {
	if cached, ok := memoryAnalyzerCache.Load(domainDictionary); ok {
		return cached.(MemoryAnalyzer)
	}
	terms := parseMemoryDomainTerms(domainDictionary)
	segmenter, err := gse.NewEmbed()
	analyzer := GSEMemoryAnalyzer{
		domainTerms: terms,
		fallback:    CJKBigramAnalyzer{},
	}
	if err != nil {
		return analyzer
	}
	segmenter.SkipLog = true
	segmenter.NotStop = true
	for _, term := range terms {
		_ = segmenter.AddTokenForce(term, 100000, "nz")
	}
	analyzer.segmenter = segmenter
	cached, _ := memoryAnalyzerCache.LoadOrStore(domainDictionary, analyzer)
	return cached.(MemoryAnalyzer)
}

func (a GSEMemoryAnalyzer) Analyze(text string) []string {
	normalized := strings.ToLower(strings.TrimSpace(text))
	if normalized == "" {
		return nil
	}
	tokens := make([]string, 0)
	tokens = append(tokens, a.domainTokens(normalized)...)
	tokens = append(tokens, a.gseTokens(normalized)...)
	tokens = append(tokens, memoryAnalyzerCodeTokens(normalized)...)
	tokens = append(tokens, a.fallback.Analyze(normalized)...)
	return capMemoryTokenFrequency(tokens, memoryAnalyzerMaxTokenFrequency)
}

func (a GSEMemoryAnalyzer) gseTokens(text string) []string {
	if a.segmenter.Dict == nil {
		return nil
	}
	segments := a.segmenter.CutSearch(text, true)
	out := make([]string, 0, len(segments))
	for _, segment := range segments {
		out = append(out, normalizeMemoryToken(segment))
	}
	return out
}

func (a GSEMemoryAnalyzer) domainTokens(text string) []string {
	out := make([]string, 0, len(a.domainTerms))
	for _, term := range a.domainTerms {
		count := strings.Count(text, term)
		for index := 0; index < count && index < memoryAnalyzerMaxTokenFrequency; index++ {
			out = append(out, term)
		}
	}
	return out
}

func parseMemoryDomainTerms(content string) []string {
	seen := map[string]bool{}
	terms := make([]string, 0)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		token := normalizeMemoryToken(line)
		if token == "" || seen[token] {
			continue
		}
		seen[token] = true
		terms = append(terms, token)
	}
	sort.SliceStable(terms, func(i, j int) bool {
		return utf8.RuneCountInString(terms[i]) > utf8.RuneCountInString(terms[j])
	})
	return terms
}

func memoryAnalyzerCodeTokens(text string) []string {
	matches := memoryAnalyzerCodeTokenPattern.FindAllString(text, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		out = append(out, normalizeMemoryToken(match))
	}
	return out
}

func normalizeMemoryToken(token string) string {
	token = strings.ToLower(strings.TrimSpace(token))
	token = strings.Trim(token, "`'\"“”‘’()[]{}<>，。！？；：、,!?;")
	if utf8.RuneCountInString(token) <= 1 {
		return ""
	}
	return token
}

func capMemoryTokenFrequency(tokens []string, maxFrequency int) []string {
	if maxFrequency <= 0 {
		return compactStringList(tokens)
	}
	out := make([]string, 0, len(tokens))
	counts := make(map[string]int, len(tokens))
	for _, token := range tokens {
		token = normalizeMemoryToken(token)
		if token == "" {
			continue
		}
		counts[token]++
		if counts[token] > maxFrequency {
			continue
		}
		out = append(out, token)
	}
	return out
}

func memorySearchHanWindows(text string) []string {
	runes := []rune(text)
	out := make([]string, 0, len(runes))
	if len(runes) <= 8 {
		out = append(out, string(runes))
	}
	for index := 0; index+1 < len(runes); index++ {
		out = append(out, string(runes[index:index+2]))
	}
	return compactStringList(out)
}
