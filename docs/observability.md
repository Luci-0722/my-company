# 本地运行诊断与 OpenTelemetry

## 使用入口

用户可以从三个入口查看运行观测：

1. 项目团队工作区 → **观测**：只显示当前团队的运行记录，可按员工、时间、类型、结果、用途和模型筛选。
2. Agent 最终回复右下角 → **观测**：直接打开本次 Run 对应的 Trace。
3. 公司管理 → **运行诊断**：查看全公司运行记录、Trace 瀑布、公司级 Metrics 和采集设置。

Trace 详情按时间展示模型调用、工具执行、权限等待、重试、压缩等节点。运行结果与采集情况是两个独立维度：前者表示业务是否成功，后者表示诊断记录是否完整，不能把“部分记录缺失”理解为“本次没有执行”。团队观测页的“自动更新”会在页面打开期间持续接收变化；旁边的连接状态用于说明当前是否正在接收实时更新。

需要排查下一次消息时，在公司管理 → 运行诊断 → 采集设置勾选“下一次消息记录诊断详情”，只对下一次提交及其执行链生效，发送后自动关闭；默认只采集结构化摘要。没有事先开启的正文无法事后补采。持久采集设置修改在下次启动生效，页面分别显示保存配置和运行中配置。

本地功能不需要 Docker、云账号或外部遥测服务。外部 OTLP 默认关闭；可选部署见 [外部观测栈](../deploy/observability/README.md)。

## 采集架构

业务事实继续保存在 `state.db`；诊断写入同一状态目录下独立的 `observability.db`，不复用业务库的单连接。数据不是业务执行恢复凭据，也不能据此自动重跑工具。

```text
HTTP 请求 ── traceparent ── 持久化任务来源
                               │ Link（不继承请求取消）
                               ▼
                       run.execute 新 Trace
                         ├─ iteration
                         │    ├─ model.call
                         │    ├─ retry.wait
                         │    └─ tool.call
                         │          ├─ tool.execute（实际 goroutine 区间）
                         │          ├─ permission.wait
                         │          └─ tool.execute（批准后新 attempt）
                         └─ compaction / internal agent / memory job

有界异步队列 → 独立 SQLite 单写者 → 事实日志＋查询投影＋分钟指标桶
OTel SDK     → 独立批处理导出器 → 可选 OTLP HTTP/protobuf
```

共享 `llm.Client/Stream` 装饰器覆盖聊天、压缩、内部 Agent、长记忆、团队命名、助手档案生成和模型探测。供应商传输层补充实际请求开始、首输出、首文本、响应头和传输尝试次数。HTTP 只记录路由模板；SSE/WS 只进入独立连接数及连接寿命指标，不拉高普通 HTTP 请求分位数。

Go 使用 OpenTelemetry SDK 及官方 OTLP HTTP Trace/Metrics exporters；前端使用 `uPlot` 和 `@tanstack/react-virtual`。具体版本固定在 `go.mod/go.sum`、`web/package-lock.json`，外部服务镜像版本固定在 Compose 中。

## 一致性与故障边界

- 入口最多缓存 4096 条、32 MiB；单批最多 128 条，100 ms 刷入。正文复制有深度、元素数和字节上限。
- 同一事实 ID 幂等；同一事务提交事实、Trace/Span 投影和指标。重复终态、重复 usage 不重复计数。
- 模型 `Done` 后仍由同一个读取者读取尾部 usage，最多等待 500 ms；超时关闭底层请求，不新增并发 `Recv`。未知 token 保留为空，不能作为零使用量。
- Viewer 先订阅，再快照；事件使用已提交自增序号去重，断线补读，定时回查 SQLite。通知只是唤醒信号；游标过期重新快照，不能从内存通知推断完整性。
- `coverage` 与执行状态分别表达：`recording` 表示采集中，`complete` 表示未发现缺口，`partial` 表示队列/写入缺口或重启中断。存储不可用、详情过期和未授权采集在 UI 单独解释。
- 观测入口异常、磁盘写失败、队列满和远程导出失败只影响诊断；不改变 Agent 结果，不触发模型或工具重试。运行中的记录在重启后标记中断，不伪造结束时间、不重新导出历史 Span。
- 退出先取消并有限等待托管 Run，再有限刷新遥测；无法保证断电或强杀不丢最后一批。关停不是“执行恢复”。

## 指标口径

| 范围 | 指标 |
| --- | --- |
| Run | 次数、状态、总耗时、入队等待、审批等待区间并集、活动数 |
| 模型 | 调用次数、耗时、首输出/首文本、传输尝试、已知 usage 次数、输入/输出/缓存/推理 token、活动数 |
| 工具 | 逻辑调用与实际执行分别计数/计时、批准后 attempt、活动执行数 |
| 其他执行 | 重试、审批、压缩、内部/记忆任务的次数和耗时 |
| HTTP | 普通请求路由/方法/状态与耗时；长连接寿命和活动数单列 |
| 系统 | Go heap、goroutine、GC 累计次数/暂停、队列、丢数、写入/导出失败 |

耗时单位为秒，直方图边界由同一份 `DurationBounds` 同时提供给本地和 OTel。跨桶/分组 P95 合并直方图后计算，不平均 P95。最高有限桶以外的分位数为空，不伪装精确值。Gauge 的本地时间桶是采样平均，累计系统量会在进程重启时重置。

