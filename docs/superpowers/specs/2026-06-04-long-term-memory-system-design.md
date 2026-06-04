# 长期记忆系统设计待办

## 背景

长期记忆系统要从“简单保存摘要”升级为“可追溯、可回忆、可治理的个人记忆图”。每个员工都有自己的记忆管理员 Agent，负责把压缩出的旧上下文整理成 Markdown 记忆书，并在后续 recall、run 结束评价和前端可视化中持续维护这本书。

本设计先固定方向和待办，后续再拆实施计划。

## 设计原则

- 这是员工个人记忆，不做跨会话共享。
- Memory Agent 的作用域固定为当前员工，不让它选择 `agent_id`。
- 记忆不是普通文件夹笔记，而是 Markdown 记忆图。
- 原始消息是核心证据源，所有沉淀事实都必须能追溯到 raw message。
- recall 是只读回忆，整理和修正由 Memory Agent 的整理阶段或评价阶段完成。
- 第一版已经具备 Markdown 图、raw 证据、BM25+embedding 混合召回和非物理遗忘治理，继续把证据链和可视化打稳。

## 原始消息证据

### 待办

- [x] 把 raw 原始消息查询工具改为按当前员工域内的 `message_ids` 批量精确读取。
- [x] 移除 Memory Agent 工具参数里的 `agent_id`、`limit` 和搜索能力。
- [x] 工具接口第一版固定为：

```json
{
  "message_ids": ["msg_xxx", "msg_yyy"]
}
```

- [x] 返回结果包含每条原始消息的 `message_id`、`conversation_id`、`agent_id`、`role`、`created_at` 和正文。
- [x] 如果是 tool result，返回 `tool_name`、`tool_call_id` 和 tool result 内容。
- [x] 如果是 assistant 消息，保留 assistant 文本和其携带的 tool calls；tool call 参数不单独拆 evidence id。

## Memory Agent 输入

### 待办

- [x] 传给 Memory Agent 的旧上下文消息必须渲染 `message_id`。
- [x] `user`、`assistant`、`tool` 都作为 raw evidence。
- [x] Memory Agent 输入中的每条消息使用稳定格式：

```text
- message_id=msg_aaa
  role=user
  created_at=2026-06-04T10:00:00Z
  text="用户说长期记忆一定要有图的感觉。"

- message_id=msg_bbb
  role=tool
  tool_name=read
  tool_call_id=call_123
  created_at=2026-06-04T10:01:00Z
  text="工具读取了 memory/current.md 的内容。"
```

- [x] Memory Agent 写 Markdown 证据时统一使用：

```md
[[raw:msg_xxx]]
```

## Markdown 记忆图

### 目录结构

第一版目录结构：

```text
memory/
  index.md
  current.md

  topics/
    people.md
    work.md
    preferences.md
    communication.md
    relationships.md
    project-rules.md
    memory-architecture.md

  episodes/
    2026-06-04-memory-system-design.md

  facts/
    user-preferences.md
    project-rules.md
    collaboration-rules.md
    memory-current-head.md

  skills/
    chinese-comments-and-docs.md
    frontend-qa-workflow.md
    memory-graph-maintenance.md

  history/
    2026-06.md

  archive/
    dormant.md
    superseded.md
```

### 节点职责

- `index.md`：图入口，只做导航和上层索引。
- `current.md`：当前头脑，短、实时，会进入主 Agent 的 `<memory>`。
- `topics/`：主题或范围节点，例如偏好、工作、关系、项目规则。
- `episodes/`：事件节点，记录曾经发生过的一段事情。
- `facts/`：沉淀事实节点，必须有 raw 证据。
- `skills/`：从事实和事件中沉淀出的可复用做法。
- `history/`：Memory Agent 整理、recall 和评价过程的时间线。
- `archive/`：低频、过期、取代或休眠节点的索引，不做物理删除。

### 图规则

- [x] 每个页面必须至少有一个上层链接，避免孤岛。
- [x] fact 必须有 `[[raw:msg_xxx]]` 证据。
- [x] skill 必须链接来源 fact 或 episode，不能凭空生成。
- [ ] 冲突不直接删除，写 `## 冲突` 或 `## 取代`。
- [x] 过期不直接删除，先进入 `archive/` 索引。
- [x] 页面之间用 `[[path/to/page.md]]` 建立图边。
- [x] 原始消息用 `[[raw:msg_xxx]]` 建立证据边。

### 标准关系小标题

```md
## 关联主题
## 相关事件
## 沉淀事实
## 可复用技能
## 证据
## 冲突
## 取代
## 归档
```

## current.md

`current.md` 是压缩后的当前头脑，不是普通摘要。

### 待办

- [x] `current.md` 保留当前任务状态。
- [x] `current.md` 保留已确定事项。
- [x] `current.md` 保留待确认事项。
- [x] `current.md` 保留短期工作痕迹，例如刚看过的文件、刚讨论过的方案、刚发现的风险。
- [x] `current.md` 保留可回忆链接，例如 topic、episode、fact、skill。
- [x] 压缩后注入主 Agent 的 `<memory>` 主要来自 Memory Agent 返回的当前头脑，不是整本长期记忆。

### 推荐格式

```md
# 当前头脑

## 当前任务

## 已确定

## 待确认

## 短期工作痕迹

## 回忆线索
- [[topics/memory-architecture.md]]
- [[episodes/2026-06-04-memory-system-design.md]]
- [[facts/memory-current-head.md]]
```

