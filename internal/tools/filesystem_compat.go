package tools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	embeddedripgrep "nocode_go/third_party/ripgrep"
)

const readToolOutputLimit = 64 * 1024

var cachedRipgrepPath struct {
	once sync.Once
	path string
	ok   bool
}

// ReadTool 按 Python 后端协议读取文本文件。
type ReadTool struct{}

// Spec 返回工具规格。
func (ReadTool) Spec() Spec {
	return Spec{
		Name:           "read",
		Description:    "读取允许访问的文本文件并返回带行号的文本片段；完全访问模式支持任意本地路径。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"file_path": map[string]any{"type": "string", "description": "文件路径，支持相对路径和绝对路径；受限模式仅允许授权项目目录或用户明确附带的文件。"},
			"offset":    map[string]any{"type": "integer", "description": "起始行号，从 1 开始，默认 1。"},
			"limit":     map[string]any{"type": "integer", "description": "最多读取多少行，默认 2000。"},
		}, []string{"file_path"}),
	}
}

// Execute 执行工具。
func (ReadTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	requestedPath := stringArg(exec.Call.Arguments, "file_path")
	target, err := resolveReadablePath(ctx, exec, requestedPath)
	if err != nil {
		return domain.ToolResult{}, err
	}
	content, err := readResolvedFileRange(
		exec,
		target,
		intArg(exec.Call.Arguments, "offset", 1),
		intArg(exec.Call.Arguments, "limit", 2000),
	)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

// resolveReadablePath 限制项目目录外读取只能命中当前会话明确附带的单个本地文件。
func resolveReadablePath(ctx context.Context, exec Execution, requestedPath string) (string, error) {
	target, workspaceErr := resolveExecutionPathForAccess(exec, requestedPath, domain.PermissionFilesystemRead, requestedReadPathIsDirectory(exec, requestedPath))
	if workspaceErr == nil {
		return target, nil
	}
	if !filepath.IsAbs(strings.TrimSpace(requestedPath)) {
		return "", workspaceErr
	}
	target, err := canonicalWorkspaceTarget(requestedPath)
	if err != nil {
		return "", err
	}
	if exec.Store == nil || exec.Conversation.ID == "" {
		return "", fmt.Errorf("该绝对路径不在授权项目目录内，也不是当前会话明确附带的本地文件")
	}
	messages, err := exec.Store.ListMessages(ctx, exec.Conversation.ID)
	if err != nil {
		return "", fmt.Errorf("校验本地文件授权失败: %w", err)
	}
	for _, message := range messages {
		for _, block := range message.Content {
			if block.Type != domain.ContentLocalFilePath {
				continue
			}
			reference, resolveErr := canonicalWorkspaceTarget(block.FilePath)
			if resolveErr == nil && sameReadPath(reference, target) {
				return target, nil
			}
		}
	}
	if _, _, required := RequiredPermissions(workspaceErr); required {
		return "", workspaceErr
	}
	return "", fmt.Errorf("该绝对路径不在授权项目目录内，也不是当前会话明确附带的本地文件")
}

func requestedReadPathIsDirectory(exec Execution, requestedPath string) bool {
	roots, err := canonicalWorkspaceRoots(exec.WorkspacePath, nil)
	if err != nil {
		return false
	}
	candidate := strings.TrimSpace(requestedPath)
	if candidate == "" {
		candidate = roots[0]
	} else if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(roots[0], candidate)
	}
	target, err := canonicalWorkspaceTarget(candidate)
	if err != nil {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && info.IsDir()
}

func sameReadPath(left string, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

// WriteTool 按 Python 后端协议覆盖写入文本文件。
type WriteTool struct{}

// Spec 返回工具规格。
func (WriteTool) Spec() Spec {
	return Spec{
		Name:           "write",
		Description:    "覆盖写入允许访问的文本文件。该工具会创建缺失的父目录。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"file_path": map[string]any{"type": "string", "description": "文件路径，支持相对路径和绝对路径；受限模式仅允许授权项目目录。"},
			"content":   map[string]any{"type": "string", "description": "完整文件内容。"},
		}, []string{"file_path", "content"}),
	}
}

// Execute 执行工具。
func (WriteTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	return writeWorkspaceFile(exec, stringArg(exec.Call.Arguments, "file_path"), stringArg(exec.Call.Arguments, "content"))
}

// EditTool 基于 Search/Replace 模式编辑文本文件。支持4层降级匹配。
type EditTool struct{}

// Spec 返回工具规格。
func (EditTool) Spec() Spec {
	return Spec{
		Name:           "edit",
		Description:    "在文件中查找 old_string 并替换为 new_string。old_string 必须包含足够上下文以唯一定位目标，或显式使用 replace_all 替换全部匹配。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"file_path":   map[string]any{"type": "string", "description": "文件路径；受限模式仅允许授权项目目录。"},
			"old_string":  map[string]any{"type": "string", "description": "要查找的旧文本（必填，不能为空）。必须包含足够上下文确保唯一匹配。"},
			"new_string":  map[string]any{"type": "string", "description": "替换后的新文本（可为空表示删除）。", "default": ""},
			"replace_all": map[string]any{"type": "boolean", "description": "替换所有匹配。L3/L4降级匹配时禁用。", "default": false},
			"match_mode":  map[string]any{"type": "string", "enum": []any{"auto", "exact"}, "description": "'auto'=先精确后自动降级（默认）；'exact'=只精确匹配。", "default": "auto"},
		}, []string{"file_path", "old_string"}),
	}
}

