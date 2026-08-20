package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nocode_go/internal/domain"
)

const projectFilePreviewLimit = 256 * 1024
const projectFileReferenceContextLines = 120
const projectFileReferenceOutputLimit = 256 * 1024
const projectFileReferenceMetadataReserve = 8 * 1024
const projectTerminalOutputLimit = 256 * 1024
const projectGitCommitLimit = 20
const projectGitDiffLineLimit = 600
const projectTerminalCwdMarker = "\n__NOCODE_TERMINAL_CWD__="
const projectTerminalStatusMarker = "__NOCODE_TERMINAL_STATUS__="

type projectTerminalRunRequest struct {
	WorkspacePath string `json:"workspace_path"`
	CWD           string `json:"cwd"`
	Command       string `json:"command"`
}

type projectFileWriteRequest struct {
	WorkspacePath string `json:"workspace_path"`
	Path          string `json:"path"`
	Type          string `json:"type"`
	Content       string `json:"content"`
}

type projectFileDeleteRequest struct {
	WorkspacePath string `json:"workspace_path"`
	Path          string `json:"path"`
}

type projectFileReferenceLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

type projectFileReferencePayload struct {
	Path          string                     `json:"path"`
	RequestedLine int                        `json:"requestedLine"`
	TotalLines    int                        `json:"totalLines"`
	StartLine     int                        `json:"startLine"`
	EndLine       int                        `json:"endLine"`
	Lines         []projectFileReferenceLine `json:"lines"`
	Truncated     bool                       `json:"truncated"`
}

var (
	errProjectFileReferenceMissing   = errors.New("引用对应的文件或行号已不存在")
	errProjectFileReferenceOutside   = errors.New("引用文件不在当前工作区内")
	errProjectFileReferenceNotText   = errors.New("引用对应的文件不是可预览文本")
	errProjectFileReferenceWorkspace = errors.New("当前会话没有可用工作区")
)

func (s *Server) handleConversationFileReference(w http.ResponseWriter, r *http.Request) {
	conversationID := domain.ID(strings.TrimSpace(r.PathValue("conversationId")))
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusNotFound, errProjectFileReferenceMissing)
		return
	}
	workspace, err := cleanWorkspacePath(conversation.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, errProjectFileReferenceWorkspace)
		return
	}
	line, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("line")))
	if err != nil || line < 1 {
		writeError(w, http.StatusBadRequest, errProjectFileReferenceMissing)
		return
	}
	payload, err := readProjectFileReference(workspace, r.URL.Query().Get("path"), line)
	if err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, errProjectFileReferenceMissing):
			status = http.StatusNotFound
		case errors.Is(err, errProjectFileReferenceNotText):
			status = http.StatusUnsupportedMediaType
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func readProjectFileReference(workspace string, relativePath string, requestedLine int) (projectFileReferencePayload, error) {
	var empty projectFileReferencePayload
	target, cleanRelative, err := secureWorkspaceReferencePath(workspace, relativePath)
	if err != nil {
		return empty, err
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return empty, errProjectFileReferenceMissing
	}
	file, err := os.Open(target)
	if err != nil {
		return empty, errProjectFileReferenceMissing
	}
	defer file.Close()

	desiredStart := max(1, requestedLine-projectFileReferenceContextLines)
	desiredEnd := requestedLine + projectFileReferenceContextLines
	window := make([]projectFileReferenceLine, 0, projectFileReferenceContextLines*2+1)
	reader := bufio.NewReader(file)
	totalLines := 0
	textWasTrimmed := false
	for {
		raw, readErr := reader.ReadString('\n')
		if len(raw) > 0 {
			totalLines++
			raw = strings.TrimSuffix(raw, "\n")
			raw = strings.TrimSuffix(raw, "\r")
			if strings.IndexByte(raw, 0) >= 0 || !utf8.ValidString(raw) {
				return empty, errProjectFileReferenceNotText
			}
			if totalLines >= desiredStart && totalLines <= desiredEnd {
				// JSON 会转义控制字符，单行先按最坏六倍膨胀限制，避免目标行独占响应预算。
				text, trimmed := trimProjectFileReferenceText(raw, (projectFileReferenceOutputLimit-projectFileReferenceMetadataReserve)/6)
				textWasTrimmed = textWasTrimmed || trimmed
				window = append(window, projectFileReferenceLine{Number: totalLines, Text: text})
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return empty, errProjectFileReferenceMissing
		}
	}
	if requestedLine > totalLines {
		return empty, errProjectFileReferenceMissing
	}

	lines, budgetTrimmed := fitProjectFileReferenceLines(window, requestedLine, projectFileReferenceOutputLimit-projectFileReferenceMetadataReserve)
	return projectFileReferencePayload{
		Path:          cleanRelative,
		RequestedLine: requestedLine,
		TotalLines:    totalLines,
		StartLine:     lines[0].Number,
		EndLine:       lines[len(lines)-1].Number,
		Lines:         lines,
		Truncated:     textWasTrimmed || budgetTrimmed || lines[0].Number > 1 || lines[len(lines)-1].Number < totalLines,
	}, nil
}

func secureWorkspaceReferencePath(workspace string, relativePath string) (string, string, error) {
	if strings.Contains(relativePath, "\\") {
		return "", "", errProjectFileReferenceOutside
	}
	cleanRelative := filepath.Clean(strings.TrimSpace(relativePath))
	if cleanRelative == "." || cleanRelative == "" || filepath.IsAbs(cleanRelative) || cleanRelative == ".." || strings.HasPrefix(cleanRelative, ".."+string(filepath.Separator)) {
		return "", "", errProjectFileReferenceOutside
	}
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", "", errProjectFileReferenceWorkspace
	}
	target := filepath.Join(workspace, cleanRelative)
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", "", errProjectFileReferenceMissing
	}
	relative, err := filepath.Rel(realWorkspace, realTarget)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", errProjectFileReferenceOutside
	}
	return realTarget, filepath.ToSlash(cleanRelative), nil
}