标签限制为 purpose/provider/model/tool/status/route 等有限维度；不包含 run、会话、员工 ID、正文、URL 或文件路径。每个指标最多 1000 组已知维度，额外值归入 overflow，重启从已存桶恢复预算。单条序列查询最多约 1000 个时间点，服务会自动加粗时间桶；单次请求最多扫描 50 万行、返回 512 条序列/10 万个总点，10 秒超时，超过时要求缩小范围而非静默截断。统计并非财务账单：不计算未经定价快照支持的费用，缓存/推理 token 不与基础 input/output 重复相加。

## 隐私、删除和容量

- 摘要白名单不存 prompt、工具正文、原始错误、鉴权或媒体。远程只发结构化 Span/指标，不发本地 Detail、业务对象 ID 或文件内容。OTel Trace/Span ID 本身仍用于链路关联。
- Detail 单独存储，递归脱敏常见凭据键、Bearer/常见密钥、绝对路径、URL 用户信息及参数；排除推理回放、图片/音频/文件二进制。每条最大 256 KiB，每条 Trace 详情总量最大 10 MiB。脱敏不是任意业务正文的匿名化保证，应只在需要调试时授权。
- 默认详情保留 7 天、结构化 Trace/事实 30 天、匿名分钟指标 90 天。有效可查询起点在采集状态中展示。历史运行不回填虚构 Span。
- 默认逻辑容量上限 1 GiB，以 SQLite 已用页计量；WAL、空闲页和文件系统开销使物理大小可能高于该值。状态页显示物理文件总占用。达到配额时先分批清终态详情/旧 Trace/旧指标；不驱逐正在运行的 Trace 来假装完整，仍不足则跳过新记录并标记缺口。
- 删除/重写聊天与业务事务一同写 cleanup outbox；读取先检查业务对象可见性，因此不需要等待跨库物理删除。独立单写者串行执行 purge 和迟到写入检查，防止内容重新出现。后台清理失败可重试。
- 匿名聚合指标不随单次聊天删除扣回；已经发送的外部遥测不支持从本地自动撤回。外部后端保留及删除需按其运维流程处理。
- 诊断文件权限为用户私有；API 不信任转发头，要求真实 loopback 对端、可信 Host/Origin。诊断不经过普通 API 的通配 CORS，也不接受云节点 relay 访问。此边界是本机操作员边界，不是同一操作系统账号内的强隔离认证。

## API

所有响应使用 `Cache-Control: no-store`。与现有 API 约定一致，不提供旧路由兼容别名。

| 路由 | 用途 |
| --- | --- |
| `GET /api/observability/traces` | 时间、状态、purpose、kind、run/turn/员工/model 过滤，keyset 游标 |
| `GET /api/observability/traces/{traceId}` | 原子快照、已提交水位与首批 Span |
| `GET /api/observability/traces/{traceId}/spans` | 后续 Span 分页 |
| `GET /api/observability/traces/{traceId}/spans/{spanId}` | 授权详情与过期/未采集状态 |
| `GET /api/observability/traces/{traceId}/events` | 按 `after` 序号补读已提交事件 |
| `GET /api/observability/traces/{traceId}/stream` | SSE 唤醒、变化和删除通知 |
| `GET /api/observability/metrics` | `from/to/bucketSeconds/groupBy` 聚合查询 |
| `GET /api/observability/status` | 当前配置、健康状态、水位、容量、缺口和导出状态 |
| `GET/PUT /api/settings/observability` | 非敏感配置及重启要求 |

本地环境开发允许既有 Vite 5173；部署后使用同源 `/api`。外部 endpoint 和 header 只从标准 OTEL 环境变量读取，不通过设置 API 保存或返回。必须显式配置 endpoint；仅 loopback 可用 HTTP，其他地址要求 HTTPS。协议固定为 `http/protobuf`，不接受把密钥塞进 endpoint query/userinfo。

## 验证命令与边界

```bash
go test ./internal/observability ./internal/llm/... ./internal/runtime ./internal/store ./internal/gateway
go test ./internal/api -run 'TestObservability|TestHTTPObservability|TestRunLifecycle|TestTracked' -count=1
go test -race ./internal/observability ./internal/llm/configured ./internal/runtime
npm --prefix web run build
npm --prefix web run test:observability
node deploy/observability/acceptance.mjs
```

实际浏览器验收使用独立状态目录、模拟 OpenAI-compatible 供应商和单独端口，不调用真实模型；验证列表、嵌套瀑布图、聊天跳转、详情授权、尾部 usage、设置和窄屏布局。外部四服务的真实验收记录见 [VALIDATION.md](../deploy/observability/VALIDATION.md)。规模测试入口和实测见 [本次验收记录](observability-validation.md)。

不把已有异步测试的偶发失败称为全仓通过；完整测试、聚焦 race、浏览器检查和外部链路检查应分别报告。未覆盖长期磁盘耗尽、断电恢复、持续 90 天保留、所有供应商组合；浏览器渲染性能、桌宠原生指标、Loki/原始日志和价格计费均不在本次实现范围。
