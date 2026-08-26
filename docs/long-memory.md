# 长期记忆设计与运行流程

## 目标

长期记忆用于把已经结束且空闲的会话整理成可复用知识。它不替代上下文压缩，也不删除原始消息。

- 项目记忆按 `WorkspacePath` 隔离。
- 老板偏好跨项目召回，但只能来源于真人老板的直接表达。
- 默认关闭；首次开启时从现有最早消息开始整理，之后始终沿用每个会话员工流的提炼游标。
- 关闭后保留已有数据，同时停止提炼、召回和使用次数记账。
- 删除团队只删除团队和原始聊天，不修改已经生成的长期记忆，也不会在删除前强制提炼尚未整理的聊天。
- 公司管理页的“开始整理”会立即启动一个后台任务，跳过 6 小时空闲门槛和 Phase 2 失败退避；重复点击不会并发创建第二个主动任务。

## 文件和状态源

长期记忆目录位于 `<statePath>/memories/`：

```text
memories/
├── memory.db
├── MEMORY.md
├── memory_summary.md
├── raw_memories.md
├── rollout_summaries/
├── generations/
└── staging/
```

各层职责如下：

1. nocode `state.db/messages`：原始聊天证据；长期记忆不会改写或删除它。
2. `memory.db`：流水线状态源，保存提炼游标、Phase 1 rollout、任务、租约、当前 memory item、来源关系、使用次数和生效 generation。
3. `raw_memories.md`：当前 Phase 2 选择的多批 `raw_memory` 汇总，不是原始聊天。
4. `rollout_summaries/`：每个 Phase 1 批次的简短回顾和消息范围入口。
5. `MEMORY.md`：Phase 2 去重和解决冲突后的当前有效详细记忆。
6. `memory_summary.md`：全局小型导航。run 注入时会再次按当前项目过滤。
7. `staging/`：Phase 2 临时输出；完整生成后才 rename 为不可变 generation。

runtime 根据 `memory.db.active_generation` 读取完整一代。根目录三个 Markdown 是便于人工检查的镜像，不承担状态源职责。

## Phase 1：增量提炼

扫描器每 5 分钟运行一次。一个会话员工流需要同时满足：

- 公司长期记忆开关已开启；
- 没有 queued、running、waiting_permission 或 cancelling run；
- 存在上次提炼游标之后的新消息；尚无游标时从该员工流的最早消息开始；
- 最后一条新消息已经空闲 6 小时。

扫描器冻结本批次的 `from_message_id` 和 `through_message_id`，最多每轮尝试两个员工流。即使某个流返回 `no_memory` 或提炼失败，也会占用本轮尝试额度，避免单轮无界调用模型。提炼期间新到达的消息不会进入当前批次，下一轮从截止点之后继续。

用户主动点击“开始整理”时仍遵守活动 run 跳过、冻结截止点和每轮最多两个员工流的边界，但不要求消息已经空闲 6 小时；完成本批 Phase 1 后会立即尝试 Phase 2，即使上一轮仍处于失败退避期。

Phase 1 模型只返回：

```json
{
  "no_memory": false,
  "raw_memory": "详细 Markdown 提炼结果",
  "rollout_summary": "本批次简短回顾",
  "rollout_slug": "long-memory-design"
}
```

只有成功解析的结构化输出才写入 rollout。`no_memory=true` 会推进游标但不创建 rollout；模型失败不会推进游标。

每条消息都会携带真实来源类型。只有 `role=user` 且轮次来源为 `human` 的直接表达可以成为老板偏好候选。员工消息、assistant 总结和工具输出只能贡献项目事实，不能建立老板偏好。

## Phase 2：全量语义整理

成功新增 rollout 后，整理 Agent 获得：

```text
上一版全部 memory items
+ 当前保留的 Phase 1 raw_memory rollouts
```

整理 Agent 必须重新生成完整有效集合，执行：

- 语义去重；
- 用新证据补充旧记忆；
- 真实老板的最新明确纠正覆盖旧结论；
- 项目工作区隔离；
- 保留 active 和 superseded 两类 rollout 来源。

宿主验证模型输出后，确定性渲染 `MEMORY.md`。每条记忆在 `memory.db` 中都有多对多来源关系：

```text
memory_items
memory_item_sources(memory_item_id, rollout_id, relation)
```

`relation=active` 表示支撑当前结论；`relation=superseded` 表示已被当前结论覆盖的历史证据。Phase 2 不删除 `rollouts.raw_memory`。

文件先写入 `staging/<generation-id>`，再 rename 到 `generations/<generation-id>`。只有 `memory.db` 事务成功切换 `active_generation` 后，新一代才对 runtime 生效。失败时继续使用上一代。

## 召回和使用次数

run 开始时，Extension API 注入：

```text
全局老板偏好导航
+ 当前 WorkspacePath 的项目导航
```

系统工具包括：

- `memory_search`：搜索当前项目和老板偏好；
- `memory_read`：读取 memory item，或在来源项目中读取 rollout 的 `raw_memory`。

跨项目可以使用已经整理好的老板偏好，但不能跨项目读取来源 rollout 的详细 `raw_memory`，避免顺带暴露另一个项目的材料。

搜索和读取本身不增加使用次数。模型最终确实使用记忆时，在回答尾部生成内部标记：

```text
<!--longmemory-rollouts: rollout-a,rollout-b-->
```

流式过滤器和最终响应处理器都会隐藏该标记。处理器校验 rollout 确实是当前项目记忆或有效老板偏好的 active source 后，才执行 `usage_count + 1`。同一回答重复引用同一个 rollout 只计一次。

## 保留策略

- Phase 2 每次最多选择 256 个 rollout。
- 30 天内产生或使用过的 rollout 可以进入整理输入。
- 仍被当前 memory item 作为 active source 引用的 rollout 优先保留，即使已经超过 30 天。
- 第一版不物理删除原始消息和 `rollouts.raw_memory`；保留规则只决定 Phase 2 输入集合。

## 验证重点

- 空闲不足 6 小时或存在活动 run 时不得提炼。
- 关闭期间及重新开启前的消息不得回填。
- Phase 1 失败不推进游标；无输出推进游标且不写 rollout。
- Phase 2 失败不改变生效 generation。
- 老板偏好不能由没有真人输入的 rollout 支撑。
- 当前项目不能搜索或读取其他项目的详细记忆。
- 搜索和读取不增加 `usage_count`；只有最终有效引用增加。
- 进程重启后能够从 `memory.db` 和 active generation 恢复。
