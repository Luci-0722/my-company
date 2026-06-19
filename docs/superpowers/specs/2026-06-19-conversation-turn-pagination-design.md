# 会话轮次分页设计

## 背景

当前前端打开会话时会调用 `GET /api/conversations/{id}`，后端一次性返回该会话的全部 `messages`、全部 `runs`，以及每个 run 的全部 `events`。前端再通过 `replayConversation(messages, runs)` 把这些数据重放成 `TimelineItem[]`。

当某条会话持续增长后，这个模型会同时放大三个成本：

- 网络和 JSON 解析需要处理完整历史。
- 前端每次切换会话都要重放完整历史。
- 当前页面长时间打开时，`TimelineItem[]` 会随着新事件不断增长。

目标是让会话默认只加载最近一页，并在用户向上查看历史时按页加载更早内容；同时避免当前已显示内容无限增长。

## 分页单位

分页单位使用“会话轮次”，而不是裸消息条数或裸 run 数量。

一轮包含：

- 一个可作为锚点的用户消息或系统消息。
- 由该锚点消息触发的 runs。
- 这些 runs 的 events。
- 这些 runs 产生或关联的 assistant messages。

这样可以保证一页内容的边界是完整的，不会出现只加载到用户问题、但回答或工具过程缺失的情况。

## 边界规则

后端组装轮次时按下面规则处理特殊情况：

- `run.userMessageId` 指向某条用户消息时，该 run 归入这条用户消息所在轮次。
- assistant message 有 `runId` 时，归入对应 run 所在轮次。
- 没有 `userMessageId` 的 run 作为独立轮次，按 `createdAt` 插入时间线。
- 没有关联 run 的普通消息作为独立轮次。
- 仍在运行中的 run 必须随首次响应返回，即使它不在最近一页范围内，避免页面错过当前运行状态。
- 同一轮内部按现有 `replayConversation` 的时间排序规则重放，不在分页层重新解释事件语义。

## 后端接口

现有会话详情接口增加分页参数：

```text
GET /api/conversations/{conversationId}?turnLimit=20
GET /api/conversations/{conversationId}?turnLimit=20&before=<cursor>
```

首次不带 `before` 时返回最近一页轮次。加载更早历史时传入上一页返回的 `oldestCursor`。

响应结构在现有字段基础上增加分页信息：

```json
{
  "conversation": {},
  "messages": [],
  "runs": [],
  "pageInfo": {
    "oldestCursor": "2026-06-19T01:23:45.000000Z|msg-xxx",
    "newestCursor": "2026-06-19T02:23:45.000000Z|msg-yyy",
    "hasMoreBefore": true,
    "turnLimit": 20
  }
}
```

`messages` 和 `runs` 只包含当前页轮次需要的数据，以及仍在运行中的 run 需要的数据。`runs[].events` 也只返回这些 run 的事件，不再返回整个会话的全部事件。

前端会在所有会话详情加载路径显式传入 `turnLimit`。实现时不为旧加载模型增加新的兼容别名或迁移逻辑；如果仍有内部调用需要全量历史，应改为明确的内部读取能力，不复用前端分页接口的默认路径。

## Store 能力

存储层需要新增面向分页的读取能力，而不是在 handler 里全量读取后切片。

建议新增：

```go
type ConversationTurnPage struct {
  Messages []domain.Message
  Runs []domain.Run
  PageInfo ConversationTurnPageInfo
}

type ConversationTurnPageInfo struct {
  OldestCursor string
  NewestCursor string
  HasMoreBefore bool
  TurnLimit int
}
```

SQLite 实现优先利用现有索引：

- `messages(conversation_id, created_at, id)`
- `events(run_id, created_at, id)`

轮次锚点可先从消息和 run 两侧合并生成。第一版应保持实现清晰，避免为了 SQL 一次性完成所有组合而引入难以维护的查询。只要避免读取完整 events，就能解决主要性能问题。

## 前端状态

前端把当前时间线视为一个有限窗口：

- 首次打开会话：请求最近 `20` 轮。
- 顶部加载历史：请求 `before=oldestCursor`，把返回内容重放后插入当前窗口顶部。
- 事件流：继续追加新事件和新消息。
- 窗口上限：默认最多保留 `60` 轮对应的可见时间线内容。

当窗口超过上限时：

- 如果用户接近底部，按整轮从顶部裁掉最早内容。
- 如果用户正在查看历史，不主动裁掉当前可见区域附近的内容。
- 裁剪后顶部显示“已隐藏更早记录，可继续向上加载”的入口。

`ChatTimeline` 需要暴露顶部加载状态：

- `hasMoreBefore`
- `loadingBefore`
- `onLoadBefore`
- `historyTrimmed`

滚到顶部时可以自动触发加载，也要保留明确的中文按钮，避免自动加载失败后用户没有操作入口。

## 事件流衔接

`openConversationEvents(conversationId, after)` 继续使用现有事件流机制。首次分页响应里的 `runs` 只包含当前页和运行中 run，因此 `after` 应基于这些 run 中已返回的事件数量计算。

需要额外注意：

- 运行中 run 返回后，后续 SSE 事件继续追加到当前窗口。
- 如果加载更早历史时拿到的 run 已经在窗口中存在，前端按 id 去重。
- 如果一个运行中 run 不属于当前最近页，也要显示在窗口底部附近，避免用户看不到当前任务状态。

## 错误处理

加载更早历史失败时，在聊天顶部显示可重试的中文提示，不使用页面角落横条。

接口错误返回给游戏内用户时仍遵守现有规则：不能直接展示 `Error:` 前缀、内部错误名、绝对路径或调试细节。

## 测试计划

后端测试：

- 最近页只返回最近 N 个轮次。
- `before` 能返回上一页，并正确设置 `hasMoreBefore`。
- 一个用户消息触发多个 run 时，同一轮不被拆散。
- 无 `userMessageId` 的 run 能作为独立轮次返回。
- 运行中 run 即使不在最近页内也会返回。

前端测试：

- 首次打开只请求最近一页。
- 向上加载历史后，新内容插入顶部且不重复。
- 新 SSE 事件能追加到底部。
- 超过窗口上限后按整轮裁剪顶部旧内容。
- 加载失败时显示可重试的中文顶部提示。

## 非目标

- 不改变 agent 运行时上下文读取策略。
- 不清理或压缩历史数据库记录。
- 不改变消息提醒、员工收件箱或长期记忆的存储模型。
- 不做旧接口字段迁移或旧数据结构兼容转换。