func trimProjectFileReferenceText(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	trimmed := text[:limit]
	for !utf8.ValidString(trimmed) {
		trimmed = trimmed[:len(trimmed)-1]
	}
	return trimmed + "…", true
}

func fitProjectFileReferenceLines(lines []projectFileReferenceLine, requestedLine int, limit int) ([]projectFileReferenceLine, bool) {
	targetIndex := sort.Search(len(lines), func(index int) bool { return lines[index].Number >= requestedLine })
	selectedStart, selectedEnd := targetIndex, targetIndex+1
	lineOutputSize := func(line projectFileReferenceLine) int {
		return len(strconv.Quote(line.Text)) + 64
	}
	used := lineOutputSize(lines[targetIndex])
	trimmed := false
	for selectedStart > 0 || selectedEnd < len(lines) {
		added := false
		if selectedStart > 0 {
			nextSize := lineOutputSize(lines[selectedStart-1])
			if used+nextSize <= limit {
				selectedStart--
				used += nextSize
				added = true
			} else {
				trimmed = true
			}
		}
		if selectedEnd < len(lines) {
			nextSize := lineOutputSize(lines[selectedEnd])
			if used+nextSize <= limit {
				selectedEnd++
				used += nextSize
				added = true
			} else {
				trimmed = true
			}
		}
		if !added {
			break
		}
	}
	return lines[selectedStart:selectedEnd], trimmed || selectedStart > 0 || selectedEnd < len(lines)
}

func (s *Server) handleCompatProjectStatus(w http.ResponseWriter, r *http.Request) {
	workspace, err := cleanWorkspacePath(r.URL.Query().Get("workspace_path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	git := readGitStatus(r.Context(), workspace)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace": map[string]any{
			"path": workspace,
			"name": filepath.Base(workspace),
		},
		"git": git,
	})
}

