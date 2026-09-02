# computer use MCP 工具未暴露到 Agent 的排查报告

- 日期：2026-08-30
- 排查人：叶鑫（开发团队负责人）
- 任务：task-4ac8de7701615f78d1779d59
- 结论：**MCP server 配置与启动均正常；根因是苏晚（董事长助理，agent 005）的工具箱白名单未启用该 MCP server，运行时工具过滤把所有 `cua-driver__*` 工具滤掉了。** 暂未改动任何配置或代码，修复方案待路总确认。

## 1. 现象

- nocode 已配置 computer use MCP（cua-driver），苏晚可用工具列表中没有 click/type_text/press_key/move_mouse 等 GUI 操作工具。

## 2. 排查链路与证据

### 2.1 MCP 配置加载：正常

- `~/.nocode/config.yaml` 中已配置并启用：
  ```yaml
  mcp:
      servers:
          - name: cua-driver
            type: stdio
            command: /Users/lucheng/.local/bin/cua-driver
            args: [mcp]
            enabled: true
            permissionMode: none
  ```
- 配置解析入口：`internal/domain/settings.go`（McpSettings/McpServerSettings），`normalizeMcpSettings`（internal/api/payloads.go:437）保留 Enabled 字段。

### 2.2 MCP server 启动与工具发现：正常

- 实测 `cua-driver mcp` 可正常启动（v0.21.0），`tools/list` 返回 GUI 工具：`list_apps`、`list_windows`、`get_window_state`、`launch_app`、`click`、`type_text`、`press_key` 等（MCP 原始名）。
- 启动注册链路：cmd/nocode/main.go:91 `mcp.LoadTools(context.Background(), settings.MCP)` 把 MCP 工具注册进 `runtime.Tools`；注册失败仅 Warn，不影响启动。
- 工具名映射：`mcpToolName(serverName, toolName)`（internal/mcp/stdio.go:624）生成 `server__tool` 前缀名，即 `cua-driver__click`、`cua-driver__type_text` 等。**模型/Agent 可见名不是裸名 click**。

### 2.3 工具 schema 注册：正常

- `mcp.Tool.Spec()`（internal/mcp/stdio.go:72）生成模型可见规格；`refreshRuntimeTools`（internal/api/handlers_mcp.go:40）在保存 MCP 设置时刷新 registry。

### 2.4 员工/会话工具白名单：**这里是根因**

- 模型可见工具由运行时过滤（internal/runtime/runtime.go:1714-1718 `toolSpecs`、1812-1816 `prepareRunSnapshot`）：
  ```go
  if agentAllowsCapability(state.AgentConfig.Toolbox, spec.Name) { ... }
  ```
- `agentAllowsCapability`（runtime.go:1723）放行条件依次为：
  1. `toolboxDisables` 未禁用
  2. `agentAllowsMCPTool(toolbox.MCPServers, name)` —— 仅当 `MCPServers` 含 `"*"` 或 server 名且工具名以 `server+"__"` 开头（runtime.go:1740-1748）
  3. `toolboxHasWildcard`（tools 含 `"*"`）
  4. `toolcatalog.ExpandTools` 展开的精确工具名集合
- **苏晚（agent 005）的 `toolbox.mcpServers: []` 为空**（config.yaml agents[005]），`tools` 也没有 `cua-driver__*` 精确名，`toolGroups` 无 mcp 组 → `agentAllowsMCPTool` 返回 false → 全部 `cua-driver__*` 工具被过滤。
- MCP 工具不属于任何内置 toolGroup（toolcatalog 对未知工具返回 GroupID "other"，internal/toolcatalog/catalog.go:132），所以加 toolGroup 无效，只能通过 `mcpServers`、精确工具名或 `*` 放行。

### 2.5 权限角色：不构成阻塞

- `roletools.EffectiveToolbox`（internal/roletools/policy.go:90）对 `MCPServers` 原样透传（非 wildcard 分支 policy.go:133-137），executive_assistant 角色策略只约束系统工具，不阻止 MCP server 授权。
- 结论：角色权限不是根因。

### 2.6 重启生效逻辑：配置方式决定

- MCP server 加载在启动时（main.go:91）。修改 config.yaml 后需重启才重新注册 registry。
- 但 Agent 白名单（settings.Agents）在每次 run 的 `prepareRunSnapshot` 重新读取，**前端修改苏晚的 MCP server 授权后，下一次 run 即生效，无需重启**。
- 提示：运行时若启动时 LoadTools 失败（server 崩溃），工具不会注册且只有 Warn 日志；本次实测 server 可正常启动，排除该可能。

## 3. 根因

**苏晚的 Agent 工具箱白名单未启用 cua-driver MCP server（`toolbox.mcpServers` 为空），运行时工具过滤把所有 `cua-driver__*` 工具滤掉。**

辅助认知点：即使放行，工具名也是 `cua-driver__click` 等前缀形式，不是裸名。

## 4. 修复方案（待路总确认，未改动）

### 方案 A（推荐）：给苏晚启用 cua-driver server
- 修改 `~/.nocode/config.yaml`，agents[005].toolbox.mcpServers 加入 `cua-driver`：
  ```yaml
  toolbox:
      ...
      mcpServers:
          - cua-driver
  ```
- 或通过前端 Agent 配置界面为董事长助理勾选 MCP server（若界面已暴露该选项）。
- 影响：苏晚可见并可调用 `cua-driver__*` 全部工具（click/type_text/press_key/move_mouse 等），Agent 可操控宿主电脑桌面。

### 方案 B：精确放行工具
- 在 agents[005].toolbox.tools 精确加入需要的工具名，例如 `cua-driver__click`、`cua-driver__type_text`。
- 影响：只暴露指定工具，范围最小，但需要维护工具名列表。

### 方案 C：全局放行（不建议默认）
- mcpServers 设为 `["*"]`，所有已注册 MCP server 工具对苏晚放行。
- 影响：风险最大，其他员工同样需要单独授权（白名单按 Agent 维度），不建议。

### 安全提示（需路总决策）
- 当前 cua-driver 的 `permissionMode: none`（config.yaml:192），即 MCP 工具执行不弹确认。GUI 操作属于高危能力（可点击、输入、移动鼠标），建议对苏晚启用后把 permissionMode 改为 `ask` 或在授权时明确接受风险。

## 5. 验收标准对照

1. ✅ 定位原因：Agent 白名单未启用 MCP server，非配置/启动问题
2. ✅ 覆盖排查：配置加载（正常）、server 启动（实测正常）、schema 注册（正常）、员工白名单（根因）、权限角色（不阻塞）、重启生效（已说明）
3. ✅ 输出根因、验证证据和修复方案（本报告）
4. ✅ 未修改配置或代码，影响范围见方案 A/B/C，等待路总确认

## 6. 证据清单

- ~/.nocode/config.yaml：mcp.servers[0]（cua-driver, enabled=true）、agents[005].toolbox.mcpServers=[]
- 实测：`cua-driver mcp` initialize 成功，tools/list 返回 click/type_text/press_key 等
- internal/runtime/runtime.go:1714-1718、1723-1748（工具过滤与 MCP 放行逻辑）
- internal/mcp/stdio.go:624-628（工具名前缀映射）
- internal/roletools/policy.go:90-137（角色策略透传 MCPServers）
- internal/resources/agents.go:215（frontmatter mcp 字段映射 MCPServers）
- internal/toolcatalog/catalog.go:132（未知工具 GroupID "other"，无 mcp 组）
