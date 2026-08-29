package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
)

type instructionFile struct {
	path    string
	content string
}

func buildAgentSystemPrompt(conversation domain.Conversation, config domain.AgentConfig, company domain.CompanySettings) string {
	workspacePath := conversation.WorkspacePath
	sections := []string{strings.TrimSpace(config.SystemPrompt)}
	if ownerIdentity := renderOwnerIdentity(company.Owner); ownerIdentity != "" {
		sections = append(sections, ownerIdentity)
	}
	if companyIdentity := renderCompanyIdentity(company); companyIdentity != "" {
		sections = append(sections, companyIdentity)
	}
	if teamProtocol := renderTeamCollaborationProtocol(conversation.Team); teamProtocol != "" {
		sections = append(sections, teamProtocol)
	}
	if teamBoardProtocol := renderTeamBoardProtocol(config.Toolbox); teamBoardProtocol != "" {
		sections = append(sections, teamBoardProtocol)
	}
	sections = append(sections, resources.CommonAgentPromptSectionsFor(config.ID)...)
	sections = append(sections, buildEnvironmentSection(workspacePath, conversation.WorkspaceRoots))
	if files := loadAgentPromptSources(workspacePath); len(files) > 0 {
		sections = append(sections, renderInstructionFiles(files))
	}
	return strings.Join(nonEmptySections(sections), "\n\n")
}

func renderTeamBoardProtocol(toolbox domain.AgentToolboxConfig) string {
	hasBoard := false
	for _, name := range []string{"team_task_list", "team_task_read", "team_task_claim", "team_task_manage_create", "company_team_task_create"} {
		if agentAllowsCapability(toolbox, name) {
			hasBoard = true
			break
		}
	}
	if !hasBoard {
		return ""
	}
	return strings.Join([]string{
		"# 看板协作协议",
		"- 看板是任务状态唯一事实源，消息不是任务状态。",
		"- 先真实调用看板工具，再声称已经认领、分派、提交或完成。",
		"- 开始工作前读取完整任务卡；验收标准不清楚时先提问，不擅自改写目标。",
		"- 认领任务后使用 team_task_plan_update 维护自己的完整 Todo 计划快照；Todo 状态就是执行进度，不手填百分比。",
		"- 提交待验收前必须至少有一个有效 Todo，且所有非取消 Todo 都已完成。",
		"- 创建子任务时用 dependency_task_ids 声明上游卡片；负责人可用 team_task_dependencies_update 调整依赖，上游验收完成前下游不会派发。",
		"- 负责人修改任务定义或依赖后，系统会通知当前负责人；收到通知后必须重新调用 team_task_read，并按最新 revision 和任务定义执行。",
		"- 成员提交待验收后，系统会自动唤醒团队负责人；负责人验收通过后，系统会自动解锁并唤醒下游负责人。",
		"- 只在状态、责任人、阻塞或交付证据发生实际变化时更新，禁止把每个命令写成任务。",
		"- 完成工作不等于完成任务；Agent 只能提交待验收，不能自行宣布验收通过。",
		"- 需要同事立即注意时使用 send_message，但发送消息后仍要把最终状态写回看板。",
		"- 任何修改必须使用最新 revision。冲突时重新读取任务卡后再操作。",
	}, "\n")
}

func renderCompanyIdentity(company domain.CompanySettings) string {
	name := strings.TrimSpace(company.Name)
	if name == "" {
		return ""
	}
	return strings.Join([]string{
		"# 公司身份",
		fmt.Sprintf("- 公司名称：%s", name),
		"协作、汇报、称呼组织和理解业务上下文时，必须使用这个公司名称。",
	}, "\n")
}

func renderOwnerIdentity(owner domain.OwnerProfile) string {
	name := strings.TrimSpace(owner.Name)
	role := strings.TrimSpace(owner.Title)
	description := strings.TrimSpace(owner.Description)
	if name == "" && role == "" && description == "" {
		return ""
	}
	lines := []string{
		"# 用户身份",
		"与你对话的用户身份如下。理解需求、称呼用户、判断优先级和协作方式时必须参考该身份；不要把用户误认为团队里的某个 Agent。",
	}
	if name != "" {
		lines = append(lines, fmt.Sprintf("- 称呼：%s", name))
	}
	if role != "" {
		lines = append(lines, fmt.Sprintf("- 身份：%s", role))
	}
	if description != "" {
		lines = append(lines, fmt.Sprintf("- 说明：%s", description))
	}
	return strings.Join(lines, "\n")
}