func (s *Server) handleCompatProjectFiles(w http.ResponseWriter, r *http.Request) {
	workspace, err := cleanWorkspacePath(r.URL.Query().Get("workspace_path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	relativePath := r.URL.Query().Get("path")
	target, cleanRelative, err := safeWorkspacePath(workspace, relativePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	info, err := os.Stat(target)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if info.IsDir() {
		entries, err := listProjectDirectory(workspace, target)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"path":    cleanRelative,
			"type":    "directory",
			"entries": entries,
		})
		return
	}
	writeProjectFilePayload(w, target, cleanRelative, info)
}

func (s *Server) handleCompatCreateProjectFile(w http.ResponseWriter, r *http.Request) {
	var payload projectFileWriteRequest
	if !decodeProjectFileJSON(w, r, &payload) {
		return
	}
	workspace, err := cleanWorkspacePath(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	target, cleanRelative, err := safeWorkspacePath(workspace, payload.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if cleanRelative == "." {
		writeError(w, http.StatusBadRequest, fmt.Errorf("path is required"))
		return
	}
	if payload.Type == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("type is required"))
		return
	}
	switch payload.Type {
	case "directory":
		if err := os.Mkdir(target, 0o755); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	case "file":
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if _, err := file.WriteString(payload.Content); err != nil {
			file.Close()
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if err := file.Close(); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("type must be file or directory"))
		return
	}
	info, err := os.Stat(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeProjectFilePayload(w, target, cleanRelative, info)
}

func (s *Server) handleCompatSaveProjectFile(w http.ResponseWriter, r *http.Request) {
	var payload projectFileWriteRequest
	if !decodeProjectFileJSON(w, r, &payload) {
		return
	}
	workspace, err := cleanWorkspacePath(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	target, cleanRelative, err := safeWorkspacePath(workspace, payload.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	info, err := os.Stat(target)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if info.IsDir() {
		writeError(w, http.StatusBadRequest, fmt.Errorf("path must be a file"))
		return
	}
	if err := os.WriteFile(target, []byte(payload.Content), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	info, err = os.Stat(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeProjectFilePayload(w, target, cleanRelative, info)
}

func (s *Server) handleCompatDeleteProjectFile(w http.ResponseWriter, r *http.Request) {
	var payload projectFileDeleteRequest
	if !decodeProjectFileJSON(w, r, &payload) {
		return
	}
	workspace, err := cleanWorkspacePath(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	target, cleanRelative, err := safeWorkspacePath(workspace, payload.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if cleanRelative == "." {
		writeError(w, http.StatusBadRequest, fmt.Errorf("cannot delete workspace root"))
		return
	}
	if _, err := os.Stat(target); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err := os.RemoveAll(target); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    cleanRelative,
		"deleted": true,
	})
}

func decodeProjectFileJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请求内容为空，请重新填写后提交"))
			return false
		}
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func (s *Server) handleCompatProjectTerminalRun(w http.ResponseWriter, r *http.Request) {
	var payload projectTerminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workspace, err := cleanWorkspacePath(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	commandText := strings.TrimSpace(payload.Command)
	if commandText == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("command is required"))
		return
	}
	cwd, cleanCWD, err := terminalWorkingDirectory(workspace, payload.CWD)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	output, exitCode, nextCWD, err := runProjectTerminalCommand(r.Context(), workspace, cwd, commandText)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if strings.TrimSpace(nextCWD) == "" {
		nextCWD = cwd
	}
	cleanNextCWD, err := relativeWorkspacePath(workspace, nextCWD)
	if err != nil {
		cleanNextCWD = cleanCWD
		nextCWD = cwd
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspacePath": workspace,
		"cwd":           cleanNextCWD,
		"absoluteCwd":   nextCWD,
		"command":       commandText,
		"output":        output,
		"exitCode":      exitCode,
	})
}

func (s *Server) handleCompatProjectTerminalStream(w http.ResponseWriter, r *http.Request) {
	var payload projectTerminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	workspace, err := cleanWorkspacePath(payload.WorkspacePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	commandText := strings.TrimSpace(payload.Command)
	if commandText == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("command is required"))
		return
	}
	cwd, cleanCWD, err := terminalWorkingDirectory(workspace, payload.CWD)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming is not supported"))
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	streamProjectTerminalCommand(r.Context(), w, flusher, workspace, cwd, cleanCWD, commandText)
}

func cleanWorkspacePath(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("workspace_path is required")
	}
	absolute, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace_path must be a directory")
	}
	return filepath.Clean(absolute), nil
}

