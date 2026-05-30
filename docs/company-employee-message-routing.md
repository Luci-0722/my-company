# 员工目录与公司消息路由

本文记录公司级员工管理和统一消息路由的第一版实现。

## 员工目录

员工目录使用 `Employee` 作为公司级身份来源。`ConversationAgent` 仍是内部会话参与者结构体，但会通过 `employeeId` 绑定到稳定工号。

员工档案包含：

- `id`：全公司唯一工号。
- `agentType`：来源岗位类型。
- `participantId`：主会话里的员工实例 ID。
- `conversationId`：主工作会话。
- `workspacePath`：所属工作区。
- `teamId` / `teamName`：所属团队。
- `name`：员工姓名。
- `title`：岗位。
- `role`：消息权限角色。
- `status`：员工状态。

当前角色：

- `employee`：普通员工。
- `team_leader`：团队负责人。
- `executive_assistant`：董事长助理。
- `chairman`：董事长。

## 生成入口

新创建的团队会话会为初始参与者创建员工档案，并把工号写入参与者。

招聘新员工时会创建新的员工档案。

董事长助理会话创建时会为助理创建员工档案。

旧会话不会自动迁移历史参与者；后续如果需要处理历史数据，应由用户明确要求后再做一次性迁移。

## 员工查询

新增 API：

- `GET /api/employees`
- `GET /v1/employees`

新增员工工具：

- `list_positions`
- `list_employees`

`list_positions` 按当前调用者权限列出岗位：董事长助理按全公司员工目录汇总所有岗位、权限角色和人数；团队负责人只列出自己当前团队配置里的可招聘岗位；普通员工只按本团队员工目录汇总岗位。

`list_employees` 按当前调用者权限过滤结果，返回工号、姓名、岗位、权限角色、团队、会话和会话内员工 ID。它支持 `role`、`title`、`team_name` 过滤。

普通员工只能查询本团队员工；团队负责人可以查询本团队员工、其他团队负责人和董事长助理；董事长助理可以查询全公司员工。查询团队负责人应使用 `role=team_leader`，不要依赖岗位名称。

## 公司消息路由

`send_message` 新增 `target_employee_id` 和 `target_employee_name` 参数。两者必须同时填写，消息才会走公司级路由：

1. 根据当前员工的 `employeeId` 找到发送方员工档案。
2. 根据 `target_employee_id` 找到目标员工档案。
3. 校验 `target_employee_name` 和员工档案姓名一致，避免只凭工号误投递。
4. 执行公司消息权限检查。
5. 根据目标员工的 `conversationId` 和 `participantId` 投递到目标员工所在会话。

消息投递会统一生成发送方身份信息，并同时写入系统通知、`agent.message_delivered` 事件和 `read_message` 返回值。当前字段包括：

- `from_agent_id` / `from_agent_name`：发送方会话内员工 ID 和姓名。
- `from_agent_type` / `from_agent_title`：发送方岗位类型和岗位名称。
- `from_employee_id` / `from_employee_name`：发送方公司工号和员工姓名。
- `from_agent_role`：发送方权限角色，例如 `team_leader`、`employee`、`executive_assistant`。
- `from_conversation_id`、`from_team_id`、`from_team_name`：发送方所在会话和团队。

权限规则：

- 普通员工只能联系本团队员工。
- 团队负责人可以联系本团队员工、其他团队负责人和董事长助理。
- 董事长助理可以联系所有团队负责人。
- 董事长可以联系任意员工。

内置岗位默认都使用 `list_employees` 查询员工、使用 `send_message` 发送公司消息。旧的独立管理通道已删除。
