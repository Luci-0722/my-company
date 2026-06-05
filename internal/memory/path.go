package memory

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"nocode_go/internal/domain"
)

// AgentWorkspacePath 返回员工记忆管理员使用的会话级工作区路径。
func AgentWorkspacePath(rootPath string, conversationID domain.ID, agentID string) string {
	root := strings.TrimSpace(rootPath)
	if root == "" {
		root = defaultNocodeHomePath()
	}
	safeConversationID := safeMemoryPathSegment(string(conversationID), "conversation")
	safeAgentID := safeMemoryPathSegment(agentID, "agent")
	return filepath.Join(root, "conversations", safeConversationID, "agents", safeAgentID)
}

func defaultNocodeHomePath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ".nocode"
	}
	return filepath.Join(home, ".nocode")
}

var unsafeMemoryPathChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeMemoryPathSegment(value string, fallback string) string {
	segment := unsafeMemoryPathChars.ReplaceAllString(strings.TrimSpace(value), "_")
	segment = strings.Trim(segment, "._-")
	if segment == "" {
		return fallback
	}
	return segment
}