// Execute 执行编辑操作。
func (EditTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	target, err := resolveExecutionPathForAccesses(exec, stringArg(exec.Call.Arguments, "file_path"), false, domain.PermissionFilesystemRead, domain.PermissionFilesystemWrite)
	if err != nil {
		return domain.ToolResult{}, err
	}
	oldString := stringArg(exec.Call.Arguments, "old_string")
	if oldString == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "old_string 不能为空", IsError: true}, nil
	}
	newString := stringArg(exec.Call.Arguments, "new_string")
	replaceAll := boolArg(exec.Call.Arguments, "replace_all")
	matchMode := stringArg(exec.Call.Arguments, "match_mode")
	if matchMode == "" {
		matchMode = "auto"
	}
	return editBySearchReplace(exec.Call.ID, exec.Call.Name, target, oldString, newString, replaceAll, matchMode)
}

// 匹配层级
type matchLevel int

const (
	matchLevelExact   matchLevel = 1
	matchLevelTrimmed matchLevel = 2
	matchLevelQuotes  matchLevel = 3
	matchLevelIndent  matchLevel = 4
)

func (l matchLevel) String() string {
	switch l {
	case matchLevelExact:
		return "精确匹配"
	case matchLevelTrimmed:
		return "L2行尾空白归一"
	case matchLevelQuotes:
		return "L3引号归一"
	case matchLevelIndent:
		return "L4缩进去敏感"
	default:
		return "未知"
	}
}

// 文件级并发锁
var editFileMu sync.Map

func acquireEditLock(path string, timeout time.Duration) (func(), error) {
	v, _ := editFileMu.LoadOrStore(path, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	acquired := make(chan struct{}, 1)
	go func() {
		mu.Lock()
		acquired <- struct{}{}
	}()
	select {
	case <-acquired:
		return mu.Unlock, nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("文件 %s 被其他工具锁定（超时 %v）", path, timeout)
	}
}

// editBySearchReplace Search/Replace 模式主函数。
func editBySearchReplace(callID domain.ID, callName string, target string, oldString, newString string, replaceAll bool, matchMode string) (domain.ToolResult, error) {
	// 关卡①：文件守卫
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return domain.ToolResult{ToolCallID: callID, Name: callName, Content: fmt.Sprintf("文件 %q 不存在", target), IsError: true}, nil
		}
		return domain.ToolResult{}, err
	}
	if info.Size() > 10*1024*1024 {
		return domain.ToolResult{ToolCallID: callID, Name: callName, Content: "文件超过 10MB，请使用 write 全量覆盖", IsError: true}, nil
	}
	if info.IsDir() {
		return domain.ToolResult{ToolCallID: callID, Name: callName, Content: fmt.Sprintf("路径 %q 是目录", target), IsError: true}, nil
	}

	raw, err := os.ReadFile(target)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if detectBinary(raw) {
		return domain.ToolResult{ToolCallID: callID, Name: callName, Content: "文件包含空字节，可能为二进制文件，禁止编辑", IsError: true}, nil
	}

	lineEnding := detectLineEnding(raw)
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")

	// 并发锁
	unlock, err := acquireEditLock(target, 30*time.Second)
	if err != nil {
		return domain.ToolResult{ToolCallID: callID, Name: callName, Content: err.Error(), IsError: true}, nil
	}
	defer unlock()

	// 匹配
	levels := []matchLevel{matchLevelExact, matchLevelTrimmed, matchLevelQuotes, matchLevelIndent}
	if matchMode == "exact" {
		levels = []matchLevel{matchLevelExact}
	}

	var matches []matchPosition
	var foundLevel matchLevel
	for _, level := range levels {
		matches = findMatches(content, oldString, level)
		if len(matches) == 0 {
			continue
		}
		foundLevel = level
		break
	}
	if len(matches) == 0 {
		return domain.ToolResult{ToolCallID: callID, Name: callName,
			Content: fmt.Sprintf("未找到匹配，已尝试全部 %d 层。建议先 read 确认文件内容。", len(levels)), IsError: true}, nil
	}

	// 多处匹配处理
	if len(matches) > 1 {
		if replaceAll {
			if foundLevel >= matchLevelQuotes {
				return domain.ToolResult{ToolCallID: callID, Name: callName,
					Content: fmt.Sprintf("%s 时禁止使用 replace_all（匹配范围可能过大）", foundLevel), IsError: true}, nil
			}
			if foundLevel == matchLevelTrimmed && len(matches) > 3 {
				return domain.ToolResult{ToolCallID: callID, Name: callName,
					Content: fmt.Sprintf("L2 匹配到 %d 处，超过上限(3)，请提供更精确的 old_string", len(matches)), IsError: true}, nil
			}
		} else {
			return domain.ToolResult{ToolCallID: callID, Name: callName,
				Content: fmt.Sprintf("找到 %d 处匹配，请扩大 old_string 的上下文确保唯一匹配，或确认需要全部替换后使用 replace_all=true", len(matches)), IsError: true}, nil
		}
	}

	m := matches[0]

	// 替换
	var newContent string
	// L4 缩进去敏感匹配时：保留文件原始缩进，应用到 new_string
	replaceText := newString
	if foundLevel == matchLevelIndent {
		matchedLines := strings.Split(m.matchedText, "\n")
		newLines := strings.Split(newString, "\n")
		for i := range newLines {
			if i < len(matchedLines) {
				matchedIndent := extractLeadingWhitespace(matchedLines[i])
				newLines[i] = matchedIndent + strings.TrimSpace(newLines[i])
			}
		}
		replaceText = strings.Join(newLines, "\n")
	}
	if replaceAll {
		newContent = strings.ReplaceAll(content, m.matchedText, replaceText)
	} else {
		newContent = content[:m.startPos] + replaceText + content[m.startPos+len(m.matchedText):]
	}

	writeContent := newContent
	if lineEnding == "\r\n" {
		writeContent = strings.ReplaceAll(newContent, "\n", "\r\n")
	}
	if err := os.WriteFile(target, []byte(writeContent), 0644); err != nil {
		return domain.ToolResult{}, err
	}

	lineDesc := fmt.Sprintf("第%d行", m.startLine)
	if m.endLine > m.startLine {
		lineDesc = fmt.Sprintf("第%d-%d行", m.startLine, m.endLine)
	}
	return domain.ToolResult{ToolCallID: callID, Name: callName,
		Content: fmt.Sprintf("已替换（%s，%s）", lineDesc, foundLevel)}, nil
}

