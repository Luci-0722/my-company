# Agent Runtime 性能优化报告

本次优化围绕 agent 执行链路、工具调用、上下文压缩和高频 IO。所有 benchmark 均在同一台机器执行：

- 系统：darwin/arm64
- CPU：Apple M5
- Go：`/Users/lucheng/sdk/go1.26.3/bin/go`
- 命令：
  - `/Users/lucheng/sdk/go1.26.3/bin/go test ./internal/tools -run '^$' -bench 'Benchmark(ReadLargeFileRange|BashLargeOutput|GrepManyMatches|GlobLargeTree)$' -benchmem -count=3`
  - `/Users/lucheng/sdk/go1.26.3/bin/go test ./internal/runtime -run '^$' -bench 'Benchmark(JSONFileStoreAppendDeltaEvent|SQLiteStoreAppendDeltaEvent)$' -benchmem -count=3`

## 优化摘要

| 优化点 | 优化前 | 优化后 | 结果 |
| --- | ---: | ---: | --- |
| `read` 大文件范围读取 | 约 1.22ms / 12.18MB / 2221 allocs | 约 0.69ms / 0.21MB / 1824 allocs | 耗时约快 44%，内存约降 98% |
| `bash` 大输出 | 约 6.77ms / 1.96MB / 20106 allocs | 约 10.47ms / 0.55MB / 112 allocs | 内存约降 72%，分配约降 99.4%；完整输出保存到 temp |
| `grep` 多命中 | 约 6.99ms / 4.17MB / 20144 allocs | 约 3.86ms / 0.14MB / 458 allocs | 耗时约快 45%，内存约降 96.6% |
| `glob` 大目录树 | 约 10.58ms / 15.27MB / 153214 allocs | 约 5.69ms / 1.35MB / 12890 allocs | 耗时约快 46%，内存约降 91% |
| JSON delta 事件追加基线 | 约 3.70ms / 3.92MB / 11374 allocs | runtime 路径不再持久化 delta/thinking | 避免流式输出高频重写会话 JSON |
| 持久事件追加存储 | JSON 约 3.56ms / 3.67MB / 11732 allocs | SQLite 约 41us / 3KB / 57 allocs | 耗时约快 86 倍，内存约降 99.9% |

> `bash` 优化主动牺牲部分大输出场景耗时，因为现在会把完整输出写入临时文件。收益是内存和分配大幅下降，并且模型返回中同时包含输出开头和结尾。

## 具体变更

### 1. Run 粒度执行快照

一次 run 启动时缓存以下内容：

- settings/proxy
- 当前 agent 启用工具集合
- LLM 可见工具规格
- skill listing

工具执行和模型请求后续复用 run 快照，不再每个 tool call 读取 settings，也不再每个 model turn 重新扫描 skills。

### 2. 流式事件不再落盘

`assistant.delta` 和 `assistant.thinking` 仍然实时推给前端，但不再写入 EventLog。最终 assistant 消息仍会持久化，因此历史会话语义不丢失。

当前 JSON store 的 `AppendEvent` 基线显示，每个 delta 事件追加会触发毫秒级耗时和 MB 级分配。跳过流片段落盘后，长回复不会因为高频 JSON 重写拖慢。

### 3. SQLite 默认运行时存储

默认运行时状态从 JSON 文件存储切换到本地 SQLite：

- `messages`、`runs`、`events` 改为行级追加或主键更新。
- 高频事件追加不再重写整个会话 JSON。
- 配置仍保存到 `config.yaml`，方便用户直接编辑。
- 使用纯 Go `modernc.org/sqlite` driver，保持 `CGO_ENABLED=0` 跨平台编译。
- 不做旧 JSON 自动迁移，新版本按新架构直接写入 `state.db`。

SQLite benchmark 中，单次事件追加从 JSON 的约 3.56ms 降到约 41us。

### 4. `read` 流式读取

`read` 从全量 `os.ReadFile` + 全量切行改为 `bufio.Scanner` 流式扫描，并用增量长度判断输出上限。保留行号、范围和截断提示。

### 5. `bash` 大输出落 temp

`bash` 不再把全部输出保存在内存里。输出超过 64KB 时：

- 完整 stdout/stderr 写入系统临时文件。
- 工具返回前 32KB 和后 32KB。
- 返回内容包含完整输出文件路径和原始输出大小。

这样模型能同时看到命令开头和结尾，测试失败、异常堆栈等常见有效信息不会只因为在尾部而丢失。

### 6. `grep` 流式读取 ripgrep

`grep` 从 `CombinedOutput` 改为 stdout/stderr pipe 流式读取。达到 `max_matches` 或输出上限后取消 `rg` 进程，避免先生成完整命中再截断。

同时缓存 `rg` 可执行路径，减少重复 `LookPath`。

### 7. `glob` 编译复用

`glob` 不改变查全策略，不做提前停止，不限制结果。只把 glob pattern 编译成 regexp 的动作从“每个路径一次”改成“一次工具调用一次”。

这属于无语义变化的内部优化，避免影响模型对文件列表完整性的判断。

### 8. Token ledger

上下文压缩判断优先使用模型返回 usage。没有 usage 时才全量估算一次，并将估算值写入 run 快照；后续新增 user/tool 消息只做增量估算。

`microcompact` 和 `autoCompact` 不再默认每轮从头扫描全部历史消息。

## 仍建议后续处理

- Redis 不建议作为默认依赖；它不会影响 Go 编译 exe，但会破坏单二进制运行体验。
- 如果后续需要保留旧 JSON 会话，可增加显式导入命令；当前版本不做自动迁移。
