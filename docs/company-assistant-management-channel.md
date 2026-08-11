# 董事长助理公司消息通道

本文记录公司化改造第一阶段的后端基础能力：公司设置、董事长助理档案、团队 leader 标记，以及董事长助理和团队 leader 之间的跨会话公司消息。

## 角色边界

- 董事长是玩家身份，档案首次保存后由后端锁定。
- 董事长助理是公司级角色，属于内置“董事长办公室”团队。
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
5. 后端强制覆盖 `title=董事长助理`。
6. 后端保存档案，并通过内置 `company_office` 团队模板创建 `kind=company` 的“董事长办公室”会话。

公司级助理会话只包含一个参与者：

- `team.id=company_office`
- `team.name=董事长办公室`
- `type=005`
- `name` 使用生成档案里的助理姓名

前端当前在像素办公室底部显示激活面板：

- 董事长档案未锁定时，优先显示首次身份确认面板。
- 董事长称呼和职位保存后不可在前端继续修改。
- 默认模型未配置时，引导进入模型配置。
- 默认模型已配置但助理未生成时，允许生成董事长助理。
- 生成成功后自动选择“董事长办公室”公司级会话。

## 公司消息通道

公司级消息统一使用员工目录和 `send_message`：

- `list_positions` 对董事长助理列出公司所有岗位和角色；对团队负责人列出当前团队可招聘岗位。
- `list_employees role=team_leader` 列出当前公司里可联系的团队 leader，并返回姓名和工号。
- `send_message` 通过 `target_id` 投递消息；员工工号投递跨会话公司消息，群号投递群聊消息。

`send_message` 公司路由权限规则：

- 董事长助理可以发给团队 leader。
- 团队 leader 可以发给董事长助理。
- 团队 leader 之间可以互相发送消息。
- 普通员工只能发给本团队员工，跨团队调用会失败。

## 运行时投递

跨会话公司消息复用运行时消息和事件机制：

1. 工具解析发送者身份。
2. 网关按工号定位目标员工、目标会话和会话内员工。
3. 把发送者身份、正文和回复要求写入持久化 Mailbox，并为目标 Agent 创建未读 receipt。
4. 向 Runtime Inbox 写入只含 Mailbox 消息 ID 的提示。`queued` 在目标空闲时启动新轮次，运行中则排队；`steer` 在当前 Run 的安全点引导；`silent` 只入箱，等下一次运行时带入。
5. 记录 `agent.message_delivered` 事件，`scope=company`。

目标 Agent 通过 `read_messages` 读取 Mailbox 正文；`agent.message_delivered` 事件继续保存完整正文，用于审计和界面展示。
