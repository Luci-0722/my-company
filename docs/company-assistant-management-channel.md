# 董事长助理管理通道

本文记录公司化改造第一阶段的后端基础能力：公司设置、董事长助理档案、团队 leader 标记，以及董事长助理和团队 leader 之间的跨会话管理消息。

## 角色边界

- 董事长是玩家身份，档案首次保存后由后端锁定。
- 董事长助理是公司级角色，不属于普通团队。
- 董事长助理只能提醒、整理状态和传话，不能直接创建团队、修改团队或配置模型。
- 团队 leader 是团队对外管理接口。
- 普通员工只能在团队会话内通信。

## 公司设置

后端新增 `CompanySettings`：

- `owner` 保存董事长档案。
- `assistant` 保存董事长助理档案。

API：

- `GET /api/settings/company` 读取公司设置。
- `PUT /api/settings/company` 保存公司设置。
- `POST /api/settings/company/assistant/generate` 使用默认模型生成董事长助理档案，并创建公司级助理会话。

保存规则：

- 助理职位强制为 `董事长助理`。
- 董事长称呼首次填写后会设置 `owner.locked=true`。
- 董事长档案锁定后，后端拒绝修改。
- 助理档案只生成一次；已经生成后再次调用生成接口只会返回现有档案和公司会话。
- 如果模型生成失败，后端使用内置默认助理档案兜底，避免阻断游戏启动。

## 助理激活

助理激活流程：

1. 前端要求玩家先填写董事长称呼和职位，并通过 `PUT /api/settings/company` 锁定档案。
2. 前端确认默认模型已配置。
3. 调用 `POST /api/settings/company/assistant/generate`。
4. 后端调用默认模型生成结构化 JSON 档案。
5. 后端强制覆盖 `agentId=executive_assistant` 和 `title=董事长助理`。
6. 后端保存档案，并创建 `kind=company` 的“董事长办公室”会话。

公司级助理会话只包含一个参与者：

- `id=executive_assistant`
- `type=executive_assistant`
- `name` 使用生成档案里的助理姓名

前端当前在像素办公室底部显示激活面板：

- 董事长档案未锁定时，优先显示首次身份确认面板。
- 董事长称呼和职位保存后不可在前端继续修改。
- 默认模型未配置时，引导进入模型配置。
- 默认模型已配置但助理未生成时，允许生成董事长助理。
- 生成成功后自动选择“董事长办公室”公司级会话。

## 管理通道

保留原有团队内工具：

- `send_message` 只负责当前团队会话内的 Agent 私聊或群聊。
- `read_message` 读取投递给当前 Agent 的消息。

新增管理工具：

- `list_employees role=team_leader` 列出当前公司里可联系的团队 leader。
- `send_management_message` 负责董事长助理和团队 leader 之间的跨会话消息。

`send_management_message` 权限规则：

- 董事长助理可以发给指定 `target_team_id` 的 leader。
- 团队 leader 可以发给董事长助理。
- 普通员工调用会失败。

## 运行时投递

跨会话管理消息复用运行时消息和事件机制：

1. 工具解析发送者身份。
2. 网关定位目标会话和目标 Agent。
3. 给目标 Agent 追加一条管理通知消息。
4. 如果目标 Agent 空闲，则触发目标 Agent run；如果正在运行，则进入 inbox。
5. 记录 `agent.message_delivered` 事件，`scope=management`。

管理消息事件仍由 `read_message` 读取完整正文，避免把完整消息直接塞进通知里。
