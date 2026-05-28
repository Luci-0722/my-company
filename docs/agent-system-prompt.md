# Agent 系统提示词体系

## 概述

nocode 使用多层提示词组合机制，将系统提示词拆分为公共层和 Agent 专属层，最终在运行时动态拼装为完整的 system prompt。

## 提示词结构

```
最终 System Prompt = Agent.SystemPrompt + CommonPrompt + EnvSection + AGENTS.md
```

### 1. Agent 专属提示词

位置：`internal/resources/bundled_agents/<agent-id>.md`

每个 Agent 有一个 Markdown 文件，通过 YAML frontmatter 定义元数据，正文为系统提示词内容。

| Agent ID | 文件 | 角色 |
|----------|------|------|
| `main` | `main.md` | 默认对话 Agent，软件工程编码 |
| `explore` | `explore.md` | 代码库搜索/探索（只读） |
| `plan` | `plan.md` | 架构设计与实施规划（只读） |
| `general-purpose` | `general-purpose.md` | 通用问答 Agent |
| `verification` | `verification.md` | 验证/测试 Agent |

frontmatter 字段：
- `name` — 显示名称
- `description` — 子代理选择器中的描述
- `tools` — 该 Agent 可用的工具列表
- `skills` — 绑定的技能列表
- `mcp` — 绑定的 MCP 服务器
- `systemPrompt`（正文）— 系统提示词正文

### 2. 公共提示词

位置：`internal/resources/bundled_prompts/common-prompt.md`

所有 Agent 共享的行为规则，包括：

- **会话系统消息** — `<system message>` 前缀的消息是内部通知
- **团队规则** — 多 Agent 消息通信机制说明
- **Agent 发现规则** — 系统提示词只说明使用 `list_agent_types` 查询可邀请类型，不直接注入完整 Agent 配置列表
- **操作谨慎原则** — 高风险操作需向用户确认的指引

### 3. 自动生成的环境信息

在 `runtime/prompt.go` 的 `buildEnvironment` 函数中自动生成，包括：

- 当前工作目录
- 当前日期时间
- 操作系统和平台信息
- Claude 专有指令（如系统索引大小限制）

### 4. 工作区自定义指令

位置：`<workspace>/AGENTS.md`

如果工作区根目录存在 `AGENTS.md`，会自动追加到 system prompt 末尾。用于：
- 项目级开发规范
- 团队约定的编码风格
- 项目特有的架构约束

## 组合流程

```
runtime.buildAgentSystemPrompt()
  ├── 1. Agent.SystemPrompt（bundled_agents/<id>.md 正文）
  ├── 2. resources.CommonAgentPromptSections()（bundled_prompts/common-prompt.md）
  ├── 3. buildEnvironment()（自动生成）
  └── 4. AGENTS.md（如果存在）
```

每个部分用空行分隔，作为独立的"节"拼接。

## 如何修改

### 修改某个 Agent 的行为
编辑 `internal/resources/bundled_agents/<agent-id>.md` 的正文部分。

### 修改所有 Agent 共用的规则
编辑 `internal/resources/bundled_prompts/common-prompt.md`。

### 添加新的 Agent
1. 在 `internal/resources/bundled_agents/` 下创建 `<new-agent>.md`
2. 定义 frontmatter（name, description, tools, skills）
3. 正文写系统提示词
4. 在 `internal/resources/agents.go` 的 `LoadBundledAgentConfigs` 函数中，文件会自动通过 `embed.FS` 加载

### 热加载
Agent 配置在每次创建新会话时从磁盘读取。已运行的会话不受影响。重启应用后新配置生效。

## 设计原则

1. **公共规则下沉**：所有 Agent 都应遵守的规则放在 `common-prompt.md`，减少重复
2. **Agent 专属规则精准**：每个 Agent 的提示词只包含其特有的行为指令
3. **环境感知**：工作目录、时间、OS 等信息自动注入，无需手动维护
4. **可扩展**：工作区 `AGENTS.md` 让每个项目添加额外指引，不侵入核心代码
