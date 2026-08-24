# 员工思考强度（reasoningEffort）后端与运行时配置链路调查

> 调查日期：2026-08-24
> 范围：领域模型、存储、API DTO、agent config merge、运行时 LLM Request、供应商映射与模型能力元数据
> 结论性质：仅调查，不修改代码

---

## 1. 完整配置链路总览

```
┌─────────────────────────────────────────────────────────────────────────┐
│ 全局默认（Settings.Model）                                                │
│   DefaultReasoningEffort / DefaultModel  （internal/domain/settings.go） │
└──────────────┬──────────────────────────────────────────────────────────┘
               │ settings.Model.DefaultReasoningEffort
               ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ 岗位模板（AgentConfig）                                                   │
│   ModelName / ReasoningEffort        （internal/domain/settings.go:419）│
└──────────────┬──────────────────────────────────────────────────────────┘
               │ 招聘/入职时 RuntimeConfigFromAgentConfig 冻结
               ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ 员工运行配置（EmployeeRuntimeConfig）                                     │
│   ModelName / ReasoningEffort       （internal/domain/types.go:480）    │
│   Employee.RuntimeConfig（存储于 SQLite employees.value_json）           │
└──────────────┬──────────────────────────────────────────────────────────┘
               │ agentbuilder.Resolve → RuntimeConfig.AgentConfig()
               ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ 运行时 AgentState                                                        │
│   state.AgentConfig.{ModelName, ReasoningEffort}                        │
│   freezeRunModel → state.ModelName / state.ReasoningEffort（run 冻结）  │
└──────────────┬──────────────────────────────────────────────────────────┘
               │ r.modelName(state) / r.reasoningEffort(state)
               ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ llm.Request { Model, ReasoningEffort }    （internal/llm/client.go:20） │
└──────────────┬──────────────────────────────────────────────────────────┘
               │ configured.Client.Stream → Resolve(provider/model)
               ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ 供应商映射                                                               │
│   OpenAI 兼容（默认）：reasoning_effort JSON 字段（openai/client.go）     │
│   openaicodex：Reasoning { effort, summary }（openaicodex/client.go）    │
│   Anthropic 原生 thinking：无特殊映射                                    │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## 2. 领域模型字段落点

| 层级 | 结构体 | 字段 | 位置 |
|------|--------|------|------|
| 全局 | `Settings.Model` | `DefaultReasoningEffort` | internal/domain/settings.go:257 |
| 全局 | `Settings.Model` | `DefaultModel` | internal/domain/settings.go:256 |
| 岗位模板 | `AgentConfig` | `ModelName` | internal/domain/settings.go:419 |
| 岗位模板 | `AgentConfig` | `ReasoningEffort` | internal/domain/settings.go:420 |
| 员工运行配置 | `EmployeeRuntimeConfig` | `ModelName` | internal/domain/types.go:480 |
| 员工运行配置 | `EmployeeRuntimeConfig` | `ReasoningEffort` | internal/domain/types.go:481 |
| 员工档案（旧字段） | `Employee` | `ModelName` | internal/domain/types.go:558 |
| 会话 | `Conversation` | `ReasoningEffort` | internal/domain/types.go:377 |
| 运行时状态 | `AgentState` | `ModelName` / `ReasoningEffort` | internal/domain/types.go:950,954 |
| 运行时输入 | `runtime.RunInput` | `ReasoningEffort` | internal/runtime/runtime.go:59 |

**员工级字段落点结论**：员工思考强度保存在 `EmployeeRuntimeConfig.ReasoningEffort`（招聘时从岗位模板 `AgentConfig.ReasoningEffort` 冻结，见 `RuntimeConfigFromAgentConfig`，types.go:485-500）。`Employee.ModelName` 是历史字段，已通过 `internal/store/employee_runtime_migration.go` 迁移到 `RuntimeConfig.ModelName` 并清空。

---

## 3. 存储（SQLite）

- 员工：`employees` 表，`value_json` 存完整 `Employee` JSON（含 `RuntimeConfig`）。
- 全局设置：`settings` 表，`value_json` 存 `Settings`（含 `Model.DefaultReasoningEffort`）。
- 无独立 reasoningEffort 列；配置均随领域对象整体读写。

---

## 4. API DTO 与更新入口

| API | DTO | 字段 | 落点 |
|-----|-----|------|------|
| `PATCH /api/employees/{id}` | `updateEmployeeModelRequest` | `model_name` | `RuntimeConfig.ModelName`（handlers_employees.go:151） |
| 同上 | `updateEmployeeModelRequest` | **无 reasoningEffort** | ❌ 无员工级更新入口 |
| `PATCH /api/settings/model`（compat） | `compatSaveModelSettingsRequest` | `default_reasoning_effort` | `settings.Model.DefaultReasoningEffort` + `runtime.DefaultReasoningEffort`（handlers_settings.go:626,666） |
| `POST /api/v1/conversations/{id}/messages` | `createMessageRequest` | `reasoningEffort` | 会话轮次级（handlers_v1.go:156） |
| `POST /api/v1/runs` | `createRunRequest` | `reasoningEffort` | 会话轮次级（handlers_v1.go:175） |

**关键缺口**：`updateEmployeeModelRequest`（requests.go:76-85）只有 `model_name`，**没有 `reasoning_effort` 字段**。员工级思考强度目前只能通过岗位模板在招聘时冻结，无法在员工档案上独立更新。

`normalizeReasoningEffort`（handlers_settings.go:876）只接受 `low/medium/high`，其余返回空串（即"off/默认"）。

---

## 5. agent config merge（agentbuilder）

`internal/agentbuilder/builder.go:25` `Resolve`：
1. 从会话参与者找到 `participant.EmployeeID`
2. `store.GetEmployee` 读取员工
3. `employee.RuntimeConfig.AgentConfig(participant.ID, name, description)`（types.go:503）→ 返回含 `ModelName` + `ReasoningEffort` 的 `domain.AgentConfig`
4. 该配置作为 `AgentState.AgentConfig` 进入运行时

→ 员工级 modelName / reasoningEffort 通过此路径进入运行时，**merge 链已完整**。

---

## 6. 运行时传递（llm.Request）

`internal/runtime/runtime.go`：

- `Run`（:168）：`input.ReasoningEffort` → `SessionManager.GetAgent(agent.Options{ReasoningEffort})`
- `session.GetSession`（internal/session/session.go:48）：`opts.ReasoningEffort != ""` 时写入 `conversation.ReasoningEffort` 并持久化
- `RunAgent`（:238）：组装 `AgentState{AgentConfig: agentConfig, ...}` → `freezeRunModel`（:257）
- `freezeRunModel`（:1730）：`state.ModelName = initialModelName(...)`、`state.ReasoningEffort = initialReasoningEffort(...)`
- `initialReasoningEffort`（:1768）优先级：
  1. `state.AgentConfig.ReasoningEffort`（员工运行配置，最高优先）
  2. `state.Conversation.ReasoningEffort`（会话级，API 传入）
  3. `r.DefaultReasoningEffort`（runtime 字段）
  4. `snapshot.Settings.Model.DefaultReasoningEffort`（全局默认）
- `runModelTurnOnce`（:470）：`llm.Request{ Model: r.modelName(state), ReasoningEffort: r.reasoningEffort(state), ... }`

**结论**：运行时已天然支持"员工级覆盖 > 会话级 > 全局默认"的优先级。员工思考强度的字段落点 `AgentConfig.ReasoningEffort` 已参与最高优先级解析，无需改运行时。

---

## 7. 供应商映射现状

| 供应商路径 | 处理 | 位置 |
|------------|------|------|
| OpenAI 兼容（默认，含 Anthropic 兼容端点、dashscope、zhipu、deepseek） | `reasoning_effort` JSON 字段直接透传 | internal/llm/openai/client.go:115,299 |
| openaicodex（OAuth） | `Reasoning: {"effort": ..., "summary": "auto"}`；effort 为空或 `"off"` 时不附加 | internal/openaicodex/client.go:159-161 |
| Anthropic 原生（messages API 的 `thinking` 参数） | **无特殊映射** | — |

`configured.Client.Stream`（internal/llm/configured/client.go:37-67）：先 `Resolve` 解析 `provider/model`，除 openaicodex 外统一走 `openai.Client`（OpenAI 兼容协议）。Anthropic 原生端点也走此路径（`reasoning_effort` 由兼容层处理）。

---

## 8. 供应商/模型能力判断现状

- `internal/modelcatalog/` 仅提供：
  - `Option`（模型下拉项：id/displayName/providerName/modelID，fetch.go:13）
  - `LookupContextWindow`（上下文窗口，context_window.go）
- **没有 reasoningEffort 支持能力的模型元数据**（如 o1/o3 等推理模型才支持 `reasoning_effort`，普通模型应忽略/剥离）。
- `openai.Client.buildRequest` 无条件透传 `ReasoningEffort`，不按模型 ID 判断。
- 对不支持 `reasoning_effort` 的模型（如 gpt-4o、Claude 系列经 OpenAI 兼容端点），可能被供应商忽略或报错，当前无降级策略。

---

## 9. 结论与建议改动文件

### 现状结论

1. 全局 `reasoningEffort` 默认来源：`Settings.Model.DefaultReasoningEffort`（settings.go:257）→ 启动/保存时写入 `Runtime.DefaultReasoningEffort`。
2. 员工覆盖字段落点：`EmployeeRuntimeConfig.ReasoningEffort`（招聘时从岗位模板冻结）。
3. 运行时优先级已支持员工级覆盖，`llm.Request.ReasoningEffort` 传递链路完整。
4. 供应商侧：OpenAI 兼容直接透传；openaicodex 有 special mapping；Anthropic 原生无 thinking 映射。
5. 模型能力判断：**缺失**，无按模型过滤/降级逻辑。

### 如需支持"员工独立配置思考强度"，建议改动

| 优先级 | 文件 | 改动 |
|--------|------|------|
| 高 | `internal/api/requests.go` | `updateEmployeeModelRequest` 增加 `ReasoningEffort *string` 字段 |
| 高 | `internal/api/handlers_employees.go` | `handleUpdateEmployeeModel` 中处理该字段，`normalizeReasoningEffort` 校验后写入 `employee.RuntimeConfig.ReasoningEffort` |
| 中 | `internal/llm/`（openai/client.go 或新增能力判断） | 按模型 ID/供应商判断是否支持 reasoning_effort，不支持的剥离或降级 |
| 中 | `internal/modelcatalog/` | 增加模型能力元数据（如 `SupportsReasoningEffort`），供 llm 层查询 |
| 低 | `internal/llm/` | 如需 Anthropic 原生，补充 `thinking` 参数映射 |
| 前端 | 员工管理面板 | 增加 reasoningEffort 编辑入口（不在本次后端范围） |

不需要改：`internal/domain/types.go`（字段已存在）、`internal/agentbuilder/builder.go`（merge 已完整）、`internal/runtime/runtime.go`（优先级已正确）、存储层（对象整体持久化）。

---

## 10. 验证路径（运行时优先级实测建议）

1. 全局默认 low → 员工无配置 → run 请求 `reasoning_effort=low`。
2. 员工 RuntimeConfig.ReasoningEffort=high → run 请求 `reasoning_effort=high`（覆盖全局）。
3. API 传 `reasoning_effort=medium` → 会话级生效，但员工 high 仍覆盖（AgentConfig 优先级更高）。
