package store

import (
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

const employeeRuntimeConfigMigrationVersion = 3

// migrateEmployeeRuntimeConfig 把旧员工依赖岗位模板的配置冻结为个人运行配置。
func migrateEmployeeRuntimeConfig(employee domain.Employee, settings domain.Settings) (domain.Employee, error) {
	if employee.RuntimeConfig != nil {
		return employee, nil
	}
	templateID := strings.TrimSpace(employee.AgentType)
	for _, config := range settings.Agents.Items {
		if strings.TrimSpace(config.ID) != templateID {
			continue
		}
		runtimeConfig := domain.RuntimeConfigFromAgentConfig(config)
		if modelName := strings.TrimSpace(employee.ModelName); modelName != "" {
			runtimeConfig.ModelName = modelName
		}
		if employee.ToolboxOverride != nil {
			runtimeConfig.Toolbox = cloneAgentToolbox(*employee.ToolboxOverride)
		}
		employee.RuntimeConfig = &runtimeConfig
		employee.ModelName = ""
		employee.ToolboxOverride = nil
		return employee, nil
	}
	return domain.Employee{}, fmt.Errorf("员工 %s 的来源岗位模板 %s 不存在，无法迁移独立运行配置", employee.ID, templateID)
}

// migrateEmployeePersonality 把旧公司配置里的秘书性格归并到统一员工档案。
func migrateEmployeePersonality(employee domain.Employee, settings domain.Settings) domain.Employee {
	if employee.Role != domain.EmployeeRoleExecutiveAssistant || strings.TrimSpace(employee.Personality) != "" {
		return employee
	}
	employee.Personality = domain.AssistantPersonalityDescription(settings.Company.Assistant.Personality)
	return employee
}

func cloneAgentToolbox(toolbox domain.AgentToolboxConfig) domain.AgentToolboxConfig {
	return domain.AgentToolboxConfig{
		ToolGroups:         append([]string(nil), toolbox.ToolGroups...),
		Tools:              append([]string(nil), toolbox.Tools...),
		DisabledTools:      append([]string(nil), toolbox.DisabledTools...),
		Skills:             append([]string(nil), toolbox.Skills...),
		DisabledMCPServers: append([]string(nil), toolbox.DisabledMCPServers...),
	}
}
