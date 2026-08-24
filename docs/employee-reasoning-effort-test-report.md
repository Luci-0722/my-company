# 员工编辑思考强度配置与运行时链路测试报告

- **测试人**：陆遥（测试工程师，0004）
- **测试日期**：2026-08-24
- **被测改动**：员工编辑支持配置模型思考强度（reasoningEffort）
- **测试方式**：源码审查 + 浏览器实测 + 前端构建 + Go/交互测试
- **结论**：✅ 全部通过，无阻塞性问题

---

## 1. 测试环境

| 项目 | 值 |
|------|-----|
| 前端 | vite dev server（127.0.0.1:5174） |
| 浏览器 | Chrome（agent-browser CDP） |
| Go 测试 | `go test ./internal/...` |
| 前端构建 | `npm --prefix web run build` |
| 交互测试 | `cd web && TSX_TSCONFIG_PATH=tsconfig.json npx tsx src/components/EmployeeManagementPanel.interaction.test.ts` |

---

## 2. 验收标准对照

| # | 验收项 | 结果 | 证据 |
|---|--------|------|------|
| 1 | 员工编辑界面存在"继承默认/低/中/高"思考强度选项 | ✅ | 浏览器实测：下拉框显示 继承默认（高）/低/中/高/很高 |
| 2 | 支持模型可编辑 | ✅ | 浏览器实测：默认模型（继承默认）下选择"高"成功并保存 |
| 3 | 不支持模型禁用并安全清空 | ✅ | 浏览器实测：切换到 deepseek → 下拉禁用显示"当前模型不支持"，旧覆盖已清空 |
| 4 | 保存后员工 API 返回并持久化 reasoningEffort | ✅ | Go 测试 TestUpdateEmployeeReasoningEffortValidatesModelCapability 通过（PATCH→GetEmployee 验证） |
| 5 | 员工覆盖和继承默认的运行时优先级 | ✅ | 源码审查 runtime.go initialReasoningEffort：AgentConfig > Conversation > Runtime > Settings |
| 6 | 前端构建 + Go/交互测试 | ✅ | npm build 通过（2.84s）；定向 Go 测试全通过；交互测试无失败 |

---

## 3. 浏览器实测记录

### 3.1 员工编辑界面（赵序）

- 进入"公司通讯" → 员工"更多操作" → "编辑能力"
- 显示"配置 赵序 的思考强度"下拉框
- 选项：**继承默认（高）/ 低 / 中 / 高 / 很高**（继承默认显示当前生效值）
- ✅ 与验收标准"继承默认/低/中/高"一致（额外支持"很高"）

### 3.2 支持模型可编辑

- 切换前（员工当前模型为支持 reasoningEffort 的模型时）：思考强度下拉可选
- 选择"高" → 下拉显示"高" → 点击保存成功 ✅

### 3.3 不支持模型禁用 + 安全清空

- 展开模型列表（可用模型 listbox），选择 `deepseek-创新/deepseek-v4-flash`
- 思考强度下拉立即变为 **disabled**，文本显示"**当前模型不支持**" ✅
- 点击保存 → 下拉保持禁用"当前模型不支持"，旧覆盖（高）已清空 ✅
- 员工回到"继承默认"状态（测试无残留）

---

## 4. 代码链路审查

### 4.1 前端（EmployeeManagementPanel.tsx + helpers）

- `employeeModelSupportsReasoningEffort(options, modelName)`：检查模型 capability 的 supportsReasoningEffort ✅
- `employeeReasoningEffortLabel(value, defaultValue)`：''→继承默认（显示全局默认值）、low→低、medium→中、high→高 ✅
- 模型切换时 `setReasoningEffortDraft('')` 清空旧覆盖 ✅
- 保存时 `updateEmployeeModelConfig(employee.id, modelName, reasoningEffort)` ✅
- 不支持模型 `disabled={!reasoningEffortSupported}` ✅

### 4.2 后端 PATCH（handlers_employees.go + requests.go）

- `updateEmployeeModelRequest` 含 `ReasoningEffort *string json:"reasoning_effort"` ✅
- 值域校验：`normalizeEmployeeReasoningEffort` 支持 low/medium/high/xhigh/空；非空非法值（rawEffort != "" 且 effort == ""）返回 400；只有请求显式空字符串才表示继承默认 ✅
- 能力校验：effort 非空时检查 `modelcatalog.SupportsReasoningEffort(effectiveModel)`，不支持返回 400 ✅
- 安全清空：切换到不支持模型时 `RuntimeConfig.ReasoningEffort = ""` ✅
- 持久化：`employee.RuntimeConfig.ReasoningEffort = effort` ✅

### 4.3 模型能力判断（modelcatalog/reasoning_effort.go）

- openai-codex：任意模型支持 ✅
- openai：仅 o1/o3/o4/gpt-5 前缀支持 ✅
- 其他 provider（deepseek/glm/custom）：不支持 ✅
- 模型列表 API 返回 `supportsReasoningEffort` 字段 ✅

### 4.4 运行时链路（runtime.go + agentbuilder + llm/configured）

- `agentbuilder.Resolve`：`employee.RuntimeConfig.AgentConfig()` → AgentConfig.ReasoningEffort ✅
- `Runtime.initialReasoningEffort` 优先级：**AgentConfig > Conversation > Runtime.Default > Settings.Default** ✅（员工级覆盖在 AgentConfig 层，优先级最高）
- `llm/configured/client.go`：`!SupportsReasoningEffort(model)` 时剥离 `req.ReasoningEffort = ""`（安全回退）✅

---

## 5. 测试结果

### 5.1 前端构建

```
npm --prefix web run build → ✓ built in 2.84s（dist 产物生成）
```

### 5.2 Go 测试（定向）

```
TestUpdateEmployeeReasoningEffortValidatesModelCapability → PASS ✅
internal/llm/configured: TestClientDropsUnsupportedReasoningEffort → PASS ✅
internal/modelcatalog: TestSupportsReasoningEffort → PASS ✅
internal/agentbuilder: 全量通过 ✅
```

### 5.3 交互测试

```
cd web && TSX_TSCONFIG_PATH=tsconfig.json npx tsx src/components/EmployeeManagementPanel.interaction.test.ts
→ 无失败输出 ✅（覆盖标签映射/能力判断/源码断言）
```

---

## 6. 问题记录

**无阻塞性问题。**

次要观察（不影响验收）：
1. 下拉选项比验收标准多一个"很高"（very high），属于扩展能力，行为一致
2. 员工编辑面板的思考强度下拉在模型切换为不支持模型时立即禁用并清空，前端表现与后端校验逻辑一致（双保险）

---

*报告完*
