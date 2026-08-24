# 员工级模型思考强度配置说明

## 功能

员工管理 → 能力配置中的“模型与思考”支持为单个员工设置：

- 继承默认（空字符串）
- 低（`low`）
- 中（`medium`）
- 高（`high`）
- 很高（`xhigh`，保留自定义招聘已有能力）

员工设置保存在 `EmployeeRuntimeConfig.ReasoningEffort`，与员工模型配置一同通过 `PATCH /api/employees/{id}` 更新。

## 生效优先级

运行时保持现有优先级，不改变未配置员工的行为：

1. 员工运行配置 `AgentConfig.ReasoningEffort`
2. 会话配置 `Conversation.ReasoningEffort`
3. Runtime / 公司全局默认 `DefaultReasoningEffort`

空字符串表示不做员工级覆盖，继续走原有会话和公司默认逻辑。配置在一次 run 启动时冻结，不会中途改变正在执行的任务。

## 模型能力判断

模型列表 API 增加 `supportsReasoningEffort` 能力位。当前采用保守白名单：

- `openai-codex/*`：支持
- `openai/o1*`、`openai/o3*`、`openai/o4*`、`openai/gpt-5*`：支持
- 其他 OpenAI 兼容供应商或未知模型：不支持标准 `reasoning_effort`

不支持时：

- 员工编辑界面禁用思考强度选择并显示“当前模型不支持”；
- 切换模型会将员工旧覆盖安全清空；
- API 拒绝“不支持模型 + 非空思考强度”的组合；
- 实际 LLM 请求层再次剥离不兼容参数，防止旧数据或公司默认造成供应商请求失败。

这套判断仅针对标准 `reasoning_effort` 参数。部分供应商虽然有独立“思考模式”，但参数协议不同，在没有专用映射前不会错误地宣称支持。

## 兼容性

- 不需要数据库迁移：员工运行配置整体存储为 JSON，字段此前已经存在。
- 已有员工未配置时字段为空，运行行为不变。
- 岗位模板、招聘时冻结配置、agentbuilder 和 runtime 传递链路保持不变。
- `model_name` 单独更新仍可用；若新模型不支持参数，服务端会清除旧员工覆盖。
- 已有 `xhigh` 员工配置可继续显示、保存和运行。

## 验证

- `go test ./...`
- `npm --prefix web run build`
- `cd web && TSX_TSCONFIG_PATH=tsconfig.json npx tsx src/components/EmployeeManagementPanel.interaction.test.ts`

覆盖点：能力位 API、员工 PATCH 持久化、值域与模型能力校验、模型切换清理、运行时安全回退、员工/会话/全局优先级、前端选项与禁用状态。