// ---- 匹配函数 ----

type matchPosition struct {
	startLine   int
	endLine     int
	level       matchLevel
	matchedText string
	startPos    int
}

func findMatches(content string, oldString string, level matchLevel) []matchPosition {
	var searchIn string
	switch level {
	case matchLevelExact:
		searchIn = content
	case matchLevelTrimmed:
		searchIn = normalizeTrailingWhitespace(content)
		oldString = normalizeTrailingWhitespace(oldString)
	case matchLevelQuotes:
		searchIn = normalizeQuotes(normalizeTrailingWhitespace(content))
		oldString = normalizeQuotes(normalizeTrailingWhitespace(oldString))
	case matchLevelIndent:
		return findIndentMatches(content, oldString)
	}

	var results []matchPosition
	searchPos := 0
	contentSearchStart := 0
	for {
		pos := strings.Index(searchIn[searchPos:], oldString)
		if pos == -1 {
			break
		}
		absSearchPos := searchPos + pos
		matchedInSearch := searchIn[absSearchPos : absSearchPos+len(oldString)]
		origIdx := strings.Index(content[contentSearchStart:], matchedInSearch)
		if origIdx == -1 {
			break
		}
		actualPos := contentSearchStart + origIdx
		matchedText := content[actualPos : actualPos+len(matchedInSearch)]
		startLine := strings.Count(content[:actualPos], "\n") + 1
		endLine := startLine + strings.Count(matchedText, "\n")
		results = append(results, matchPosition{
			startLine: startLine, endLine: endLine,
			level: level, matchedText: matchedText,
			startPos: actualPos,
		})
		searchPos = absSearchPos + len(oldString)
		contentSearchStart = actualPos + len(matchedText)
		if level > matchLevelExact && len(results) >= 10 {
			break
		}
	}
	return results
}

func findIndentMatches(content, oldString string) []matchPosition {
	contentLines := strings.Split(content, "\n")
	oldLines := strings.Split(oldString, "\n")
	oldBodies := make([]string, len(oldLines))
	for i, line := range oldLines {
		oldBodies[i] = strings.TrimSpace(line)
	}
	var results []matchPosition
	lineStartPos := 0
	for i := 0; i <= len(contentLines)-len(oldLines); i++ {
		match := true
		matchedLines := make([]string, len(oldLines))
		for j := 0; j < len(oldLines); j++ {
			if strings.TrimSpace(contentLines[i+j]) != oldBodies[j] {
				match = false
				break
			}
			matchedLines[j] = contentLines[i+j]
		}
		if match {
			results = append(results, matchPosition{
				startLine: i + 1, endLine: i + len(oldLines),
				level:       matchLevelIndent,
				matchedText: strings.Join(matchedLines, "\n"),
				startPos:    lineStartPos,
			})
			if len(results) >= 3 {
				break
			}
		}
		lineStartPos += len(contentLines[i]) + 1
	}
	return results
}

// ---- 归一化函数 ----

func normalizeTrailingWhitespace(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Join(lines, "\n")
}

func normalizeQuotes(s string) string {
	return strings.NewReplacer(
		"\u2018", "'", "\u2019", "'",
		"\u201c", "\"", "\u201d", "\"",
	).Replace(s)
}

func extractLeadingWhitespace(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	return line[:len(line)-len(trimmed)]
}

func detectLineEnding(raw []byte) string {
	crlf, lfOnly := 0, 0
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\n' {
			if i > 0 && raw[i-1] == '\r' {
				crlf++
			} else {
				lfOnly++
			}
		}
	}
	if crlf > lfOnly {
		return "\r\n"
	}
	return "\n"
}

func detectBinary(raw []byte) bool {
	checkLen := len(raw)
	if checkLen > 512 {
		checkLen = 512
	}
	for i := 0; i < checkLen; i++ {
		if raw[i] == 0 {
			return true
		}
	}
	return false
}

