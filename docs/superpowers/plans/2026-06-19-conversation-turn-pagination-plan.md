# Conversation Turn Pagination Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 会话详情默认只加载最近一页完整轮次，并支持向上加载更早轮次和前端窗口裁剪。

**Architecture:** 后端新增按轮次分页的 store 查询能力，接口按 `turnLimit` 和 `before` 返回当前页 `messages`、相关 `runs/events` 与 `pageInfo`。前端显式请求最近页，历史页重放后插入顶部，实时 SSE 继续追加到底部，并在窗口过大时按顶部旧内容裁剪。

**Tech Stack:** Go store/API、SQLite、React + TypeScript、现有 `replayConversation` 和 `ChatTimeline`。

---

### Task 1: 后端轮次分页模型和 Store 测试

**Files:**
- Modify: `internal/store/store.go`
- Modify: `internal/store/memory.go`
- Modify: `internal/store/jsonfile.go`
- Modify: `internal/store/sqlite.go`
- Test: `internal/store/sqlite_test.go`
- Test: `internal/store/memory_test.go`

- [ ] **Step 1: 写失败测试**
  - 在 SQLite store 测试里构造 3 个用户消息、多个 run/events、一个无 `userMessageId` 的 run、一个运行中的旧 run。
  - 断言 `ListConversationTurnPage(ctx, conversationID, {Limit: 2})` 只返回最近 2 个轮次相关数据，并附带运行中旧 run。
  - 断言 `Before` 游标能取上一页。
  - Run: `go test ./internal/store -run 'TestSQLiteStoreListConversationTurnPage|TestMemoryStoreListConversationTurnPage'`
  - Expected: FAIL，提示方法或类型不存在。

- [ ] **Step 2: 实现最小 Store 能力**
  - 在 store 接口加入 `ListConversationTurnPage`、`ConversationTurnPageOptions`、`ConversationTurnPage`、`ConversationTurnPageInfo`。
  - Memory/JSONFile 先用内存数据组装轮次，保持测试可覆盖语义。
  - SQLite 第一版可以读取该会话 messages/runs 元数据组装轮次，但只读取被选中 run 的 events，避免全量 events。

- [ ] **Step 3: 跑 Store 测试并提交**
  - Run: `go test ./internal/store -run 'TestSQLiteStoreListConversationTurnPage|TestMemoryStoreListConversationTurnPage'`
  - Expected: PASS。
  - Commit: `feat: add conversation turn page store`

### Task 2: 会话详情接口分页响应

**Files:**
- Modify: `internal/api/handlers_compat_conversations.go`
- Modify: `internal/api/handlers_v1.go`
- Modify: `internal/api/payloads.go`
- Test: `internal/api/server_test.go`

- [ ] **Step 1: 写失败测试**
  - 增加 `GET /api/conversations/{id}?turnLimit=2` 测试，断言响应有 `pageInfo`，且 `runs[].events` 只属于当前页和运行中 run。
  - 增加 `before` 测试，断言能返回更早页。
  - Run: `go test ./internal/api -run TestCompatGetConversationTurnPage`
  - Expected: FAIL，接口还不会返回分页响应。

- [ ] **Step 2: 接线 handler**
  - 解析 `turnLimit` 和 `before`。
  - 有 `turnLimit` 时使用 `ListConversationTurnPage`。
  - 响应继续输出现有 `conversation/messages/runs` 字段，并增加 `pageInfo`。

- [ ] **Step 3: 跑 API 测试并提交**
  - Run: `go test ./internal/api -run TestCompatGetConversationTurnPage`
  - Expected: PASS。
  - Commit: `feat: page conversation detail by turns`

### Task 3: 前端 API 类型和重放窗口

**Files:**
- Modify: `web/src/types/events.ts`
- Modify: `web/src/api/client.ts`
- Modify: `web/src/App.tsx`
- Test: `web/src/App.messageQueue.interaction.test.ts` 或新增 `web/src/App.conversationPagination.interaction.test.ts`

- [ ] **Step 1: 写失败测试**
  - 测试 `loadConversation(conversationId)` 请求包含 `turnLimit=20`。
  - 测试历史页插入时按 id 去重，并保留当前已有新消息。
  - Run: `npm --prefix web run test -- App.conversationPagination.interaction.test.ts`
  - Expected: FAIL，类型或函数不存在。

- [ ] **Step 2: 实现前端分页状态**
  - `loadConversation` 接收 `{ turnLimit, before }`。
  - App 主聊天和外部员工聊天首次加载都传 `turnLimit=20`。
  - 保存 `pageInfo`、`loadingBefore`、`loadBeforeError`。
  - 新增历史页加载函数：调用接口，重放历史页，与现有 items 合并去重。

- [ ] **Step 3: 跑前端分页测试并提交**
  - Run: `npm --prefix web run test -- App.conversationPagination.interaction.test.ts`
  - Expected: PASS。
  - Commit: `feat: load conversation history by page`

### Task 4: ChatTimeline 顶部加载和窗口裁剪

**Files:**
- Modify: `web/src/components/ChatTimeline.tsx`
- Modify: `web/src/styles/responsive.css` 或现有 timeline 样式文件
- Modify: `web/src/App.tsx`
- Test: `web/src/components/ChatTimeline.interaction.test.tsx` 或现有组件测试

- [ ] **Step 1: 写失败测试**
  - 断言有更早历史时顶部显示中文加载入口。
  - 断言加载失败时显示中文重试提示。
  - 断言窗口超过上限后顶部旧内容会被裁剪。
  - Run: `npm --prefix web run test -- ChatTimeline`
  - Expected: FAIL。

- [ ] **Step 2: 实现 UI 和裁剪**
  - `ChatTimeline` 增加 `hasMoreBefore`、`loadingBefore`、`loadBeforeError`、`historyTrimmed`、`onLoadBefore`。
  - 滚到顶部自动触发加载，同时保留按钮。
  - App 在靠近底部且窗口超过上限时裁剪顶部旧内容。

- [ ] **Step 3: 跑前端测试并提交**
  - Run: `npm --prefix web run test -- ChatTimeline`
  - Expected: PASS。
  - Commit: `feat: trim long conversation timelines`

### Task 5: 集成验证

**Files:**
- Modify only if verification exposes gaps.

- [ ] **Step 1: 后端测试**
  - Run: `go test ./internal/store ./internal/api`
  - Expected: PASS。

- [ ] **Step 2: 前端构建**
  - Run: `npm --prefix web run build`
  - Expected: PASS。

- [ ] **Step 3: 最终提交或修复**
  - 如有修复，按独立问题提交。