func terminalWorkingDirectory(workspace string, cwd string) (string, string, error) {
	trimmed := strings.TrimSpace(cwd)
	if trimmed == "" || trimmed == "." {
		return workspace, ".", nil
	}
	if filepath.IsAbs(trimmed) {
		relative, err := relativeWorkspacePath(workspace, trimmed)
		if err != nil {
			return "", "", err
		}
		return filepath.Clean(trimmed), relative, nil
	}
	target, cleanRelative, err := safeWorkspacePath(workspace, trimmed)
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", "", err
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("cwd must be a directory")
	}
	return target, cleanRelative, nil
}

func relativeWorkspacePath(workspace string, target string) (string, error) {
	relative, err := filepath.Rel(workspace, filepath.Clean(target))
	if err != nil {
		return "", err
	}
	if relative == "." {
		return ".", nil
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("cwd must stay inside workspace")
	}
	return filepath.ToSlash(relative), nil
}

func safeWorkspacePath(workspace string, relativePath string) (string, string, error) {
	cleanRelative := filepath.Clean(strings.TrimSpace(relativePath))
	if cleanRelative == "." || cleanRelative == "" {
		cleanRelative = "."
	}
	if filepath.IsAbs(cleanRelative) || strings.HasPrefix(cleanRelative, ".."+string(filepath.Separator)) || cleanRelative == ".." {
		return "", "", fmt.Errorf("path must stay inside workspace")
	}
	target := filepath.Join(workspace, cleanRelative)
	relative, err := filepath.Rel(workspace, target)
	if err != nil {
		return "", "", err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("path must stay inside workspace")
	}
	return target, filepath.ToSlash(relative), nil
}

func runProjectTerminalCommand(ctx context.Context, workspace string, cwd string, commandText string) (string, int, string, error) {
	commandContext, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	shell := "/bin/sh"
	args := []string{"-lc", commandText + "\nterminal_status=$?\nprintf '" + projectTerminalCwdMarker + "%s\\n" + projectTerminalStatusMarker + "%s\\n' \"$PWD\" \"$terminal_status\"\n"}
	if _, err := os.Stat(shell); err != nil {
		shell = "cmd"
		args = []string{"/C", commandText}
	}
	command := exec.CommandContext(commandContext, shell, args...)
	command.Dir = cwd
	outputBytes, err := command.CombinedOutput()
	if commandContext.Err() == context.DeadlineExceeded {
		return trimTerminalOutput(string(outputBytes) + "\n命令执行超过 60 秒，已终止。"), 124, cwd, nil
	}
	output, nextCWD, exitCode := parseProjectTerminalOutput(string(outputBytes), cwd)
	if err != nil && nextCWD == "" {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return trimTerminalOutput(output), exitErr.ExitCode(), cwd, nil
		}
		return "", 0, "", err
	}
	cleanNextCWD, cleanErr := relativeWorkspacePath(workspace, nextCWD)
	if cleanErr != nil {
		return trimTerminalOutput(output + "\n当前目录已离开项目工作目录，已回到项目根目录。"), exitCode, workspace, nil
	}
	if cleanNextCWD == "" {
		return trimTerminalOutput(output), exitCode, workspace, nil
	}
	return trimTerminalOutput(output), exitCode, nextCWD, nil
}

