package api

import (
	"encoding/json"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestVisitorCompanySnapshotExcludesPrivateRuntimeFields(t *testing.T) {
	conversations := visitorConversationSummaries([]domain.Conversation{{
		ID: "conversation-1", Title: "开发团队", WorkspacePath: "/private/project",
	}})
	employees := visitorEmployeeSummaries([]domain.Employee{{
		ID: "employee-1", Name: "测试员工", Title: "工程师", TeamName: "开发团队",
		ConversationID: "conversation-1", ParticipantID: "participant-1", WorkspacePath: "/private/project",
		RuntimeConfig: &domain.EmployeeRuntimeConfig{SystemPrompt: "内部提示词"},
	}})
	payload, err := json.Marshal(visitorCompanySnapshot{CompanyName: "测试公司", Conversations: conversations, Employees: employees})
	if err != nil {
		t.Fatalf("序列化访客公司快照失败：%v", err)
	}
	content := string(payload)
	for _, privateField := range []string{"workspacePath", "runtimeConfig", "systemPrompt", "/private/project", "内部提示词"} {
		if strings.Contains(content, privateField) {
			t.Fatalf("访客公司快照不应包含私有字段 %q：%s", privateField, content)
		}
	}
	if !strings.Contains(content, `"name":"测试员工"`) || !strings.Contains(content, `"conversationId":"conversation-1"`) {
		t.Fatalf("访客公司快照缺少公开员工字段：%s", content)
	}
}
