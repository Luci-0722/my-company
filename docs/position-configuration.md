# 岗位配置模型

岗位不再由代码硬编码注入。用户初始可用的岗位和团队来自 `bundled_agents/`、`bundled_teams/` 资源文件；用户后续新建和编辑的岗位保存在配置中。

## 字段语义

- `AgentConfig.ID`：岗位编号，必须是纯数字，例如 `001`。
- `AgentConfig.Name`：岗位名称，例如 `负责人`、`董事长助理`。
- `ConversationAgent.Type`：会话员工来源岗位编号。
- `ConversationAgent.Title`：会话员工岗位名称快照。
- `Employee.ID` / `ConversationAgent.EmployeeID`：员工工号。
- `Employee.Role`：公司消息权限角色，不表示岗位。

## 创建规则

前端新建岗位时按已有岗位编号生成下一个三位数字编号，例如 `001`、`002`。岗位名称由用户编辑。

系统启动和配置归一化时，如果用户还没有任何岗位或团队配置，会使用 bundled 资源作为初始配置。已有配置不会被旧字段或旧岗位名自动迁移、兼容或兜底转换。

董事长助理也必须对应一个配置中的岗位。生成董事长助理会话时，系统优先使用已配置的 `assistant.agentId`；没有配置时按岗位名称 `董事长助理` 查找已启用岗位。
