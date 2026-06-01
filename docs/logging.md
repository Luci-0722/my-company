# 日志治理规范

## 目标

项目后端统一使用 Go 标准库 `log/slog` 输出结构化日志，方便定位启动、HTTP 请求、Agent run、模型调用、工具调用和外部渠道问题。

日志只记录定位问题所需的上下文，不记录完整用户消息、完整 prompt、API Key、token、工具完整输出或文件内容。

## 配置

启动时通过环境变量控制日志：

```bash
NOCODE_LOG_LEVEL=info
NOCODE_LOG_FORMAT=text
```

可选值：

- `NOCODE_LOG_LEVEL`: `debug`、`info`、`warn`、`error`，默认 `info`。
- `NOCODE_LOG_FORMAT`: `text`、`json`，默认 `text`。

本地开发脚本会继续把后端输出写入 `.nocode/dev/backend.log`，前端输出写入 `.nocode/dev/frontend.log`。

## 字段约定

通用字段：

- `component`: 日志组件，例如 `http`、`runtime`、`llm`、`channel`。
- `operation`: 当前操作，例如 `run_start`、`model_turn`、`tool_call`。
- `duration_ms`: 操作耗时，单位毫秒。
- `error`: 错误摘要。

HTTP 请求日志字段：

- `method`
- `path`
- `status`
- `bytes`
- `remote_addr`

Agent run 日志字段：

- `run_id`
- `conversation_id`
- `agent_id`
- `iterations`
- `tool_calls`
- `tool_permission_mode`

模型日志字段：

- `provider`
- `model`
- `base_url_host`
- `messages`
- `tools`
- `reasoning_effort`

工具日志字段：

- `tool_call_id`
- `tool_name`
- `result_chars`
- `is_error`
- `error_summary`

渠道日志字段：

- `channel`
- `conversation_id`
- `message_id`
- `run_id`
- `result_kind`

## 禁止记录

不要把下面内容直接写入日志：

- API Key、token、cookie、Authorization header。
- 完整用户消息、完整 prompt、完整模型回复。
- 工具完整输出、命令完整 stdout/stderr、完整文件内容。
- 可直接暴露隐私的外部聊天 ID。
- 面向玩家或用户展示的错误弹窗内容以外的调试细节。

需要记录大段文本时，只能记录长度、数量、摘要或受控截断后的单行摘要。

## 级别使用

- `debug`: 低频开发诊断，例如缺少可选配置导致某个后台服务未启动。
- `info`: 正常关键状态变化，例如服务启动、请求完成、run 开始/完成、工具成功。
- `warn`: 可恢复异常，例如模型重试、渠道轮询退避、工具调用失败、外部回复发送失败。
- `error`: 不可恢复或导致用户流程失败的错误，例如 run 失败、模型最终失败、服务监听失败。

## 排查建议

本地开发查看后端日志：

```bash
tail -f .nocode/dev/backend.log
```

排查一次 Agent 执行时，优先按 `run_id` 过滤，再看：

1. `operation=run_start` 是否出现。
2. `operation=model_turn` 是否失败或重试。
3. `operation=tool_call` 是否有 `is_error=true`。
4. `operation=run_finish`、`operation=run_fail` 或 `operation=run_cancel` 的终态。

排查外部渠道消息时，先看 `component=channel`，再用 `conversation_id` 或 `run_id` 关联到 runtime 日志。
