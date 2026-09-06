# 外部观测栈验收记录

验收日期：2026-09-06。使用独立 Compose 项目 `nocode-obs-acceptance`，不连接用户数据。

## 已通过

- `docker compose config --quiet`：配置解析通过，管理员密码为必填项。
- Collector 0.160.0 的 `validate --config`：接收器、处理器、持久文件扩展和两个 exporter 配置通过。
- `node deploy/observability/acceptance.mjs`：实际启动 Collector、Tempo、Prometheus、Grafana，初始化服务正常退出，常驻服务使用本机随机端口。
- 合成 OTLP Trace 成功写入并从 Tempo 查询，最终一轮 Trace ID 为 `348d5589742908ca5b2f7040ed10ae04`。
- 合成 Counter 查询值为 `8`、Token Counter 为 `100`、Histogram count 为 `2`、sum 为 `0.5`；已实测指标名 `nocode_run_calls_total`、`nocode_llm_tokens_input_total` 和 `nocode_llm_duration_seconds_bucket/count/sum`。
- Grafana 的 Prometheus 数据源查询返回合成 Counter；Tempo 数据源代理查询返回合成 Trace。
- Grafana 预置 Dashboard 的六个面板加载成功；匿名查询诊断 Dashboard 返回 HTTP 401。
- 验收脚本退出后，隔离项目的容器、网络和四个数据卷均已删除，原有项目容器保持运行。

## 证据边界

本次为四服务真实链路烟测，使用合成数据，不代表真实用户负载或长期运行验收。未等待 30/90 天验证保留期，未做磁盘耗尽、Collector 断电恢复、恶意本地进程或跨主机部署测试。文件队列的启用已经过配置和启动验证，但不宣称端到端零丢失或 exactly-once。

合成 Trace 已随验收卷清理，不能在正常用户项目中继续查询；可以再次运行脚本生成新的独立验收记录。