func renderTeamCollaborationProtocol(team domain.ConversationTeam) string {
	protocol := strings.TrimSpace(team.CollaborationProtocol)
	if protocol == "" {
		return ""
	}
	name := strings.TrimSpace(team.Name)
	if name == "" {
		name = strings.TrimSpace(team.TemplateID)
	}
	lines := []string{"# 团队协作协议"}
	if name != "" {
		lines = append(lines, fmt.Sprintf("你当前属于团队：%s。", name))
	}
	lines = append(lines, protocol)
	return strings.Join(lines, "\n\n")
}

func loadAgentPromptSources(workspacePath string) []instructionFile {
	workspace, err := filepath.Abs(workspacePath)
	if err != nil || strings.TrimSpace(workspacePath) == "" {
		workspace, _ = os.Getwd()
	}
	path := filepath.Join(workspace, "AGENTS.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return nil
	}
	return []instructionFile{{path: path, content: content}}
}

func buildEnvironmentSection(workspacePath string, workspaceRoots []string) string {
	workspace, err := filepath.Abs(workspacePath)
	if err != nil || strings.TrimSpace(workspacePath) == "" {
		workspace, _ = os.Getwd()
	}
	lines := []string{
		"# 环境上下文",
		fmt.Sprintf(" - 工作目录: %s", workspace),
	}
	if len(workspaceRoots) > 0 {
		lines = append(lines, " - 额外授权项目目录:")
		for _, root := range workspaceRoots {
			if strings.TrimSpace(root) != "" {
				lines = append(lines, fmt.Sprintf("   - %s", root))
			}
		}
	}
	lines = append(lines,
		fmt.Sprintf(" - 日期: %s", time.Now().Format(time.DateOnly)),
		fmt.Sprintf(" - 平台: %s %s", goruntime.GOOS, goruntime.GOARCH),
	)
	return strings.Join(lines, "\n")
}

func discoverInstructionFiles(workspacePath string) []instructionFile {
	workspace, err := filepath.Abs(workspacePath)
	if err != nil || strings.TrimSpace(workspacePath) == "" {
		workspace, _ = os.Getwd()
	}
	var dirs []string
	for current := workspace; ; current = filepath.Dir(current) {
		dirs = append(dirs, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	reverseStrings(dirs)

	var files []instructionFile
	for _, dir := range dirs {
		for _, candidate := range []string{
			filepath.Join(dir, "Agent.md"),
			filepath.Join(dir, "AGENTS.md"),
			filepath.Join(dir, "claude.md"),
			filepath.Join(dir, "CLAUDE.md"),
			filepath.Join(dir, ".claude", "CLAUDE.md"),
			filepath.Join(dir, ".claude", "instructions.md"),
		} {
			data, err := os.ReadFile(candidate)
			if err != nil {
				continue
			}
			content := strings.TrimSpace(string(data))
			if content != "" {
				files = append(files, instructionFile{path: candidate, content: content})
			}
		}
	}
	return dedupeInstructionFiles(files)
}

func renderInstructionFiles(files []instructionFile) string {
	sections := []string{"# Claude instructions"}
	for _, file := range files {
		sections = append(sections, "## "+filepath.Base(file.path), collapseBlankLines(file.content))
	}
	return strings.Join(sections, "\n\n")
}

func dedupeInstructionFiles(files []instructionFile) []instructionFile {
	seen := map[string]bool{}
	deduped := make([]instructionFile, 0, len(files))
	for _, file := range files {
		normalized := collapseBlankLines(file.content)
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		deduped = append(deduped, file)
	}
	return deduped
}

func collapseBlankLines(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	previousBlank := false
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t\r")
		blank := strings.TrimSpace(line) == ""
		if blank && previousBlank {
			continue
		}
		out = append(out, line)
		previousBlank = blank
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func nonEmptySections(sections []string) []string {
	out := make([]string, 0, len(sections))
	for _, section := range sections {
		if strings.TrimSpace(section) != "" {
			out = append(out, section)
		}
	}
	return out
}

func reverseStrings(items []string) {
	for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
		items[left], items[right] = items[right], items[left]
	}
}
