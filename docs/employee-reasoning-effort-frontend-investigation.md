# 员工编辑思考强度前端交互与能力判断调查报告

> 版本：1.0
> 类型：只读调查（未修改任何代码）
> 任务：调查员工编辑页面模型配置 UI、数据来源与 reasoningEffort 复用方案

---

## 1. 员工编辑界面模型选择数据来源

### 1.1 模型列表

| 项 | 来源 | 位置 |
|----|------|------|
| 可用模型列表 | `listAllModelOptions()` → `modelOptions: string[]` | `web/src/api/client.ts:1025` |
| 模型列表加载 | `loadModelSettings().then(...)` 或 `listAllModelOptions()` | `EmployeeManagementPanel.tsx:396` |
| 员工当前模型 | `selectedEmployee.modelName`（Employee 类型） | `web/src/types/events.ts:231` |
| 公司默认模型 | `loadModelSettings()` → `settings.defaultModel` | `EmployeeManagementPanel.tsx:401-404` |

关键代码（`EmployeeManagementPanel.tsx:395-404`）：
```ts
setModelOptions([...new Set((items || []).map(employeeModelOptionValue).filter(Boolean))]);
loadModelSettings().then((settings) => setCompanyDefaultModel(settings.defaultModel || ''));
```

### 1.2 模型选项映射

- `employeeModelOptionValue`（`EmployeeManagementPanel.helpers.ts`）：把模型条目转成字符串选项。
- 默认项文案：`employeeDefaultModelLabel(companyDefaultModel)`（`EmployeeManagementPanel.helpers.ts:189-192`）：
  - 无默认模型：`使用公司默认模型`
  - 有默认模型：`公司默认：<model>`

---

## 2. 表单状态

| 状态 | 类型/初值 | 位置 |
|------|-----------|------|
| `modelDraft` | `useState<string>`，初值 `selectedEmployee?.modelName \|\| ''` | `EmployeeManagementPanel.tsx:221`（声明）、`:482`（同步） |
| `modelMenuOpen` | 布尔，控制下拉开合 | `:483` |
| `modelMenuStyle` | CSS 定位样式（createPortal 浮层） | `:486-522` |
| `companyDefaultModel` | 公司默认模型 | `:404` |
| `busyEmployeeId` | 保存中员工 ID（按钮 loading） | `:722` |

- 选中员工切换时 `modelDraft` 自动同步为 `modelName || ''`（`useEffect` 依赖 `selectedEmployee?.id, selectedEmployee?.modelName`）。
- 模型菜单：`createPortal` 到 `document.body`，用 `modelMenuLayout` 计算浮层位置，主题变量随 trigger 继承。

---

## 3. 保存 API

| 项 | 内容 |
|----|------|
| 前端调用 | `updateEmployeeModel(employeeId, modelName)` |
| HTTP | `PATCH /api/employees/{id}`，body `{ model_name: modelName }` |
| 前端定义 | `web/src/api/client.ts:326-332` |
| 后端处理 | `handleUpdateEmployee`：`employee.RuntimeConfig.ModelName = strings.TrimSpace(*req.ModelName)`（`internal/api/handlers_employees.go:146-152`） |
| 保存按钮 | `saveEmployeeModel(selectedEmployee, modelDraft)`（`:721-732`） |
| 按钮禁用条件 | `busyEmployeeId === selectedEmployee.id \|\| modelDraft === (selectedEmployee.modelName \|\| '')`（`:1692`） |

**关键发现**：后端 `handleUpdateEmployee` 目前**只支持 `model_name` 字段**，不支持 `reasoning_effort`。若要做员工级思考强度，需要后端扩展该 PATCH handler。

---

## 4. 模型/供应商能力数据可用性

### 4.1 已有能力数据

| 数据 | 位置 | 说明 |
|------|------|------|
| `AGENT_REASONING_OPTIONS` | `web/src/components/settings/settingsHelpers.ts:12-17` | `''`默认 / `'low'`低 / `'medium'`中 / `'high'`高 |
| 全局 `defaultReasoningEffort` | `SettingsPanel.tsx:167`（state）、`:3168-3175`（select UI） | 全局默认思考强度，经 `saveModelSettings` 保存（`:1415`） |
| `ModelSettings.defaultReasoningEffort` | `web/src/types/events.ts:529` | 模型设置类型已包含该字段 |
| Agent 配置 `AgentConfig.reasoningEffort` | `web/src/types/events.ts:185` | 岗位级 Agent 已支持 |
| Agent 配置 UI | `SettingsPanel.tsx:4691-4693` | `AGENT_REASONING_OPTIONS` 渲染下拉 |

### 4.2 员工级缺失项

| 项 | 现状 | 缺口 |
|----|------|------|
| `Employee.reasoningEffort` | Employee 类型无该字段（`events.ts:231` 附近仅 `modelName`） | 需扩展前端类型 |
| 后端 `reasoning_effort` 字段 | `handleUpdateEmployee` 仅处理 `model_name` | 需扩展 PATCH handler |
| 员工编辑 UI | 模型配置区只有模型选择，无思考强度选择 | 需新增控件 |

---

## 5. "继承默认 / 低 / 中 / 高"交互方案

### 5.1 方案总览

在员工模型配置区（`EmployeeManagementPanel.tsx:1615-1696` 的 `employee-model-inline`）新增**思考强度**选择器，复用全局 `AGENT_REASONING_OPTIONS` 与现有模型选择交互模式。

