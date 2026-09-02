# OpenAI Codex Persistent mode（/goal）技术调研报告

- 日期：2026-08-28
- 作者：叶鑫（开发团队负责人）
- 目的：供路总评审，暂不进入实现
- 范围：Codex Persistent mode 核心机制、对我们 nocode runtime 的借鉴点、分阶段落地方案

## 1. 结论摘要

OpenAI Codex 在 rust-v0.128.0 起引入 /goal（Persistent mode）：
**把一个长期目标持久化到 thread，由 runtime 在空闲时自动 continuation 续跑，直到目标完成或预算耗尽**。核心不是"更聪明的模型"，而是一套**持久化状态机 + 空闲唤醒调度 + 预算治理**的工程机制。

我们 nocode runtime 已经有 `conversation_turns → runs → agent_inbox` 的持久化轮次驱动和跨进程恢复能力，**底层比 Codex 的 SQLite 方案更完整**；缺的是"目标层"抽象（目标生命周期、预算记账、空闲自动续跑、用户可见的目标控制面）。

建议分四阶段落地，总优先级：**目标持久化（P0）→ 空闲续跑调度（P0）→ 预算治理（P1）→ TUI/用户控制面（P1）**。其中 P0 两阶段可以直接借鉴 Codex 设计并在我们现有 inbox/run 机制上改造，预计不需要大改存储层。

## 2. Codex Persistent mode /goal 机制（已核实）

### 2.1 版本与来源

| 项 | 内容 | 证据 |
|---|---|---|
| 引入版本 | rust-v0.128.0 | release tag：`https://github.com/openai/codex/releases/tag/rust-v0.128.0` |
| 核心源码 | `codex-rs/core/src/goals.rs` | raw：`https://raw.githubusercontent.com/openai/codex/rust-v0.128.0/codex-rs/core/src/goals.rs` |
| 状态存储 | `codex-rs/state/src/goals.rs`（`ThreadGoalRow`） | state runtime 模块列表见 `codex-rs/state/src/runtime.rs` |
| 官方文档 | cookbook：`using_goals_in_codex.md` | `https://developers.openai.com/cookbook/examples/codex/using_goals_in_codex.md` |
| 已知缺陷 | compaction 后 goal prompt 丢失 | issue `https://github.com/openai/codex/issues/19910` |

### 2.2 数据模型

`thread_goals` 表（ThreadGoalRow）关键字段：

- `thread_id`、`goal_id`：目标归属（一个 thread 可多 goal，goal 独立 id）
- `objective`：目标描述文本
- `status`：`active / paused / blocked / usage_limited / budget_limited / complete`
- `token_budget`、`tokens_used`：token 预算与已用量
- `time_used_seconds`：时间预算用量（`datetime_to_epoch_seconds` 换算）
- `created_at_ms`、`updated_at_ms`：时间戳

要点：**记账字段（tokens/time）由系统统计，不由模型自报**。

### 2.3 五层实现结构

1. **持久化基础**：state SQLite（`state_<version>.sqlite`，WAL + incremental auto_vacuum，migrator 支持"容忍更新版本库"）。日志与状态分两个库减少锁竞争。
2. **app-server API**：goal 增查改接口。
3. **model tools**：goal create/get/update（模型可调用 update 标记 complete）。
4. **核心 runtime**：goal 状态机与 continuation 调度。
5. **TUI 控制**：`/goal` 命令 → create/pause/resume/clear。

### 2.4 Runtime continuation 机制（核心借鉴点）

源码要点（`goals.rs` 中 `maybe_continue_goal_if_idle_runtime()`）：

- **仅在无活动 turn 时触发**：有空闲时检查 active goal，决定是否发起新一轮 continuation。
- **中断暂停**：用户打断时 active goal 被暂停；thread resume 时自动复活。
- **continuation 抑制**：若上一轮 continuation 没有产生工具调用（模型空转），抑制继续，避免死循环烧 token。
- **模板注入**：budget_limit / continuation 相关说明注入模型上下文，让模型感知剩余预算。

## 3. nocode runtime 现状（内部核实）

### 3.1 轮次驱动链

- `conversation_turns`（queued/claimed/...）→ `runs` → `AgentInbox` 消息。
- gateway 的 `deliverToAgentWithOptions` 创建 turn，`startNextTurnLocked` 原子领取并启动 run（internal/gateway/gateway.go）。
- run 完成后 `defer WakeNextTurn` 链式唤醒下一个排队轮次（gateway.go:1115）。
- `AgentInbox` 提供三类模式：`queued`（普通排队）、`steer`（重点打断）、`silent`（只入箱下次带）；领取（Claim）/确认（Ack）/释放（Release）三态原子操作，带 ClaimID 和过期重领（internal/store/sqlite.go:1383-1561）。
- 员工消息/群消息/定时任务统一走 inbox，`WakeAgentInbox` 触发运行时 drain（internal/gateway/gateway.go:820、898）。

### 3.2 持久化与恢复

- SQLite 存储：messages/turns/runs/agent_inbox/mailbox/compactions 等表；`agent_context_compactions` 持久化压缩结果。
- run 状态机 `RunQueued / RunCompleted / RunCancelled / RunFailed`，`finishFallbackRun` 兜底失败标记（gateway.go:1121）。
- 已存在 `docs/go-runtime-architecture.md`、`docs/superpowers/specs/2026-06-15-persistent-agent-inbox-design.md` 等架构文档，说明运行/持久化设计已有沉淀。

### 3.3 现状能力对照