## recall 工具

### 第一版接口

```json
{
  "query": "用户对长期记忆系统的设计偏好是什么？"
}
```

### 待办

- [x] `recall` 工具第一版只接受 `query`。
- [x] 不暴露 `depth`、`include_raw`、`limit`。
- [x] `recall` 调用只读 Memory Agent 回忆任务。
- [x] Memory Agent 内部决定如何 `read`、`grep`、`search_memory`、`read_raw_messages`。
- [x] recall 不修改记忆书。
- [x] recall 返回固定 Markdown 结构。

### 返回格式

```md
## 回忆结果

## 相关节点
- [[topics/memory-architecture.md]]
- [[episodes/2026-06-04-memory-system-design.md]]
- [[facts/memory-current-head.md]]
- [[skills/memory-graph-maintenance.md]]

## 证据
- [[raw:msg_xxx]] 摘要

## 不确定
```

## Recall Impact Review

run 结束后，Memory Agent 需要评价本次 recall 对 run 的影响，形成记忆治理闭环。

### 待办

- [x] run 结束后新增 Recall Impact Review。
- [x] Memory Agent 读取本次 recall 记录、run 结果和相关记忆节点。
- [x] Memory Agent 评价本次 recall 取出的记忆对 run 的影响。
- [x] 评价结果写入 `memory/history/`。
- [x] 第一版不物理删除记忆，只更新状态、补链接、标记冲突或取代、移动 archive 索引。
- [x] 多次反馈后再进入遗忘、降权或 skill 沉淀。

### 评价类型

- `positive`：对当前 run 有正向帮助。
- `neutral`：被 recall，但对当前 run 没明显帮助。
- `stale`：记忆过期，当前事实已经变化。
- `misleading`：记忆误导 Agent，导致错误判断或绕路。
- `conflicted`：记忆和新证据冲突。
- `overbroad`：记忆太泛，频繁召回但价值低。
- `missing_context`：记忆本身没错，但缺少上下文或链接。

## skill 节点

技能是从记忆中沉淀出的可复用做法，不等同于事实。

### 待办

- [x] 增加 `memory/skills/` 节点类型。
- [x] skill 必须来自 fact 或 episode。
- [x] skill 必须可执行，不能写空泛评价。
- [ ] skill 可以被更新，不重复复制。
- [x] 如果某个 skill 稳定且高频，标记为 `candidate_for_skill_creator`。
- [x] 后续再让 Memory Agent 或独立 Skill Agent 通过 skill creator 转成真正可调用的 Codex skill 草稿。

## history 记录

记忆历程需要由 Memory Agent 自己写入，不由前端临时推断。

### 待办

- [x] 每次 Memory Agent 整理后写一条 history。
- [x] 每次 recall 后写一条 history。
- [x] 每次 Recall Impact Review 后写一条 history。
- [x] 第一版按月写入，例如 `memory/history/2026-06.md`。
- [ ] 如果后续量大，再按天拆分，例如 `memory/history/2026-06-04.md`。

### history 内容

- 时间。
- 类型：整理、recall、impact review。
- 关联 run id。
- 读取了哪些记忆页。
- 修改了哪些记忆页。
- 关联哪些 raw 证据。
- 输出给主 Agent 的 current mind。
- Memory Agent 本次做了什么。
- 不确定事项或失败原因。

## 前端可视化管理

### 统一公司成员页面

- [ ] 前端统一为公司成员详情页。
- [x] 左侧固定公司成员列表。
- [ ] 右侧用页签承载基本信息、聊天、记忆。
- [ ] `公司通讯` 入口默认打开聊天页签。
- [ ] `员工管理` 入口默认打开基本信息页签。
- [ ] 底层复用同一个公司成员详情组件。

### 基本信息页签

- [x] 展示姓名、工号、岗位、Role、团队、状态。
- [x] 模型配置放在基本信息里。
- [x] 开除或停用放在基本信息里，但弱化为低频危险操作。

### 聊天页签

- [ ] 复用公司通讯录里选中成员后的聊天视图。
- [ ] 展示消息历史和输入框。
- [ ] 支持给当前成员发送消息。

### 记忆页签

- [x] 记忆页采用单一时间线展示 Memory Agent 整理、recall 调用和 Recall Impact Review。
- [x] 全部记忆展示左侧文件列表、右侧 Markdown 只读内容。
- [x] 第一版只读，不在前端编辑 Markdown。
- [x] 空目录时明确显示“记忆目录尚未生成文件”。
- [x] 后续可把 `[[raw:msg_xxx]]` 渲染为可点击证据链接。
- [x] 后续可把 `[[path/to/page.md]]` 渲染为记忆图跳转。

## 后续增强

- [x] 原始消息混合搜索。
- [x] embedding 检索。
- [x] evidence 前端展开。
- [x] Markdown 记忆图谱可视化。
- [x] skill creator 转化能力。
- [x] 遗忘曲线、降权和自动归档策略。

## 非目标

- 第一版不做跨员工或跨会话记忆共享。
- 第一版不做 raw archive 全文搜索。
- 第一版不物理删除记忆。
- 第一版不让前端编辑记忆文件。
- 第一版不把 skill 直接发布成 Codex skill。
