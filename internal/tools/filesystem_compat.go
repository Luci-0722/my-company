package tools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
		Description:    "读取工作区内文本文件，返回带行号的文本片段。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"file_path":    map[string]any{"type": "string", "description": "工作区内的文件路径，支持相对路径。"},
			"offset":       map[string]any{"type": "integer", "description": "起始行号，从 1 开始，默认 1。"},
			"limit":        map[string]any{"type": "integer", "description": "最多读取多少行，默认 2000。"},
			"include_refs": map[string]any{"type": "boolean", "description": "是否在行号后包含内容哈希引用，供 edit 的 line_ref 使用。默认 false。"},
		}, []string{"file_path"}),
	}
}

// Execute 执行工具。
func (ReadTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	content, err := readWorkspaceFileRange(
		exec.WorkspacePath,
		stringArg(exec.Call.Arguments, "file_path"),
		intArg(exec.Call.Arguments, "offset", 1),
		intArg(exec.Call.Arguments, "limit", 2000),
		boolArg(exec.Call.Arguments, "include_refs"),
	)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

// WriteTool 按 Python 后端协议覆盖写入文本文件。
type WriteTool struct{}

// Spec 返回工具规格。
func (WriteTool) Spec() Spec {
	return Spec{
		Name:           "write",
		Description:    "覆盖写入工作区内文本文件。该工具会创建缺失的父目录。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"file_path": map[string]any{"type": "string", "description": "工作区内的文件路径，支持相对路径。"},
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

// EditTool 基于行引用（line_ref）编辑文本文件。
type EditTool struct{}

// Spec 返回工具规格。
func (EditTool) Spec() Spec {
	return Spec{
		Name:           "edit",
		Description:    "基于行引用编辑工作区内文本文件。line_ref 来自 read 工具输出的行前缀，格式为 '行号:内容哈希'。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"file_path": map[string]any{"type": "string", "description": "工作区内的文件路径。"},
			"line_ref":  map[string]any{"type": "string", "description": "行引用，格式为 '行号:内容哈希'（单行）或 '起始行:起始哈希-结束行:结束哈希'（范围）。哈希值来自 read 工具输出的行前缀。"},
			"new_text":  map[string]any{"type": "string", "description": "替换后的文本，可包含多行。"},
		}, []string{"file_path", "line_ref", "new_text"}),
	}
}

// Execute 执行工具。
func (EditTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	target, err := resolveWorkspacePath(exec.WorkspacePath, stringArg(exec.Call.Arguments, "file_path"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	lineRef := stringArg(exec.Call.Arguments, "line_ref")
	if lineRef == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "line_ref 不能为空", IsError: true}, nil
	}
	newText := stringArg(exec.Call.Arguments, "new_text")
	return editByLineRef(exec.Call.ID, exec.Call.Name, target, lineRef, newText)
}

func editByLineRef(callID domain.ID, callName string, target string, lineRef string, newText string) (domain.ToolResult, error) {
	rangeParts := strings.SplitN(lineRef, "-", 2)
	startPart := rangeParts[0]
	endPart := startPart
	if len(rangeParts) == 2 {
		endPart = rangeParts[1]
	}

	startLine, startHash, err := parseLineRef(startPart)
	if err != nil {
		return domain.ToolResult{ToolCallID: callID, Name: callName, Content: fmt.Sprintf("line_ref 起始部分无效: %s", err), IsError: true}, nil
	}
	endLine, endHash, err := parseLineRef(endPart)
	if err != nil {
		return domain.ToolResult{ToolCallID: callID, Name: callName, Content: fmt.Sprintf("line_ref 结束部分无效: %s", err), IsError: true}, nil
	}
	if endLine < startLine {
		startLine, endLine = endLine, startLine
		startHash, endHash = endHash, startHash
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return domain.ToolResult{}, err
	}

	lines := strings.Split(string(data), "\n")
	totalLines := len(lines)
	if startLine < 1 || endLine > totalLines {
		return domain.ToolResult{ToolCallID: callID, Name: callName,
			Content: fmt.Sprintf("行号范围 %d-%d 超出文件总行数 %d", startLine, endLine, totalLines), IsError: true}, nil
	}

	actualStartHash := contentHash([]byte(lines[startLine-1]))
	if actualStartHash != startHash {
		return domain.ToolResult{ToolCallID: callID, Name: callName,
			Content: fmt.Sprintf("起始行 %d 哈希不匹配：预期 %s，实际 %s。请使用 \"%d:%s\" 重试。", startLine, startHash, actualStartHash, startLine, actualStartHash), IsError: true}, nil
	}

	if len(rangeParts) == 2 {
		actualEndHash := contentHash([]byte(lines[endLine-1]))
		if actualEndHash != endHash {
			return domain.ToolResult{ToolCallID: callID, Name: callName,
				Content: fmt.Sprintf("结束行 %d 哈希不匹配：预期 %s，实际 %s。请使用 \"%d:%s\" 重试。", endLine, endHash, actualEndHash, endLine, actualEndHash), IsError: true}, nil
		}
	}

	newText = strings.TrimSuffix(newText, "\n")
	var newLines []string
	if newText != "" {
		newLines = strings.Split(newText, "\n")
	}

	prefix := lines[:startLine-1]
	suffix := lines[endLine:]
	updated := make([]string, 0, len(prefix)+len(newLines)+len(suffix))
	updated = append(updated, prefix...)
	updated = append(updated, newLines...)
	updated = append(updated, suffix...)

	if err := os.WriteFile(target, []byte(strings.Join(updated, "\n")), 0644); err != nil {
		return domain.ToolResult{}, err
	}

	replacedCount := endLine - startLine + 1
	desc := fmt.Sprintf("行 %d", startLine)
	if replacedCount > 1 {
		desc = fmt.Sprintf("行 %d-%d", startLine, endLine)
	}
	return domain.ToolResult{ToolCallID: callID, Name: callName,
		Content: fmt.Sprintf("已替换 %s 的 %s，共 %d 行替换为 %d 行。", target, desc, replacedCount, len(newLines))}, nil
}

func parseLineRef(ref string) (int, string, error) {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) != 2 {
		return 0, "", fmt.Errorf("格式无效，应为 '行号:哈希'")
	}
	lineNo, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, "", fmt.Errorf("行号无效: %s", err)
	}
	hash := parts[1]
	if hash == "" {
		return 0, "", fmt.Errorf("哈希不能为空")
	}
	if len(hash) != 4 || !isHex(hash) {
		return 0, "", fmt.Errorf("哈希 %q 格式无效，应为 read 工具输出的 4 字符十六进制短哈希（如 \"a1b2\"）", hash)
	}
	return lineNo, hash, nil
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

