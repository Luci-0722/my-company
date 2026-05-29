# 公司通讯消息提醒 TODO

本文记录公司通讯录消息提醒的第一阶段设计。当前目标不是建设完整通知中心，也不是恢复工具审批流程，而是让董事长在公司通讯入口里看见“公司里有人找你、有事项需要处理”。

## 产品原则

- 提醒要服务董事长决策，不监听员工全部过程。
- 通讯录只显示需要关注的未读感，不把工具调用、思考过程和普通团队讨论都变成通知。
- 第一版优先做公司通讯入口和公司成员列表里的提示，不单独做全局通知中心。
- 提醒按事项聚合，避免同一个 run 中间过程产生大量提示。

## 需要提醒董事长的消息

1. 员工或团队负责人主动发给董事长助理的消息。
2. 董事长助理整理后需要董事长查看的消息。
3. 后台员工完成一轮任务，并且该任务不是董事长当前正在查看的会话。
4. 员工运行失败、取消或卡住，需要董事长介入判断下一步。
5. 跨团队公司消息中带有 `need_reply=true` 的事项。

## 不需要提醒董事长的消息

1. 员工之间普通私聊。
2. 团队群聊中的普通讨论。
3. 工具调用开始、工具调用完成、文件修改事件和模型流式输出。
4. 董事长当前正在查看的会话里的普通回复。
5. 同一个 run 里的每一次 `send_message` 中间过程。

## 第一阶段 UI 表现

- “公司通讯”按钮显示未读角标。
- 公司成员列表按联系人显示未读数。
- 项目组折叠行显示组内未读汇总。
- 董事长助理卡片可以显示更强的“待处理”状态，因为助理是公司消息中枢。
- 点开某个联系人或项目组后，将对应未读标记为已读。

## 后端待办

1. 新增轻量的公司通讯提醒模型，例如 `CompanyMessageNotice`。
2. 在 store 中持久化提醒，支持创建、列表、按联系人标记已读。
3. 在 run 终态处按规则生成聚合提醒。
4. 在公司消息投递处只记录可能需要关注的消息元信息，不直接给每条消息生成董事长提醒。
5. 增加 API：
   - `GET /api/company-message-notices`
   - `POST /api/company-message-notices/read`
   - `GET /api/company-message-notices/summary`

## 数据字段草案

```go
type CompanyMessageNotice struct {
    ID             domain.ID
    ConversationID domain.ID
    RunID          domain.ID
    FromEmployeeID domain.ID
    ToEmployeeID   domain.ID
    AgentID        string
    Kind           string
    Title          string
    Summary        string
    Status         string
    CreatedAt      time.Time
    ReadAt         time.Time
}
```

## 实施顺序

1. 先完成后端模型、store 和 API。
2. 再接入 run 终态生成提醒。
3. 最后更新公司通讯录 UI，显示按钮角标、联系人未读数和项目组汇总。
