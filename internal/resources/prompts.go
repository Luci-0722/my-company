package resources

import "nocode_go/internal/domain"

// DefaultAgentConfigs 返回系统首次初始化时创建的岗位配置。
// 岗位由用户配置创建，系统不再注入硬编码内置岗位。
func DefaultAgentConfigs() []domain.AgentConfig {
	return []domain.AgentConfig{}
}

// BuiltInAgentConfigs 返回内置岗位配置。
// 当前架构不再提供内置岗位，保留函数用于旧调用点编译期兼容。
func BuiltInAgentConfigs() []domain.AgentConfig {
	return []domain.AgentConfig{}
}

func cloneStringList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}
