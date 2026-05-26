package api

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const projectFilePreviewLimit = 256 * 1024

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
	preview, truncated, binary, err := readProjectFilePreview(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":      cleanRelative,
		"type":      "file",
		"size":      info.Size(),
		"modifiedAt": info.ModTime().UTC(),
		"preview":   preview,
		"truncated": truncated,
		"binary":    binary,
	})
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
		"available":  true,
		"branch":     strings.TrimSpace(branch),
		"head":       strings.TrimSpace(head),
		"dirtyFiles": dirtyFiles,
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