func streamProjectTerminalCommand(ctx context.Context, w io.Writer, flusher http.Flusher, workspace string, cwd string, cleanCWD string, commandText string) {
	encoder := json.NewEncoder(w)
	writeEvent := func(payload map[string]any) {
		_ = encoder.Encode(payload)
		flusher.Flush()
	}
	stateFile, err := os.CreateTemp("", "nocode-terminal-*.state")
	if err != nil {
		writeEvent(map[string]any{"type": "error", "output": err.Error()})
		return
	}
	statePath := stateFile.Name()
	_ = stateFile.Close()
	defer os.Remove(statePath)

	commandContext, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	shell := "/bin/sh"
	args := []string{"-lc", commandText + "\nterminal_status=$?\nprintf '%s\\n%s\\n' \"$PWD\" \"$terminal_status\" > \"$NOCODE_TERMINAL_STATE\"\nexit \"$terminal_status\"\n"}
	if _, err := os.Stat(shell); err != nil {
		shell = "cmd"
		args = []string{"/C", commandText}
	}
	command := exec.CommandContext(commandContext, shell, args...)
	command.Dir = cwd
	command.Env = append(os.Environ(), "NOCODE_TERMINAL_STATE="+statePath)
	outputPipe, pipeWriter := io.Pipe()
	command.Stdout = pipeWriter
	command.Stderr = pipeWriter
	if err := command.Start(); err != nil {
		_ = pipeWriter.Close()
		writeEvent(map[string]any{"type": "error", "output": err.Error()})
		return
	}
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- command.Wait()
		_ = pipeWriter.Close()
	}()

	var output strings.Builder
	reader := bufio.NewReader(outputPipe)
	buffer := make([]byte, 4096)
	for {
		n, readErr := reader.Read(buffer)
		if n > 0 {
			chunk := string(buffer[:n])
			output.WriteString(chunk)
			writeEvent(map[string]any{"type": "output", "output": chunk})
		}
		if readErr != nil {
			break
		}
	}
	waitErr := <-waitDone
	exitCode, nextCWD := readProjectTerminalState(statePath, cwd)
	if commandContext.Err() == context.DeadlineExceeded {
		exitCode = 124
		nextCWD = cwd
		timeoutText := "\n命令执行超过 60 秒，已终止。"
		output.WriteString(timeoutText)
		writeEvent(map[string]any{"type": "output", "output": timeoutText})
	} else if waitErr != nil && exitCode == 0 {
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			writeEvent(map[string]any{"type": "error", "output": waitErr.Error()})
			return
		}
	}
	cleanNextCWD, cleanErr := relativeWorkspacePath(workspace, nextCWD)
	if cleanErr != nil {
		nextCWD = workspace
		cleanNextCWD = "."
		resetText := "\n当前目录已离开项目工作目录，已回到项目根目录。"
		output.WriteString(resetText)
		writeEvent(map[string]any{"type": "output", "output": resetText})
	}
	if strings.TrimSpace(cleanNextCWD) == "" {
		cleanNextCWD = cleanCWD
		nextCWD = cwd
	}
	writeEvent(map[string]any{
		"type":          "done",
		"workspacePath": workspace,
		"cwd":           cleanNextCWD,
		"absoluteCwd":   nextCWD,
		"command":       commandText,
		"output":        trimTerminalOutput(output.String()),
		"exitCode":      exitCode,
	})
}

func readProjectTerminalState(path string, fallbackCWD string) (int, string) {
	content, err := os.ReadFile(path)
	if err != nil {
		return 0, fallbackCWD
	}
	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	nextCWD := fallbackCWD
	if len(lines) > 0 && strings.TrimSpace(lines[0]) != "" {
		nextCWD = strings.TrimSpace(lines[0])
	}
	exitCode := 0
	if len(lines) > 1 {
		if parsed, err := strconv.Atoi(strings.TrimSpace(lines[1])); err == nil {
			exitCode = parsed
		}
	}
	return exitCode, nextCWD
}

func parseProjectTerminalOutput(output string, fallbackCWD string) (string, string, int) {
	markerIndex := strings.LastIndex(output, projectTerminalCwdMarker)
	if markerIndex < 0 {
		return output, fallbackCWD, 0
	}
	body := output[:markerIndex]
	trailer := output[markerIndex+len(projectTerminalCwdMarker):]
	lines := strings.SplitN(trailer, "\n", 2)
	nextCWD := strings.TrimSpace(lines[0])
	statusText := ""
	if len(lines) > 1 {
		statusLine := strings.TrimSpace(strings.SplitN(lines[1], "\n", 2)[0])
		statusText = strings.TrimPrefix(statusLine, projectTerminalStatusMarker)
	}
	exitCode := 0
	if parsed, err := strconv.Atoi(statusText); err == nil {
		exitCode = parsed
	}
	return body, nextCWD, exitCode
}

func trimTerminalOutput(output string) string {
	if len(output) <= projectTerminalOutputLimit {
		return output
	}
	return output[len(output)-projectTerminalOutputLimit:]
}

