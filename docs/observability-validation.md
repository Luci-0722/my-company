# 运行诊断实施验收

日期：2026-09-06。测试使用独立临时数据库和模拟供应商，没有操作正常用户服务或调用真实模型。

## 功能与安全

- `go test ./...` 一轮完整通过；相关包和新增测试另行运行 race 检查。
- `go test -race ./internal/observability -count=1` 通过，覆盖 SQLite 原子事实/指标、幂等冲突、删除及迟到数据、重启中断、游标、保留、配额、持久缺口、维度预算、查询上限、活动数和长连接独立指标。
- 模拟 HTTP 接收器验证真实 OTel SDK 的 protobuf Trace/Metrics 导出、token 精确值、正文与业务 ID 不外发、默认关闭不发送、远程 503 不改变本地执行结果。
- 本机 API 授权、来源/Host/Origin、通配 CORS 隔离、云 relay 拒绝、SSE 游标恢复、删除立即不可见以及 cleanup outbox 使用真实 API/SQLite 测试。
- 修复额外审查发现的问题并补测试：JSON 编码工具结果中的凭据脱敏；拒绝 SDK 的 INSECURE 环境变量把远程 HTTPS 降级；Codex 缺失/null/部分 usage 不再被伪造为完整零值。
- 四项前端交互契约通过 `npm --prefix web run test:observability` 重现；`npm --prefix web run build` 通过。

浏览器使用临时后端 18765、Vite 18766、模拟 OpenAI-compatible 供应商 18767：

- 运行诊断入口可滚动访问，默认“后端执行”列表不混入普通 HTTP 噪声。
- 正常聊天 Trace 显示 7 个执行阶段及父子关系；纯文本完成回复也有查看 Trace 入口。
- 模拟流在 finish 后追加 usage 并重复一次，界面显示 input=120、output=24、cache=40、reasoning=7，没有重复累计。
- 在公司管理开启的一次发送存在 `model.request/model.response` 详情；下一次发送为 `summary/not_captured`，没有跨次继承授权。
- Trace 弹窗 Escape 关闭后保留底层聊天、滚动位置并恢复触发按钮焦点。
- Metrics 使用实际 uPlot 数据，设置保存显示重启要求；390 px 窄屏检查通过。

## 规模查询

Apple M5 / darwin-arm64，`-cpu=1`，每子项 20 次；SQLite 合成 10,000 条 Trace、100,000 个 Span，其中一条 Trace 有 1000 个 Span。分钟指标覆盖 90 天，每 5 分钟一次活跃桶，4 个模型 × 3 项指标，共 311,040 行。

```bash
go test ./internal/observability -run '^$' -bench '^BenchmarkObservabilityScale$' -benchtime=20x -count=1 -cpu=1 -benchmem
```

14 项全部通过，末次命令总耗时 46.115 秒。下表单位均为毫秒，显示均值 / 本轮样本 P95。

| 查询 | Reopened | Warm |
| --- | ---: | ---: |
| Trace 首 100 条 | 1.012 / 1.424 | 1.471 / 2.366 |
| Trace keyset 下页 | 1.150 / 1.577 | 1.355 / 2.111 |
| 大 Trace 快照首 100 Span | 1.023 / 1.622 | 1.164 / 1.893 |
| Span 首 100 条 | 0.942 / 1.455 | 1.155 / 1.995 |
| Span keyset 下页 | 1.004 / 1.481 | 1.255 / 2.145 |
| 24 小时按模型指标 | 11.465 / 12.84 | 13.463 / 15.87 |
| 90 天按模型指标 | 841.337 / 1049 | 893.802 / 1111 |

90 天查询累计分配约 145.3 MB（138.6 MiB），约 522 万次分配；优化前独立复测约 781.5 MB、1797 万次分配。通过有界缓存相同维度和直方图 JSON 解析、复用 Scan 标量降低开销，未减少返回范围或放宽 10 秒超时。这里是累计分配，不是峰值 RSS。

Reopened 只重开 SQLite 连接及其页缓存，不驱逐操作系统缓存，不能解释为冷磁盘性能。Warm 的采样期间宿主其他进程仍有负载，所以不能据此断言缓存导致变慢。建库、种数、连接开关不计入查询；结果数量、总和、分页游标和直方图存在性校验计入。首次与全量编译并行的测量曾出现 10 秒超时，最终结果来自编译结束后的完整独立复测。

## 未承诺的边界与已有问题

- 不覆盖生产并发写入下的尾延迟、HTTP/浏览器端到端耗时、长期持续写入、断电或磁盘耗尽。长时间大范围指标扫描仍有开销；接口的行数/序列/点数/时间限制会显式拒绝超限查询。
- 两个既有 pending-input 异步测试在干净 HEAD `4e6bf73b` 的重复测试中同样出现立即读取未到达预期的问题，本次未改其业务与测试断言。全 API race 的一次检查还命中既有音频 fake 的无同步读写；新增诊断相关 focused race 通过，不将全 API race 称为全绿。
- `TestCreateTeamUsesTemplateWithoutCallerIdentityCheck` 曾出现既有相同时间戳员工排序假设导致的波动，本次未修改 tools 包；后续完整 `go test ./...` 通过。
- 前端构建仍提示既有大 chunk；依赖审计存在既有 Vite→PostCSS→nanoid 项，不把本次新增图表和虚拟列表依赖误报为其来源。
- macOS 正常 Go 构建通过，链接器有既有 macOS 最低版本提示；直接 `CGO_ENABLED=0` 构建当前 Wails macOS 入口不可用。本次不是发布流程，没有制作/替换 DMG 或安装程序。
- 外部四服务真实链路验收与长期可靠性边界见 [外部验收记录](../deploy/observability/VALIDATION.md)。