### 5.2 交互设计（推荐 select 下拉，与 SettingsPanel 一致）

```
员工模型配置：
  模型配置    [使用公司默认模型 ▾]      [保存]
  思考强度    [继承默认 ▾]             ← 新增
```

| 选项值 | 文案 | 含义 |
|--------|------|------|
| `''` | 继承默认 | 跟随全局 `defaultReasoningEffort` |
| `'low'` | 低 | 员工固定 low |
| `'medium'` | 中 | 员工固定 medium |
| `'high'` | 高 | 员工固定 high |

- 数据流：`employee.reasoningEffort`（空串 = 继承默认）→ 展示时用 `AGENT_REASONING_OPTIONS` 映射 label。
- 保存：与模型一起（`model_name + reasoning_effort`）或单独保存，推荐扩展同一 `PATCH /api/employees/{id}`。

### 5.3 继承默认的展示策略

- 员工 `reasoningEffort === ''` 时，下拉显示「继承默认」，并可在一行小字提示当前生效值（如 `当前生效：中`，从全局 `defaultReasoningEffort` 读取）。
- 前端读取全局默认：复用 `loadModelSettings()` 返回的 `defaultReasoningEffort`（`events.ts:529`），无需新 API。

### 5.4 模型切换校验方案

场景：用户切换员工模型时，需要判断新模型是否支持所选思考强度（不同供应商/模型能力差异）。

| 校验 | 逻辑 | 交互 |
|------|------|------|
| 值域校验 | `reasoningEffort` 必须是 `'' / low / medium / high` 之一 | 非法值提示「无效的思考强度」 |
| 模型能力校验（如有能力元数据） | 若模型能力清单标明不支持某 effort，则禁用该选项或降级为「继承默认」 | 下拉中禁用选项 + tooltip「当前模型不支持」 |
| 保存前校验 | 保存时后端/前端双重校验 | 失败返回 400，前端展示错误横幅 |

> 说明：当前 `modelOptions` 是纯字符串列表（`string[]`），**不含能力元数据**。若要校验模型对思考强度的支持，需要扩展模型列表 API（返回每个模型的 `supportsReasoningEffort` 能力位）或采用保守策略（仅值域校验，不按模型区分）。

---

## 6. 涉及文件

### 前端

| 文件 | 改动点 |
|------|--------|
| `web/src/components/EmployeeManagementPanel.tsx` | 模型配置区新增思考强度 select（`:1615-1696`）；新增 `reasoningEffortDraft` state 与同步逻辑（`:482` 附近）；`saveEmployeeModel` 扩展参数（`:721`） |
| `web/src/components/EmployeeManagementPanel.helpers.ts` | 新增 `employeeReasoningEffortLabel` 等 helper（参照 `employeeDefaultModelLabel` 模式 `:189`） |
| `web/src/types/events.ts` | `Employee` 类型增加 `reasoningEffort?: string`（`:231` 附近） |
| `web/src/api/client.ts` | `updateEmployeeModel` 扩展为同时传 `reasoning_effort`，或新增 `updateEmployeeReasoningEffort`（`:326` 附近） |
| `web/src/components/settings/settingsHelpers.ts` | 复用 `AGENT_REASONING_OPTIONS`（`:12-17`），无需改动 |
| `web/src/components/SettingsPanel.tsx` | 参考其 select 样式（`:3168-3175`），无强制改动 |

### 后端

| 文件 | 改动点 |
|------|--------|
| `internal/api/handlers_employees.go` | PATCH 请求体增加 `reasoning_effort` 字段解析并写入 `employee.RuntimeConfig.ReasoningEffort`（参照 `model_name` 分支 `:146-152`） |
| `internal/domain/types.go`（RuntimeConfig） | 增加 `ReasoningEffort` 字段（需确认 RuntimeConfig 结构） |
| `internal/runtime/` | 运行逻辑读取员工级 effort 覆盖全局默认（执行层） |

---

## 7. 测试点

| 类别 | 测试点 |
|------|--------|
| helper 单测 | `employeeReasoningEffortLabel('')` → 「继承默认」；`('high')` → 「高」 |
| 表单状态 | 切换员工时 `reasoningEffortDraft` 正确同步；继承默认时显示全局生效值 |
| 交互 | 下拉选项完整（默认/低/中/高）；模型切换时保留或重置 effort 选择 |
| 保存 API | `updateEmployeeModel` 请求体含 `reasoning_effort`；后端正确写入 RuntimeConfig |
| 后端校验 | 非法 effort 值返回 400；空串合法（继承默认） |
| 继承逻辑 | 员工 effort 为空时实际使用全局 `defaultReasoningEffort`；员工设置后覆盖 |
| 回归 | 模型选择、保存、菜单浮层定位不回归（现有 `EmployeeManagementPanel.interaction.test.ts` 覆盖） |

---

## 8. 结论

- 员工编辑界面模型选择的数据来源、表单状态、保存 API 已查明（见 §1-3）。
- 全局已有 `AGENT_REASONING_OPTIONS`（默认/低/中/高）与 `defaultReasoningEffort`，可**直接复用**。
- 员工级思考强度需要**前后端同时扩展**：前端 Employee 类型 + 编辑 UI + 保存参数；后端 PATCH handler + RuntimeConfig 字段。
- 模型能力校验受限于当前模型列表无能力元数据，建议先做值域校验，能力位校验列为后续增强。