func readGitStatus(ctx context.Context, workspace string) map[string]any {
	branch, branchErr := runGit(ctx, workspace, "branch", "--show-current")
	head, headErr := runGit(ctx, workspace, "rev-parse", "--short", "HEAD")
	status, statusErr := runGit(ctx, workspace, "status", "--porcelain")
	if branchErr != nil && headErr != nil && statusErr != nil {
		return map[string]any{"available": false}
	}
	dirtyFiles := 0
	for _, line := range strings.Split(strings.TrimSpace(status), "\n") {
		if strings.TrimSpace(line) != "" {
			dirtyFiles++
		}
	}
	return map[string]any{
		"available":          true,
		"branch":             strings.TrimSpace(branch),
		"head":               strings.TrimSpace(head),
		"dirtyFiles":         dirtyFiles,
		"uncommittedChanges": readGitUncommittedChanges(ctx, workspace),
		"commits":            readGitRecentCommits(ctx, workspace),
	}
}

func runGit(ctx context.Context, workspace string, args ...string) (string, error) {
	commandContext, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	command := exec.CommandContext(commandContext, "git", args...)
	command.Dir = workspace
	output, err := command.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func runGitCombined(ctx context.Context, workspace string, args ...string) (string, error) {
	commandContext, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	command := exec.CommandContext(commandContext, "git", args...)
	command.Dir = workspace
	output, err := command.CombinedOutput()
	return string(output), err
}

type gitNameStatus struct {
	status string
	path   string
}

func readGitUncommittedChanges(ctx context.Context, workspace string) []map[string]any {
	var entries []gitNameStatus
	if output, err := runGit(ctx, workspace, "diff", "--name-status", "HEAD", "--"); err == nil {
		entries = append(entries, parseGitNameStatus(output)...)
	}
	if output, err := runGit(ctx, workspace, "ls-files", "--others", "--exclude-standard"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
			path := strings.TrimSpace(line)
			if path != "" {
				entries = append(entries, gitNameStatus{status: "A", path: path})
			}
		}
	}
	seen := make(map[string]bool)
	changes := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		if entry.path == "" || seen[entry.path] {
			continue
		}
		seen[entry.path] = true
		diff := ""
		if _, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(entry.path))); err == nil && entry.status == "A" {
			output, _ := runGitCombined(ctx, workspace, "diff", "--no-ext-diff", "--no-index", "--", "/dev/null", entry.path)
			diff = output
		} else if output, err := runGit(ctx, workspace, "diff", "--no-ext-diff", "HEAD", "--", entry.path); err == nil {
			diff = output
		}
		changes = append(changes, map[string]any{
			"id":         "git-uncommitted-" + gitReviewID(entry.path),
			"source":     "uncommitted",
			"path":       filepath.Join(workspace, filepath.FromSlash(entry.path)),
			"summary":    "Git 未提交" + gitChangeLabel(entry.status),
			"changeType": gitChangeType(entry.status),
			"diff":       trimGitDiff(diff),
		})
	}
	return changes
}

func readGitRecentCommits(ctx context.Context, workspace string) []map[string]any {
	output, err := runGit(ctx, workspace, "log", "-n", strconv.Itoa(projectGitCommitLimit), "--format=%H%x1f%h%x1f%ct%x1f%s")
	if err != nil {
		return nil
	}
	commits := make([]map[string]any, 0)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\x1f", 4)
		if len(parts) != 4 {
			continue
		}
		hash := parts[0]
		shortHash := parts[1]
		timestamp, _ := strconv.ParseInt(parts[2], 10, 64)
		title := parts[3]
		changes := readGitCommitChanges(ctx, workspace, hash, shortHash, title)
		commits = append(commits, map[string]any{
			"hash":       hash,
			"shortHash":  shortHash,
			"title":      title,
			"authoredAt": time.Unix(timestamp, 0).UTC(),
			"changes":    changes,
		})
	}
	return commits
}

