# nocode 外部观测栈

这套可选部署把 nocode 导出的结构化 Trace 和 Metrics 接入 Collector、Tempo、Prometheus、Grafana。nocode 内置诊断页面不依赖它；不开启远程导出时不会发送数据。

## 启动

需要 Docker Engine / Docker Desktop 和 Docker Compose。固定版本为 Collector contrib 0.160.0、Tempo 2.10.8、Prometheus 3.14.0、Grafana 13.2.1；一次性卷权限初始化使用 BusyBox 1.37.0。Tempo 使用 2.x 单进程架构，不与 3.x 配置混用。

在本目录操作：

```sh
cp .env.example .env
```

编辑 `.env`，将 `NOCODE_OBS_ADMIN_PASSWORD` 设置为新的强密码。不要复用 nocode、邮箱或生产平台密码。`.env` 已被忽略，禁止提交；该变量只初始化新 Grafana 数据卷，已有管理员密码不会随环境变量自动重置。

```sh
docker compose config --quiet
docker compose pull
docker compose up -d
docker compose ps
```

默认地址：

| 服务 | 地址 | 作用 |
| --- | --- | --- |
| Collector | `http://127.0.0.1:4318` | OTLP HTTP 接收；不是网页 |
| Grafana | `http://127.0.0.1:3000` | 登录后打开 nocode 文件夹 |
| Tempo | `http://127.0.0.1:3200` | Trace 查询 API |
| Prometheus | `http://127.0.0.1:9090` | Metrics 查询 |

默认管理员名 `admin`，密码为上一步设置的值。端口冲突时修改 `.env` 中对应变量。所有发布端口强制绑定 `127.0.0.1`，容器之间使用独立 Compose 网络；不要直接改为公网监听。Tempo、Prometheus 和 OTLP 接收端没有额外认证，本机其他进程也可访问。

`init-storage` 只给本项目的 Collector、Tempo 专属卷设置所有者，结束后退出；这两个常驻进程使用非 root 用户，所有常驻服务移除 Linux capabilities 并使用只读根文件系统。初始化服务显示 `Exited (0)` 属正常状态。

## 连接 nocode

在 nocode 的“运行诊断 → 观测设置”开启“远程导出”，保存后退出应用。在启动 nocode 的同一个进程环境中设置：

```sh
export OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
nocode
```

若改了接收端口，同步修改 endpoint。终端环境变量不会自动进入已经运行的桌面应用，必须真正退出并从带这些环境变量的环境重新启动。仅设置 endpoint 不会开启上传；仅开启上传但不设置可用 endpoint 也不会产生数据。

本模板只监听本机 HTTP。跨机器部署需额外设计 TLS、认证、网络入口和用户授权，不能直接复用当前无认证入口。远程导出仅包含允许的结构化元数据，不传送本地开启的模型正文详情；本地删除会话不会自动撤回外部副本。

## 查询与指标名称

Grafana 预置 `nocode Metrics`、`nocode Traces` 两个数据源，以及六个面板：运行量、成功率、模型耗时 p95、首文本 p95、Token 用量、实际工具耗时 p95。取消、中断不计入成功率分母；没有观测值时图表留空，不伪造零。`rate` 和百分位面板至少需要两个抓取样本，默认抓取间隔 10 秒。

Trace 使用 Grafana 的 Explore，选择 `nocode Traces`，按 Trace ID 查询或使用 TraceQL，例如 `{ resource.service.name = "nocode" }`。当前模板不启用 Tempo metrics-generator，也不把跨度指标再次算入 nocode 的 Meter 指标。

Collector 显式采用 `UnderscoreEscapingWithSuffixes` 转换：

| OTel 名称和单位 | Prometheus 名称 |
| --- | --- |
| `nocode.run.calls`，`{call}` counter | `nocode_run_calls_total` |
| `nocode.llm.tokens.input`，`{token}` counter | `nocode_llm_tokens_input_total` |
| `nocode.llm.duration`，`s` histogram | `nocode_llm_duration_seconds_bucket`、`_count`、`_sum` |
| `nocode.llm.first_text.duration`，`s` histogram | `nocode_llm_first_text_duration_seconds_bucket`、`_count`、`_sum` |
| `nocode.tool.execution.duration`，`s` histogram | `nocode_tool_execution_duration_seconds_bucket`、`_count`、`_sum` |

缓存输入是输入 Token 子集，reasoning 是输出子集，不应再加进总 Token。

## 保留、故障和停机

- Tempo 保留 Trace 最长 30 天，使用本地块存储及 WAL；该单机模板不具备副本容灾能力。
- Prometheus 保留 Metrics 最长 90 天，同时有 5GB 容量限制；任一限制先达到时清理旧数据。保留期限不是空间保证。
- Collector→Tempo 使用最多 10000 批次、单文件最多 512MiB 的持久发送队列，开启 fsync，失败最多重试一小时。队列满、磁盘不足、重试过期仍会丢数据；不能保护尚未被 Collector 接收的 nocode 内存数据。
- Prometheus exporter 是拉取端，不能配置 exporter 发送队列。Collector 尚未被抓取的指标快照处于内存，Collector 重启可能丢失快照；后续累计指标通常会刷新，但不保证离线期间所有分布数据完整。
- 四个专属 Docker 卷保存队列、Trace、指标和 Grafana 用户数据；升级前停止写入并备份这些卷。容器总内存上限约 2.4GiB，磁盘需求取决于事件量，需监控 Docker 磁盘剩余空间。

停机并保留数据：

```sh
docker compose down
```

恢复使用 `docker compose up -d`。不要添加 `--volumes`，除非明确要永久删除这个观测项目的全部队列、历史和 Grafana 配置。不要执行全局 `docker system prune`。

## 可重复验收

从仓库根目录运行，要求 Node.js 20+ 和 Docker：

```sh
node deploy/observability/acceptance.mjs
```

脚本使用独立项目 `nocode-obs-acceptance` 和随机本机端口，管理员密码随机生成且不输出、不写文件。若该项目已有容器、卷或网络，直接拒绝启动，以免覆盖已有数据。

验收只注入 `nocode-acceptance-fixture` 合成 OTLP Trace、Counter 和 Histogram，不读取真实用户数据；检查 Tempo 查询、Prometheus 指标名与值、Grafana 指标查询、Grafana Trace 代理、Dashboard 装载以及拒绝匿名访问。无论成功或失败，脚本仅清除本次新建的验收项目及其专属卷。正常用户项目和已有其他容器不受影响。

## 配置依据

- [Collector Prometheus exporter 0.160.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.160.0/exporter/prometheusexporter/README.md)：指标名称转换和拉取语义。
- [Collector file_storage 0.160.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.160.0/extension/storage/filestorage/README.md)：持久队列文件、容量和 fsync。
- [Collector 可靠性说明](https://opentelemetry.io/docs/collector/resiliency/)：重试、队列容量及丢失边界。
- [Tempo 2.10 配置](https://grafana.com/docs/tempo/v2.10.x/configuration/)：单进程接收、WAL、块存储和保留策略。