func isHex(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// GlobTool 在指定目录内执行 glob 搜索。
type GlobTool struct{}

// Spec 返回工具规格。
func (GlobTool) Spec() Spec {
	return Spec{
		Name:           "glob",
		Description:    "在允许访问的目录内执行 glob 搜索，返回按修改时间降序排列的路径。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"pattern": map[string]any{"type": "string", "description": "glob 模式，例如 **/*.go。"},
			"path":    map[string]any{"type": "string", "description": "搜索起点目录，默认当前工作区；完全访问模式支持任意本地目录。"},
		}, []string{"pattern"}),
	}
}

// Execute 执行工具。
func (GlobTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	matches, err := globWorkspace(exec, defaultToolString(stringArg(exec.Call.Arguments, "path"), "."), stringArg(exec.Call.Arguments, "pattern"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	content := "未找到匹配。"
	if len(matches) > 0 {
		content = trimToolOutput(strings.Join(matches, "\n"), 64*1024)
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

// GrepTool 在工作区内搜索文本。
type GrepTool struct{}

// Spec 返回工具规格。
func (GrepTool) Spec() Spec {
	return Spec{
		Name:           "grep",
		Description:    "在允许访问的目录内搜索文本，支持正则、文件 glob、计数和文件名输出模式。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"pattern":       map[string]any{"type": "string", "description": "正则表达式。"},
			"path":          map[string]any{"type": "string", "description": "搜索起点目录，默认当前工作区；完全访问模式支持任意本地目录。"},
			"file_glob":     map[string]any{"type": "string", "description": "文件筛选 glob，例如 *.go。"},
			"output_mode":   map[string]any{"type": "string", "description": "content、files_with_matches 或 count。"},
			"context_lines": map[string]any{"type": "integer", "description": "content 模式下的上下文行数。"},
			"max_matches":   map[string]any{"type": "integer", "description": "最多返回多少条结果，默认 200。"},
		}, []string{"pattern"}),
	}
}

// Execute 执行工具。
func (GrepTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	content, err := grepWorkspace(ctx, exec, grepOptions{
		Pattern:      stringArg(exec.Call.Arguments, "pattern"),
		Path:         defaultToolString(stringArg(exec.Call.Arguments, "path"), "."),
		FileGlob:     defaultToolString(stringArg(exec.Call.Arguments, "file_glob"), "*"),
		OutputMode:   defaultToolString(stringArg(exec.Call.Arguments, "output_mode"), "content"),
		ContextLines: intArg(exec.Call.Arguments, "context_lines", 0),
		MaxMatches:   intArg(exec.Call.Arguments, "max_matches", 200),
	})
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

// BashTool 按 Python 后端协议执行 shell 命令。
type BashTool struct{}

// Spec 返回工具规格。
func (BashTool) Spec() Spec {
	return Spec{
		Name:           "bash",
		Description:    "在当前工作区执行 shell 命令并返回输出。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"command": map[string]any{"type": "string", "description": "要执行的 shell 命令。"},
			"timeout": map[string]any{"type": "integer", "description": "超时时间，单位秒，默认 30。"},
			"requested_permissions": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"description":          `仅当命令确实需要越过当前沙箱时声明最小权限申请；这只是申请，最终由用户决定。必须传对象 {"filesystem": [...], "network": [...]}，不得在外层包数组。`,
				"properties": map[string]any{
					"filesystem": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"properties": map[string]any{
								"path":      map[string]any{"type": "string", "description": "需要访问的绝对路径或相对主工作区的路径。"},
								"access":    map[string]any{"type": "string", "enum": []any{"read", "write"}},
								"recursive": map[string]any{"type": "boolean", "description": "是否需要访问整个目录子树。"},
							},
							"required": []any{"path", "access"},
						},
					},
					"network": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "需要访问的精确域名、*.example.com 子域通配符或 *。",
					},
				},
			},
			"justification": map[string]any{"type": "string", "description": "向用户解释为什么需要上述越界权限；说明本身不产生授权。"},
		}, []string{"command"}),
	}
}

// Execute 执行工具。
func (BashTool) Execute(ctx context.Context, execCtx Execution) (domain.ToolResult, error) {
	requested, justification, err := requestedBashPermissions(execCtx)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(requested) > 0 {
		return domain.ToolResult{}, &PermissionRequiredError{Resources: requested, Justification: justification}
	}
	return runShellCommand(ctx, execCtx, stringArg(execCtx.Call.Arguments, "command"), time.Duration(intArg(execCtx.Call.Arguments, "timeout", 30))*time.Second)
}

func writeWorkspaceFile(exec Execution, requested string, content string) (domain.ToolResult, error) {
	target, err := resolveExecutionPathForAccess(exec, requested, domain.PermissionFilesystemWrite, false)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return domain.ToolResult{}, err
	}
	if err := os.WriteFile(target, []byte(content), 0644); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: fmt.Sprintf("已写入 %s (%d bytes)", target, len(content))}, nil
}

func runShellCommand(ctx context.Context, execCtx Execution, command string, timeout time.Duration) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	workspace, err := resolveWorkspacePath(execCtx.WorkspacePath, execCtx.WorkspaceRoots, "")
	if err != nil {
		return domain.ToolResult{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd, cleanup, err := newExecutionShellCommand(runCtx, command, execCtx, workspace)
	if err != nil {
		return domain.ToolResult{}, err
	}
	defer cleanup()
	cmd.Dir = workspace
	if execCtx.FullAccessEnabled() {
		// 完全访问模式保留用户配置的宿主机代理。
		if execCtx.Proxy.HTTP != "" {
			cmd.Env = append(cmd.Env, "HTTP_PROXY="+execCtx.Proxy.HTTP, "http_proxy="+execCtx.Proxy.HTTP)
		}
		if execCtx.Proxy.HTTPS != "" {
			cmd.Env = append(cmd.Env, "HTTPS_PROXY="+execCtx.Proxy.HTTPS, "https_proxy="+execCtx.Proxy.HTTPS)
		}
		if len(execCtx.Proxy.NoProxy) > 0 {
			noProxy := strings.Join(execCtx.Proxy.NoProxy, ",")
			cmd.Env = append(cmd.Env, "NO_PROXY="+noProxy, "no_proxy="+noProxy)
		}
	}
	configureShellCommand(cmd)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return domain.ToolResult{}, fmt.Errorf("创建 stdout pipe 失败: %w", err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return domain.ToolResult{}, fmt.Errorf("启动命令失败: %w", err)
	}
	if !execCtx.FullAccessEnabled() {
		// 受限命令退出时清理同一进程组，避免后台子进程把临时授权带出工具调用生命周期。
		defer killShellCommand(cmd)
	}
	capture := newLimitedOutputCapture(readToolOutputLimit)
	defer capture.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(capture, stdoutPipe)
		close(done)
	}()
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-runCtx.Done():
		killShellCommand(cmd)
		waitErr = <-waitCh
	}
	<-done
	_ = stdoutPipe.Close()
	content := capture.Result()
	if runCtx.Err() == context.DeadlineExceeded {
		return domain.ToolResult{ToolCallID: execCtx.Call.ID, Name: execCtx.Call.Name, Content: content + "\n\n[命令执行超时: " + timeout.String() + "]", IsError: true}, nil
	}
	if waitErr != nil {
		if strings.TrimSpace(content) == "" {
			content = waitErr.Error()
		}
		return domain.ToolResult{ToolCallID: execCtx.Call.ID, Name: execCtx.Call.Name, Content: content, IsError: true}, nil
	}
	return domain.ToolResult{ToolCallID: execCtx.Call.ID, Name: execCtx.Call.Name, Content: content}, nil
}

type limitedOutputCapture struct {
	limit     int
	headLimit int
	tailLimit int
	total     int
	full      bytes.Buffer
	head      bytes.Buffer
	tail      []byte
	temp      *os.File
	tempPath  string
}

func newLimitedOutputCapture(limit int) *limitedOutputCapture {
	if limit <= 0 {
		limit = readToolOutputLimit
	}
	headLimit := limit / 2
	return &limitedOutputCapture{
		limit:     limit,
		headLimit: headLimit,
		tailLimit: limit - headLimit,
	}
}

func (c *limitedOutputCapture) Write(p []byte) (int, error) {
	c.total += len(p)
	if c.temp != nil {
		if _, err := c.temp.Write(p); err != nil {
			return 0, err
		}
		c.writeTail(p)
		return len(p), nil
	}
	if c.total <= c.limit {
		_, _ = c.full.Write(p)
		return len(p), nil
	}
	if err := c.openTemp(); err != nil {
		_, _ = c.full.Write(p)
		return len(p), nil
	}
	existing := c.full.Bytes()
	if _, err := c.temp.Write(existing); err != nil {
		return 0, err
	}
	if _, err := c.temp.Write(p); err != nil {
		return 0, err
	}
	c.writeHead(existing)
	c.writeHead(p)
	c.writeTail(existing)
	c.writeTail(p)
	c.full.Reset()
	return len(p), nil
}

func (c *limitedOutputCapture) openTemp() error {
	file, err := os.CreateTemp("", "nocode-bash-*.log")
	if err != nil {
		return err
	}
	c.temp = file
	c.tempPath = file.Name()
	return nil
}

func (c *limitedOutputCapture) writeHead(p []byte) {
	remaining := c.headLimit - c.head.Len()
	if remaining <= 0 {
		return
	}
	if len(p) > remaining {
		p = p[:remaining]
	}
	_, _ = c.head.Write(p)
}

func (c *limitedOutputCapture) writeTail(p []byte) {
	if c.tailLimit <= 0 || len(p) == 0 {
		return
	}
	if len(p) >= c.tailLimit {
		c.tail = append(c.tail[:0], p[len(p)-c.tailLimit:]...)
		return
	}
	c.tail = append(c.tail, p...)
	if len(c.tail) > c.tailLimit {
		c.tail = append(c.tail[:0], c.tail[len(c.tail)-c.tailLimit:]...)
	}
}

func (c *limitedOutputCapture) Result() string {
	if c.temp == nil {
		return c.full.String()
	}
	if err := c.temp.Sync(); err != nil {
		return c.head.String()
	}
	return fmt.Sprintf("命令输出过大，仅显示前 %d bytes 和后 %d bytes；完整输出已保存到: %s\n\n[输出开头]\n%s\n\n[中间输出已省略]\n\n[输出结尾]\n%s\n\n[原始输出大小 %d bytes]",
		c.headLimit, c.tailLimit, c.tempPath, c.head.String(), string(c.tail), c.total)
}

func (c *limitedOutputCapture) Close() error {
	if c.temp == nil {
		return nil
	}
	return c.temp.Close()
}

func readResolvedFileRange(execCtx Execution, target string, offset int, limit int) (string, error) {
	if offset <= 0 {
		offset = 1
	}
	if limit <= 0 {
		limit = 2000
	}
	if info, err := os.Stat(target); err != nil {
		return "", err
	} else if info.IsDir() {
		workspace, err := resolveExecutionPath(execCtx, "")
		if err != nil {
			return "", err
		}
		return renderWorkspaceDirectoryListing(workspace, target)
	}
	file, err := os.Open(target)
	if err != nil {
		return "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	requestedEnd := offset + limit - 1
	truncated := false
	var rendered strings.Builder
	displayedEnd := offset - 1
	totalLines := 0
	outputStopped := false
	for scanner.Scan() {
		totalLines++
		lineNo := totalLines
		if lineNo < offset || lineNo > requestedEnd || outputStopped {
			continue
		}
		line := renderNumberedLine(lineNo, scanner.Bytes())
		separatorSize := 0
		if rendered.Len() > 0 {
			separatorSize = 1
		}
		footerBudget := readRangeFooterBudget(offset, lineNo, requestedEnd, totalLines, limit, true)
		nextSize := rendered.Len() + separatorSize + len(line) + footerBudget
		if rendered.Len() > 0 && nextSize > readToolOutputLimit {
			truncated = true
			outputStopped = true
		} else if nextSize > readToolOutputLimit {
			available := readToolOutputLimit - footerBudget - separatorSize
			if available < 0 {
				available = 0
			}
			if separatorSize > 0 {
				rendered.WriteByte('\n')
			}
			rendered.WriteString(trimLineToBytes(line, available))
			displayedEnd = lineNo
			truncated = true
			outputStopped = true
		} else {
			if separatorSize > 0 {
				rendered.WriteByte('\n')
			}
			rendered.WriteString(line)
			displayedEnd = lineNo
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if offset > totalLines {
		return "", fmt.Errorf("起始行号 %d 超出总行数 %d", offset, totalLines)
	}
	if requestedEnd > totalLines {
		requestedEnd = totalLines
	}
	if displayedEnd < requestedEnd {
		truncated = true
	}
	if offset > 1 || displayedEnd < totalLines || truncated {
		rendered.WriteString(renderReadRangeFooter(offset, displayedEnd, requestedEnd, totalLines, limit, truncated))
	}
	return rendered.String(), nil
}

func renderWorkspaceDirectoryListing(workspace string, target string) (string, error) {
	const maxEntries = 200
	entries := make([]string, 0)
	err := filepath.WalkDir(target, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || path == target {
			return nil
		}
		relative := renderFileToolPath(workspace, path)
		if entry.IsDir() {
			relative += "/"
		}
		entries = append(entries, relative)
		if len(entries) >= maxEntries {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(entries)
	var builder strings.Builder
	builder.WriteString("这是目录，不是文件。请继续 read 下面的具体文件路径；目录本身不会返回文件内容。\n")
	if len(entries) == 0 {
		builder.WriteString("目录为空。")
		return builder.String(), nil
	}
	for _, entry := range entries {
		builder.WriteString("- ")
		builder.WriteString(entry)
		builder.WriteByte('\n')
	}
	if len(entries) >= maxEntries {
		builder.WriteString(fmt.Sprintf("仅显示前 %d 项。", maxEntries))
	}
	return strings.TrimRight(builder.String(), "\n"), nil
}

func renderNumberedLine(lineNo int, raw []byte) string {
	raw = bytes.TrimRight(raw, "\r")
	var builder strings.Builder
	builder.Grow(7 + len(raw)) // 6 (number area) + 1 (tab) + content
	number := strconv.Itoa(lineNo)
	for i := len(number); i < 6; i++ {
		builder.WriteByte(' ')
	}
	builder.WriteString(number)
	builder.WriteByte('\t')
	builder.Write(raw)
	return builder.String()
}

func readRangeFooterBudget(offset int, displayedEnd int, requestedEnd int, totalLines int, limit int, truncated bool) int {
	return len("\n") + len(renderReadRangeFooter(offset, displayedEnd, requestedEnd, totalLines, limit, truncated)) + 128
}

func renderReadRangeFooter(offset int, displayedEnd int, requestedEnd int, totalLines int, limit int, truncated bool) string {
	if displayedEnd < offset {
		displayedEnd = offset
	}
	if truncated {
		nextOffset := displayedEnd + 1
		return fmt.Sprintf("\n[输出已截断，已显示第 %d-%d 行；原请求第 %d-%d 行，共 %d 行。继续读取请设置 offset=%d, limit=%d]",
			offset, displayedEnd, offset, requestedEnd, totalLines, nextOffset, limit)
	}
	return fmt.Sprintf("\n[显示第 %d-%d 行，共 %d 行]", offset, displayedEnd, totalLines)
}

func trimLineToBytes(line string, limit int) string {
	if len(line) <= limit {
		return line
	}
	if limit <= 0 {
		return ""
	}
	return line[:limit]
}

func globWorkspace(execCtx Execution, requestedPath string, pattern string) ([]string, error) {
	root, err := resolveExecutionPath(execCtx, "")
	if err != nil {
		return nil, err
	}
	base, err := resolveExecutionPathForAccess(execCtx, requestedPath, domain.PermissionFilesystemRead, true)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(base)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("搜索路径不是目录: %s", requestedPath)
	}
	pattern = filepath.ToSlash(strings.TrimSpace(pattern))
	if pattern == "" {
		return nil, fmt.Errorf("pattern is required")
	}
	regex, err := compileWorkspaceGlob(pattern)
	if err != nil {
		return nil, err
	}
	type match struct {
		path    string
		modTime time.Time
	}
	matches := []match{}
	err = filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || path == base {
			return nil
		}
		matchPath, relErr := filepath.Rel(base, path)
		if relErr != nil || !regex.MatchString(filepath.ToSlash(matchPath)) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		displayPath := renderFileToolPath(root, path)
		if entry.IsDir() {
			displayPath += "/"
		}
		matches = append(matches, match{path: displayPath, modTime: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].modTime.Equal(matches[j].modTime) {
			return matches[i].path < matches[j].path
		}
		return matches[i].modTime.After(matches[j].modTime)
	})
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		out = append(out, match.path)
	}
	return out, nil
}

func renderFileToolPath(workspace string, path string) string {
	if pathWithinRoot(workspace, path) {
		return filepath.ToSlash(renderWorkspacePath(workspace, path))
	}
	return filepath.ToSlash(path)
}

func listWorkspaceEntries(workspace string, target string, recursive bool, maxEntries int) ([]string, error) {
	if maxEntries <= 0 {
		maxEntries = 200
	}
	root, err := resolveWorkspacePath(workspace, nil, "")
	if err != nil {
		return nil, err
	}
	lines := []string{}
	appendPath := func(path string, isDir bool) {
		rel := renderFileToolPath(root, path)
		if isDir {
			rel += "/"
		}
		lines = append(lines, rel)
	}
	if recursive {
		err := filepath.WalkDir(target, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil || path == target {
				return nil
			}
			if len(lines) >= maxEntries {
				return filepath.SkipAll
			}
			appendPath(path, entry.IsDir())
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		entries, err := os.ReadDir(target)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if len(lines) >= maxEntries {
				break
			}
			appendPath(filepath.Join(target, entry.Name()), entry.IsDir())
		}
	}
	if len(lines) >= maxEntries {
		lines = append(lines, fmt.Sprintf("\n[结果已截断，最多 %d 条]", maxEntries))
	}
	return lines, nil
}

type grepOptions struct {
	Pattern      string
	Path         string
	FileGlob     string
	OutputMode   string
	ContextLines int
	MaxMatches   int
}

func grepWorkspace(ctx context.Context, execCtx Execution, opts grepOptions) (string, error) {
	if opts.Pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}
	if opts.MaxMatches <= 0 {
		opts.MaxMatches = 200
	}
	if opts.OutputMode != "content" && opts.OutputMode != "files_with_matches" && opts.OutputMode != "count" {
		return "错误：output_mode 必须是 content、files_with_matches 或 count。", nil
	}
	if content, ok, err := grepWorkspaceRipgrep(ctx, execCtx, opts); ok || err != nil {
		return content, err
	}
	return grepWorkspaceFallback(ctx, execCtx, opts)
}

func grepWorkspaceRipgrep(ctx context.Context, execCtx Execution, opts grepOptions) (string, bool, error) {
	rgPath, ok := ripgrepPath()
	if !ok {
		return "", false, nil
	}
	root, err := resolveExecutionPath(execCtx, "")
	if err != nil {
		return "", true, err
	}
	base, err := resolveExecutionPathForAccess(execCtx, opts.Path, domain.PermissionFilesystemRead, true)
	if err != nil {
		return "", true, err
	}
	if _, err := os.Stat(base); err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("错误：搜索路径不存在: %s", opts.Path), true, nil
		}
		return "", true, err
	}
	target := renderFileToolPath(root, base)
	if target == "." {
		target = "."
	}
	args := []string{"--color=never", "--line-number", "--with-filename", "--no-heading"}
	if opts.FileGlob != "" && opts.FileGlob != "*" {
		args = append(args, "--glob", filepath.ToSlash(opts.FileGlob))
	}
	switch opts.OutputMode {
	case "files_with_matches":
		args = append(args, "--files-with-matches")
	case "count":
		args = append(args, "--count")
	default:
		if opts.ContextLines > 0 {
			args = append(args, "-C", strconv.Itoa(opts.ContextLines))
		}
	}
	args = append(args, "-e", opts.Pattern, target)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(runCtx, rgPath, args...)
	cmd.Dir = root
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", true, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", true, err
	}
	if err := cmd.Start(); err != nil {
		return "", true, err
	}
	stderrCapture := newLimitedOutputCapture(4096)
	defer stderrCapture.Close()
	stderrDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(stderrCapture, stderrPipe)
		close(stderrDone)
	}()
	lines := make([]string, 0, min(opts.MaxMatches, 64))
	truncated := false
	outputBytes := 0
	scanner := bufio.NewScanner(stdoutPipe)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := normalizeRipgrepLine(scanner.Text(), opts)
		lines = append(lines, line)
		outputBytes += len(line) + 1
		if opts.MaxMatches > 0 && len(lines) >= opts.MaxMatches {
			truncated = true
			cancel()
			break
		}
		if outputBytes > readToolOutputLimit {
			truncated = true
			cancel()
			break
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	<-stderrDone
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", true, ctxErr
	}
	if scanErr != nil && !truncated {
		return "", true, scanErr
	}
	if waitErr != nil && !truncated {
		if exitErr, ok := waitErr.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return "未找到匹配内容。", true, nil
		}
		content := strings.TrimSpace(stderrCapture.Result())
		if content == "" {
			content = waitErr.Error()
		}
		return fmt.Sprintf("错误：ripgrep 搜索失败: %s", content), true, nil
	}
	if len(lines) == 0 {
		return "未找到匹配内容。", true, nil
	}
	if truncated && opts.MaxMatches > 0 && len(lines) >= opts.MaxMatches {
		lines = append(lines, fmt.Sprintf("\n[结果已截断，最多 %d 条]", opts.MaxMatches))
	}
	return trimToolOutput(strings.Join(lines, "\n"), 64*1024), true, nil
}

func ripgrepPath() (string, bool) {
	cachedRipgrepPath.once.Do(func() {
		rgPath, err := exec.LookPath("rg")
		if err != nil {
			rgPath, err = embeddedripgrep.Path()
		}
		if err == nil && rgPath != "" {
			cachedRipgrepPath.path = rgPath
			cachedRipgrepPath.ok = true
		}
	})
	return cachedRipgrepPath.path, cachedRipgrepPath.ok
}

func normalizeRipgrepLine(line string, opts grepOptions) string {
	switch opts.OutputMode {
	case "files_with_matches":
		return slashPath(line)
	case "count":
		index := strings.LastIndexByte(line, ':')
		if index < 0 {
			return slashPath(line)
		}
		return slashPath(line[:index]) + line[index:]
	default:
		if opts.ContextLines > 0 {
			return normalizeRipgrepContextLine(line)
		}
		return normalizeRipgrepContentLine(line)
	}
}

func normalizeRipgrepContentLine(line string) string {
	first := strings.IndexByte(line, ':')
	if first < 0 {
		return slashPath(line)
	}
	second := strings.IndexByte(line[first+1:], ':')
	if second < 0 {
		return slashPath(line)
	}
	rest := line[first:]
	second = strings.IndexByte(rest[1:], ':') + 1
	if second+1 < len(rest) && rest[second+1] == ' ' {
		return slashPath(line[:first]) + rest
	}
	return slashPath(line[:first]) + rest[:second+1] + " " + rest[second+1:]
}

func normalizeRipgrepContextLine(line string) string {
	if line == "--" {
		return line
	}
	index := strings.IndexAny(line, ":-")
	if index < 0 {
		return slashPath(line)
	}
	return slashPath(line[:index]) + line[index:]
}

func slashPath(path string) string {
	path = strings.ReplaceAll(filepath.ToSlash(path), `\`, "/")
	return strings.TrimPrefix(path, "./")
}

func grepWorkspaceFallback(ctx context.Context, execCtx Execution, opts grepOptions) (string, error) {
	regex, err := regexp.Compile(opts.Pattern)
	if err != nil {
		return fmt.Sprintf("错误：无效正则: %s", err), nil
	}
	root, err := resolveExecutionPath(execCtx, "")
	if err != nil {
		return "", err
	}
	base, err := resolveExecutionPathForAccess(execCtx, opts.Path, domain.PermissionFilesystemRead, true)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(base); err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("错误：搜索路径不存在: %s", opts.Path), nil
		}
		return "", err
	}
	results := []string{}
	nameGlob, err := compileWorkspaceGlob(filepath.ToSlash(opts.FileGlob))
	if err != nil {
		return fmt.Sprintf("错误：无效文件 glob: %s", err), nil
	}
	err = filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		if len(results) >= opts.MaxMatches {
			return filepath.SkipAll
		}
		rel := renderFileToolPath(root, path)
		nameOK := nameGlob.MatchString(filepath.ToSlash(entry.Name()))
		relOK := nameGlob.MatchString(filepath.ToSlash(rel))
		if !nameOK && !relOK {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		lines := strings.Split(string(data), "\n")
		switch opts.OutputMode {
		case "files_with_matches":
			for _, line := range lines {
				if regex.MatchString(line) {
					results = append(results, rel)
					break
				}
			}
		case "count":
			count := 0
			for _, line := range lines {
				if regex.MatchString(line) {
					count++
				}
			}
			if count > 0 {
				results = append(results, fmt.Sprintf("%s:%d", rel, count))
			}
		default:
			for lineNo, line := range lines {
				if !regex.MatchString(line) {
					continue
				}
				if opts.ContextLines > 0 {
					start := max(0, lineNo-opts.ContextLines)
					end := min(len(lines)-1, lineNo+opts.ContextLines)
					results = append(results, fmt.Sprintf("%s-%d-%d:", rel, start+1, end+1))
					for index := start; index <= end; index++ {
						prefix := " "
						if index == lineNo {
							prefix = ">"
						}
						results = append(results, fmt.Sprintf("  %s%d:%s", prefix, index+1, lines[index]))
					}
				} else {
					results = append(results, fmt.Sprintf("%s:%d: %s", rel, lineNo+1, line))
				}
				if len(results) >= opts.MaxMatches {
					results = append(results, fmt.Sprintf("\n[结果已截断，最多 %d 条]", opts.MaxMatches))
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "未找到匹配内容。", nil
	}
	return trimToolOutput(strings.Join(results, "\n"), 64*1024), nil
}

func compileWorkspaceGlob(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile("^" + globToRegex(pattern) + "$")
}

func globToRegex(pattern string) string {
	var builder strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				builder.WriteString(".*")
				i++
			} else {
				builder.WriteString(`[^/]*`)
			}
		case '?':
			builder.WriteString(`[^/]`)
		case '.', '+', '(', ')', '|', '^', '$', '{', '}', '[', ']', '\\':
			builder.WriteByte('\\')
			builder.WriteByte(pattern[i])
		default:
			builder.WriteByte(pattern[i])
		}
	}
	return builder.String()
}

func renderWorkspacePath(root string, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func boolArg(args map[string]any, name string) bool {
	value, _ := args[name].(bool)
	return value
}

func intArg(args map[string]any, name string, fallback int) int {
	switch value := args[name].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case string:
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func defaultToolString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