func readGitCommitChanges(ctx context.Context, workspace string, hash string, shortHash string, title string) []map[string]any {
	output, err := runGit(ctx, workspace, "show", "--format=", "--name-status", hash, "--")
	if err != nil {
		return nil
	}
	entries := parseGitNameStatus(output)
	changes := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		if entry.path == "" {
			continue
		}
		diff, _ := runGit(ctx, workspace, "show", "--format=", "--no-ext-diff", hash, "--", entry.path)
		changes = append(changes, map[string]any{
			"id":          "git-commit-" + gitReviewID(shortHash+"-"+entry.path),
			"source":      "commit",
			"commitHash":  hash,
			"commitTitle": title,
			"path":        filepath.Join(workspace, filepath.FromSlash(entry.path)),
			"summary":     shortHash + " " + title,
			"changeType":  gitChangeType(entry.status),
			"diff":        trimGitDiff(diff),
		})
	}
	return changes
}

func parseGitNameStatus(output string) []gitNameStatus {
	var entries []gitNameStatus
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		status := strings.TrimSpace(fields[0])
		path := strings.TrimSpace(fields[len(fields)-1])
		if status != "" && path != "" {
			entries = append(entries, gitNameStatus{status: status, path: path})
		}
	}
	return entries
}

func gitChangeType(status string) string {
	switch {
	case strings.HasPrefix(status, "A"):
		return "add"
	case strings.HasPrefix(status, "D"):
		return "delete"
	default:
		return "modify"
	}
}

func gitChangeLabel(status string) string {
	switch gitChangeType(status) {
	case "add":
		return "新增"
	case "delete":
		return "删除"
	default:
		return "修改"
	}
}

func gitReviewID(value string) string {
	var builder strings.Builder
	for _, item := range strings.ToLower(value) {
		if (item >= 'a' && item <= 'z') || (item >= '0' && item <= '9') {
			builder.WriteRune(item)
			continue
		}
		builder.WriteByte('-')
	}
	return strings.Trim(builder.String(), "-")
}

func trimGitDiff(diff string) string {
	lines := strings.Split(diff, "\n")
	if len(lines) <= projectGitDiffLineLimit {
		return diff
	}
	trimmed := strings.Join(lines[:projectGitDiffLineLimit], "\n")
	return trimmed + "\n... (diff preview truncated)"
}

func listProjectDirectory(workspace string, directory string) ([]map[string]any, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		left := entries[i]
		right := entries[j]
		if left.IsDir() != right.IsDir() {
			return left.IsDir()
		}
		return strings.ToLower(left.Name()) < strings.ToLower(right.Name())
	})
	out := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		relative, err := filepath.Rel(workspace, filepath.Join(directory, entry.Name()))
		if err != nil {
			return nil, err
		}
		entryType := "file"
		if entry.IsDir() {
			entryType = "directory"
		}
		out = append(out, map[string]any{
			"name":       entry.Name(),
			"path":       filepath.ToSlash(relative),
			"type":       entryType,
			"size":       fileSize(info),
			"modifiedAt": info.ModTime().UTC(),
		})
	}
	return out, nil
}

func fileSize(info fs.FileInfo) int64 {
	if info.IsDir() {
		return 0
	}
	return info.Size()
}

func writeProjectFilePayload(w http.ResponseWriter, target string, cleanRelative string, info fs.FileInfo) {
	if info.IsDir() {
		writeJSON(w, http.StatusOK, map[string]any{
			"path":       cleanRelative,
			"type":       "directory",
			"size":       fileSize(info),
			"modifiedAt": info.ModTime().UTC(),
		})
		return
	}
	preview, truncated, binary, err := readProjectFilePreview(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":       cleanRelative,
		"type":       "file",
		"size":       info.Size(),
		"modifiedAt": info.ModTime().UTC(),
		"preview":    preview,
		"truncated":  truncated,
		"binary":     binary,
	})
}

func readProjectFilePreview(path string) (string, bool, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, false, err
	}
	defer file.Close()
	buffer := make([]byte, projectFilePreviewLimit+1)
	n, err := file.Read(buffer)
	if err != nil && n == 0 {
		return "", false, false, err
	}
	data := buffer[:n]
	truncated := n > projectFilePreviewLimit
	if truncated {
		data = data[:projectFilePreviewLimit]
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", truncated, true, nil
	}
	return string(data), truncated, false, nil
}