// GlobTool 在工作区内执行 glob 搜索。
type GlobTool struct{}

// Spec 返回工具规格。
func (GlobTool) Spec() Spec {
	return Spec{
		Name:           "glob",
		Description:    "在工作区内执行 glob 搜索，返回按修改时间降序排列的路径。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"pattern": map[string]any{"type": "string", "description": "glob 模式，例如 **/*.go。"},
		}, []string{"pattern"}),
	}
}

// Execute 执行工具。
func (GlobTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	matches, err := globWorkspace(exec.WorkspacePath, stringArg(exec.Call.Arguments, "pattern"))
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
		Description:    "在工作区内搜索文本，支持正则、文件 glob、计数和文件名输出模式。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"pattern":       map[string]any{"type": "string", "description": "正则表达式。"},
			"path":          map[string]any{"type": "string", "description": "搜索起点目录，默认当前工作区。"},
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
	content, err := grepWorkspace(ctx, exec.WorkspacePath, grepOptions{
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
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"command": map[string]any{"type": "string", "description": "要执行的 shell 命令。"},
			"timeout": map[string]any{"type": "integer", "description": "超时时间，单位秒，默认 30。"},
		}, []string{"command"}),
	}
}

// Execute 执行工具。
func (BashTool) Execute(ctx context.Context, execCtx Execution) (domain.ToolResult, error) {
	return runShellCommand(ctx, execCtx, stringArg(execCtx.Call.Arguments, "command"), time.Duration(intArg(execCtx.Call.Arguments, "timeout", 30))*time.Second)
}

func writeWorkspaceFile(exec Execution, requested string, content string) (domain.ToolResult, error) {
	target, err := resolveWorkspacePath(exec.WorkspacePath, requested)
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
	workspace, err := resolveWorkspacePath(execCtx.WorkspacePath, "")
	if err != nil {
		return domain.ToolResult{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := newShellCommand(command)
	cmd.Dir = workspace
	// 把 UI 设置的代理写入 shell 环境变量，使 git/curl/npm 等命令也能走代理。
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
	configureShellCommand(cmd)
	cmd.Dir = workspace
	configureShellCommand(cmd)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return domain.ToolResult{}, fmt.Errorf("创建 stdout pipe 失败: %w", err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return domain.ToolResult{}, fmt.Errorf("启动命令失败: %w", err)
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
	_ = stdoutPipe.Close()
	<-done
	content := capture.Result()
	if runCtx.Err() == context.DeadlineExceeded {
		return domain.ToolResult{ToolCallID: execCtx.Call.ID, Name: execCtx.Call.Name, Content: content + "\n\n[命令执行超时: " + timeout.String() + "]", IsError: true}, nil
	}
	if waitErr != nil {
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

func readWorkspaceFileRange(workspace string, requested string, offset int, limit int, includeRefs bool) (string, error) {
	if offset <= 0 {
		offset = 1
	}
	if limit <= 0 {
		limit = 2000
	}
	target, err := resolveWorkspacePath(workspace, requested)
	if err != nil {
		return "", err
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
		line := renderNumberedLine(lineNo, scanner.Bytes(), includeRefs)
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

// contentHash 计算行的内容哈希（忽略尾部空白），返回 4 字符十六进制短哈希。
// 缩进差异（Tab vs 空格）不影响 hash 值，使 EditTool 的 line_ref 不受 whitespace 问题干扰。
func contentHash(line []byte) string {
	normalized := bytes.TrimRight(line, " \t\r\n")
	if len(normalized) == 0 {
		return "0000"
	}
	h := fnv.New32a()
	h.Write(normalized)
	return fmt.Sprintf("%04x", h.Sum32()>>16)
}

func renderNumberedLine(lineNo int, raw []byte, includeRefs bool) string {
	raw = bytes.TrimRight(raw, "\r")
	var builder strings.Builder
	if includeRefs {
		builder.Grow(12 + len(raw)) // 6 (number area) + 1 (colon) + 4 (hash) + 1 (tab) + content
	} else {
		builder.Grow(7 + len(raw)) // 6 (number area) + 1 (tab) + content
	}
	number := strconv.Itoa(lineNo)
	for i := len(number); i < 6; i++ {
		builder.WriteByte(' ')
	}
	builder.WriteString(number)
	if includeRefs {
		builder.WriteByte(':')
		builder.WriteString(contentHash(raw))
	}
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

func globWorkspace(workspace string, pattern string) ([]string, error) {
	root, err := resolveWorkspacePath(workspace, "")
	if err != nil {
		return nil, err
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
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || path == root {
			return nil
		}
		rel := filepath.ToSlash(renderWorkspacePath(root, path))
		if !regex.MatchString(rel) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			rel += "/"
		}
		matches = append(matches, match{path: rel, modTime: info.ModTime()})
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

func listWorkspaceEntries(workspace string, target string, recursive bool, maxEntries int) ([]string, error) {
	if maxEntries <= 0 {
		maxEntries = 200
	}
	root, err := resolveWorkspacePath(workspace, "")
	if err != nil {
		return nil, err
	}
	lines := []string{}
	appendPath := func(path string, isDir bool) {
		rel := renderWorkspacePath(root, path)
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

func grepWorkspace(ctx context.Context, workspace string, opts grepOptions) (string, error) {
	if opts.Pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}
	if opts.MaxMatches <= 0 {
		opts.MaxMatches = 200
	}
	if opts.OutputMode != "content" && opts.OutputMode != "files_with_matches" && opts.OutputMode != "count" {
		return "错误：output_mode 必须是 content、files_with_matches 或 count。", nil
	}
	if content, ok, err := grepWorkspaceRipgrep(ctx, workspace, opts); ok || err != nil {
		return content, err
	}
	return grepWorkspaceFallback(ctx, workspace, opts)
}

func grepWorkspaceRipgrep(ctx context.Context, workspace string, opts grepOptions) (string, bool, error) {
	rgPath, ok := ripgrepPath()
	if !ok {
		return "", false, nil
	}
	root, err := resolveWorkspacePath(workspace, "")
	if err != nil {
		return "", true, err
	}
	base, err := resolveWorkspacePath(workspace, opts.Path)
	if err != nil {
		return "", true, err
	}
	if _, err := os.Stat(base); err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("错误：搜索路径不存在: %s", opts.Path), true, nil
		}
		return "", true, err
	}
	target := renderWorkspacePath(root, base)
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

func grepWorkspaceFallback(ctx context.Context, workspace string, opts grepOptions) (string, error) {
	regex, err := regexp.Compile(opts.Pattern)
	if err != nil {
		return fmt.Sprintf("错误：无效正则: %s", err), nil
	}
	root, err := resolveWorkspacePath(workspace, "")
	if err != nil {
		return "", err
	}
	base, err := resolveWorkspacePath(workspace, opts.Path)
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
		rel := renderWorkspacePath(root, path)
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