| 能力 | nocode 现状 |
|---|---|
| 轮次持久化 | 有（turns/runs 落库，可跨进程恢复） |
| 异步唤醒 | 有（inbox 消息驱动，silent/steer/queued） |
| 定时触发 | 有（reminder 入 inbox） |
| 目标抽象 | 无（只有"单轮次"，无跨轮长期 objective） |
| 空闲自动续跑 | 无（必须有新消息/定时才醒） |
| 预算记账 | 无（无 token/time 预算上限） |
| 用户控制面 | 无（无 /goal 式目标管理） |

## 4. 差距对比与借鉴点

### 4.1 能直接借鉴（高价值）

1. **目标持久化状态机**（thread_goals 表 + active/paused/complete 状态）：我们只需新增一张 `agent_goals` 表（conversation+agent 维度，贴合我们多 Agent 一会话的模型），复用现有 SQLite。
2. **空闲续跑调度**（maybe_continue_goal_if_idle_runtime）：我们已有 `WakeNextTurn` / `WakeAgentInbox` 的空闲检测点，只需加"无 turn 时检查 active goal 是否该续跑"。
3. **无工具调用抑制**：直接抄语义——continuation 空转则暂停，防死循环。
4. **中断暂停 + 恢复复活**：我们已有 turn 取消机制，语义一致，扩展即可。

### 4.2 需要改造（不能照搬）

1. **多 Agent 模型**：Codex 是"一个 thread 一个目标"；我们是"一个 conversation 多 Agent（老板/员工/群成员）"，目标必须绑定 `conversation_id + agent_id`，唤醒也只唤醒目标 Agent。
2. **记账口径**：Codex 用本地 SQLite 记录 token/time；我们走 API 网关（deepseek 等），需要在 gateway 层统一记账，不能只靠模型。
3. **steer 优先级交互**：我们的 steer/silent 与 goal continuation 需要定优先级——steer 打断应暂停 continuation，silent 不打断。
4. **compaction 缺陷规避**：Codex issue #19910 证明 goal prompt 会在 compaction 丢失；我们已有 `agent_context_compactions`，新目标层必须纳入压缩保留策略，避免重蹈。

## 5. 落地方案建议（分阶段）

### 阶段一（P0）：目标持久化与模型工具
- 新增 `agent_goals` 表：`id, conversation_id, agent_id, objective, status(active/paused/blocked/complete), token_budget, tokens_used, time_used_seconds, created_at, updated_at`。
- store 层增 create/get/update/list 接口（对照 Codex ThreadGoalRow）。
- runtime 注入 goal create/update 工具，模型可标记 complete。
- 验收：一个员工可通过工具创建目标，重启进程后目标仍可读。

### 阶段二（P0）：空闲自动续跑
- 在 `WakeNextTurn`/`WakeAgentInbox` 空闲分支增加 goal 检查：无排队 turn 且存在 active goal 且未超预算 → 构造 continuation turn（标记 `source=goal_continuation`，ContextOnly）→ 走现有 startNextTurn 链。
- 无工具调用的 continuation 抑制（复用 run 输出审计）。
- steer/打断 → 暂停 goal；恢复时复活。
- 验收：过夜任务示例——"每晚整理待办并汇报"能自主多轮续跑直到 complete。

### 阶段三（P1）：预算治理
- token/time 记账放 gateway（调用 provider 前后统计），预算超限 → `budget_limited` 状态 + 用户通知。
- 提供默认预算与按目标覆盖。

### 阶段四（P1）：用户/前端控制面
- 后端 API：goal list/create/pause/resume/clear。
- 前端/CLI：类似 /goal 的目标管理面板（弹窗展示，遵循现有 UI 规范）。
- 老板（用户）可见目标进度、预算、续跑历史。

### 优先级建议

| 阶段 | 优先级 | 理由 |
|---|---|---|
| 目标持久化 | P0 | 一切的地基，改动小 |
| 空闲续跑 | P0 | 过夜/长时任务的直接价值 |
| 预算治理 | P1 | 无预算有烧钱风险，但可先默认保守预算 |
| 控制面 | P1 | 价值高但依赖前三者 |

## 6. 风险

1. **续跑失控**：无工具调用抑制 + 预算上限双保险必须有，否则夜间空转烧 token。
2. **compaction 丢目标**：目标文本必须纳入压缩保留策略（Codex 已踩坑）。
3. **多 Agent 唤醒竞争**：conversation 内多员工并发 goal，需要 per-agent 续跑互斥（现有 deliveryReservationMu 可扩展）。
4. **模型不可靠记账**：tokens 统计必须系统侧，不能信模型自报。
5. **行为变化**：用户无感知的自动续跑可能产生意外输出，默认只对显式创建的目标生效，不改变现有消息驱动语义。

## 7. 证据清单

- https://github.com/openai/codex/releases/tag/rust-v0.128.0
- https://raw.githubusercontent.com/openai/codex/rust-v0.128.0/codex-rs/core/src/goals.rs
- https://raw.githubusercontent.com/openai/codex/rust-v0.128.0/codex-rs/state/src/runtime.rs
- https://developers.openai.com/cookbook/examples/codex/using_goals_in_codex.md
- https://github.com/openai/codex/issues/19910
- 内部：internal/gateway/gateway.go（deliverToAgentWithOptions / startNextTurnLocked / WakeNextTurn / WakeAgentInbox / finishFallbackRun）
- 内部：internal/store/sqlite.go（agent_inbox_messages 表与 claim 机制）
- 内部：internal/domain/types.go（AgentInboxMessage / AgentInboxBatch）
