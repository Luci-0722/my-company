# 持久化 Agent Inbox 设计

## 背景

当前 `runtime.AgentInbox` 是内存队列，只在目标员工已经运行时作为安全点消息缓冲使用。`gateway` 在投递员工消息时，如果目标员工正在运行，会把消息放入 inbox；如果目标员工空闲，则直接写入会话消息并启动 runtime。

这套链路已经适合做“员工间异步消息唤醒”，但不能承载公司级消息、定时任务、档案变更通知等场景，因为消息在进程重启后会丢失，也没有统一的“先入队、再触发或等待注入”的底层能力。

## 目标

- 把 inbox 从内存缓冲增强为可持久化队列。
- 所有异步注入都统一走 inbox，包括员工消息、公司级通知、未来定时任务和档案变更通知。
- 触发式消息仍然沿用现有 `send_message` 的唤醒方式：入队后触发目标员工 runtime。
- 非触发式消息只入队，不主动启动 runtime；员工下一次运行时自动 drain。
- `Drain` 成功后删除 inbox 消息，不保留 inbox 历史。长期留存交给会话消息和记忆系统。

## 非目标

- 不在本阶段建设公司公告 UI。
- 不在 inbox 中保留已读、已注入、审计历史。
- 不把 inbox 设计成长期记忆表。
- 不改变员工长期记忆的召回策略。

## 数据模型

新增持久化实体 `AgentInboxMessage`：

```text
id
conversation_id
agent_id
employee_id
role
content
source
mode
available_at
created_at
metadata_json
```

字段语义：

- `conversation_id`：目标员工当前运行所在会话。
- `agent_id`：目标会话内 Agent ID，是 runtime drain 的主键之一。
- `employee_id`：公司员工工号，便于公司级消息按员工寻址后落到具体 agent。
- `role`：注入为 `user` 或 `system` 语义。初期优先使用 `user`，并用正文前缀表达系统内部通知。
- `content`：最终要注入上下文的正文。
- `source`：消息来源，例如 `employee_message`、`company_message`、`profile_change`、`schedule`。
- `mode`：`inject_only` 或 `trigger`。该字段用于投递侧决策，runtime drain 不需要分支。
- `available_at`：未来定时任务可用。drain 只取 `available_at <= now` 的消息。
- `metadata_json`：保留 `need_reply`、原始 message id、发送人等扩展信息。

## 接口设计

保留 `AgentInbox` 作为 runtime 依赖边界，但改成带上下文和错误返回：

```go
type AgentInbox interface {
    Add(ctx context.Context, message domain.Message) error
    Drain(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.Message, error)
}
```

实现：

- `MemoryAgentInbox`：测试和临时运行使用，行为与现在一致。
- `StoreAgentInbox`：生产默认实现，底层调用 store 的持久化接口。

Store 增加：

```go
EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error
DrainAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.AgentInboxMessage, error)
```

`DrainAgentInboxMessages` 必须在同一个锁或事务中完成“查询可用消息”和“删除消息”，避免重复注入。

## 投递流程

所有异步投递先进入 inbox：

```text
构造 domain.Message
  -> Inbox.Add
  -> 如果 mode=trigger，调用现有 wake/runtime 启动逻辑
  -> runtime 在启动或安全点 Drain
  -> AddMessage 写入会话消息
  -> 加入当前上下文
  -> 进入现有记忆归档链路
```

这样触发式和非触发式只有一个差异：

- `trigger`：入队后主动启动或唤醒目标 runtime。
- `inject_only`：只入队，等待目标员工下一次运行时 drain。

## 与现有 gateway 的关系

`gateway.deliverToAgentWithRunID` 需要调整为统一入队：

- 目标员工正在运行：`Inbox.Add` 后返回，不直接写会话消息。
- 目标员工空闲且需要触发：`Inbox.Add` 后创建 run 或启动 runtime。
- 目标员工空闲且不触发：只 `Inbox.Add`。

现有 `scheduleIdleInboxWake` 可以保留语义，但实现上不再先从内存队列 drain 再手动写消息，而是触发 runtime，让 runtime 自己走统一 drain。

## Runtime Drain

`runtime.drainInboxMessages` 继续作为唯一注入点：

1. 调用 `Inbox.Drain(ctx, conversationID, agentID, now)`。
2. 对返回的每条 `domain.Message` 调用 `Store.AddMessage`。
3. 追加到 `state.Messages`。
4. 更新 token ledger。
5. 对员工消息通知继续发布 `EventMessageAdded`。

Drain 删除后，如果 `Store.AddMessage` 失败，会出现消息已经从 inbox 删除但未写入会话的风险。实现时优先让持久化 inbox 返回后再写会话消息，接受这个极小窗口；如果后续需要更强一致性，再把 drain 和 add message 合并到 store 事务中。

## 定时任务

定时任务不需要独立消息通道。调度器只创建 `available_at` 在未来的 inbox 消息：

- 到点需要主动执行：`mode=trigger`，调度器到点唤醒。
- 只需要下次运行提醒：`mode=inject_only`，runtime 下次 drain 时读取。

## 档案变更通知

例如性别变更：

```text
source=profile_change
mode=trigger 或 inject_only
content=<system message> 你的性别已经更改为“女”。
```

这条消息不直接写入系统提示词，也不修改长期记忆文件。它先作为 inbox 消息进入当前上下文，再由现有会话消息和记忆系统处理后续留存。

## 测试策略

- `MemoryAgentInbox` 保持现有 Add/Drain 顺序和清空行为。
- `StoreAgentInbox` 覆盖进程重启后仍能 drain。
- SQLite 和 JSONFile store 覆盖 drain 后删除。
- Runtime 测试覆盖 pending inbox 消息会被注入 `state.Messages` 并写入会话消息。
- Gateway 测试覆盖 active agent、idle trigger、inject_only 三条路径都先写 inbox。
- 定时相关测试覆盖 `available_at` 未到不 drain，到点后 drain。

## 实施顺序

1. 增加领域模型和 store 接口。
2. 实现 MemoryStore、JSONFileStore、SQLiteStore 的持久化 inbox。
3. 改造 `runtime.AgentInbox` 接口和 `MemoryAgentInbox`。
4. 新增 `StoreAgentInbox` 并在 server 初始化中默认使用。
5. 改造 gateway，使异步投递统一入 inbox。
6. 补充 trigger 和 inject_only 的调用入口。
7. 再设计公司级消息和定时任务的上层 API。
