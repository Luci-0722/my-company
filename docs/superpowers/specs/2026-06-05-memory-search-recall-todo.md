# 记忆搜索与召回优化 TODO

## 背景

当前记忆召回使用 Markdown 文件扫描、轻量中文 2-gram 分词、BM25、可选 embedding 相似度和记忆治理分数融合。这个方案可解释、无重依赖，但分词质量和 embedding 成本控制还需要继续打磨。

## TODO

- [x] 设计 `Analyzer` 接口，把当前写死在 BM25 里的分词逻辑抽出来。
- [x] 引入 GSE 作为中文基础分词器，优先使用本地随包词典，不在运行时从网络下载词典。
- [x] 保留当前 CJK 2-gram 分词器作为兜底实现，命名为 `CJKBigramAnalyzer` 或类似名称。
- [x] 设计项目级关键词词典 `domain.txt`，支持维护“记忆图”“当前头脑”“recall”“Memory Agent”等领域词。
- [x] Analyzer 输出合并 GSE 分词结果、领域词典命中结果和 CJK 2-gram 兜底结果。
- [x] Analyzer 保留 token 重复次数供 BM25 统计 `tf`，不要对最终 token 全量去重。
- [x] Analyzer 对单个 token 的超高频重复做上限截断，避免超长文档或模板内容刷分。
- [x] Analyzer 对英文、路径、函数名、message_id、工具名等代码符号做正则 token 提取和小写归一化。
- [x] 第一版不再继续评估 Jieba 作为主实现；若 GSE 效果不达标，再补充对 Jieba 词典或更大基础词典的评估。
- [x] 评估是否需要 IK/Elasticsearch/OpenSearch；默认不引入重型搜索服务，除非数据规模证明有必要。
- [x] 为 Markdown 记忆页实现 embedding 缓存，避免每次搜索都重新向量化全部文件。
- [x] 为 raw message 搜索实现 embedding 缓存，按 message_id 和内容 hash 判定是否复用。
- [x] 为 query embedding 设计短期缓存，按 normalized query、模型和维度缓存。
- [x] 明确 embedding cache 的存储位置，优先复用 SQLite。
- [x] 设计 embedding cache 表结构，至少包含 conversation_id、agent_id、source_type、source_key、content_hash、model、dimensions、vector、updated_at。
- [x] 给 embedding cache 加失效规则：内容 hash 变化、模型变化、维度变化时重新生成。
- [x] 给 embedding scorer 增加批量补齐逻辑，只请求缺失或过期的向量。
- [x] 增加搜索指标测试，覆盖关键词召回、语义召回、过期记忆过滤、冲突记忆召回。
- [x] 重新确认 reranker 的定位：当前 `search_memory` 是 Memory Agent 的工具，第一阶段不默认引入额外模型 reranker。
- [x] 把 `search_memory` 定位为候选生成器，只负责高召回、低成本、可解释地返回候选记忆，不宣称候选就是事实结论。
- [x] 强化 Memory Agent 自主筛选：拿到候选后必须 read 关键页面，涉及事实必须核查 raw 证据。
- [x] 优化 `search_memory` 返回内容，增加 category、status、score、snippet、raw_refs 等信息，帮助 Memory Agent 自己判断候选价值。
- [x] 在 Memory Agent prompt 中明确：search 结果只是线索，不能直接当结论；active/conflicted/superseded/dormant 等状态必须被区别对待。
- [x] 保留 `MemoryReranker` 接口设计作为后续备用能力，只在非 Memory Agent 直接消费搜索结果、候选过多或评测证明排序不足时启用。
- [x] 如果后续启用 reranker，只允许对 TopN 候选重排，不能全量重排。
- [x] 讨论 graph recall：优先从 current/index/topic 开始逐层扩展，而不是只把 Markdown 页平铺搜索。
- [x] 词典质量专项：评估一个可分发的开源中文基础词典，确认许可证、体积和分词效果后固定到仓库或构建产物中。
- [x] 给词典入库增加最小校验：许可证记录、词条数量、加载耗时、二进制体积影响、典型记忆查询分词样例。

## Analyzer 方案定稿

第一版 Analyzer 使用：

```text
GSE 基础分词
+ 项目领域词典 domain.txt
+ CJK 2-gram 兜底
```

职责划分：

- GSE 负责中文基础分词。
- `domain.txt` 负责保护 NoCode、长期记忆、代码符号和产品概念中的高价值领域词。
- CJK 2-gram 负责兜底召回，避免词典漏词时完全搜不到。
- BM25 只基于 Analyzer 输出的 token 打分，不再自己做分词。

词典策略：

- 开发期可以从网络下载候选开源词典做评估，但不能在运行时联网下载。
- 词典来源必须固定版本，确认许可证后随代码或构建产物一起分发。
- 运行时只读取本地词典，不依赖网络下载。
- 第一版基础词典优先使用 GSE 自带或嵌入词典；如果召回评测证明不足，再补充一个固定版本的开源中文词典。
- 项目领域词典由仓库维护，第一版文件建议放在 `internal/resources/memory_dict/domain.txt`。
- 外部词典不能替代项目领域词典；领域词典仍然负责保护 Memory Agent、raw message、current.md、员工团队等产品概念。

第一批领域词：

```text
长期记忆
长期记忆系统
记忆系统
记忆图
记忆管理员
Memory Agent
current.md
当前头脑
raw message
原始消息
原始证据
message_id
read_raw_messages
search_memory
recall
Recall Impact Review
沉淀事实
可复用技能
记忆历程
记忆图谱
员工管理
公司通讯
团队会话
董事长办公室
模型配置
上下文压缩
```

建议落地文件：

```text
internal/memory/memory_analyzer.go
internal/memory/memory_analyzer_test.go
internal/resources/memory_dict/domain.txt
```

建议接口：

```go
type MemoryAnalyzer interface {
	Analyze(text string) []string
}
```

`search_memory` 调用链调整为：

```text
query -> Analyzer -> BM25 / embedding / 记忆治理分融合 -> 候选记忆页
```

Memory Agent 拿到候选后必须继续 `read` 关键页面、核查 raw evidence、判断 active/conflicted/superseded/archive，再输出 recall 结果。

## Graph Recall 流程定稿

第一版 recall 不把 Markdown 页简单平铺后直接下结论，而是按下面顺序逐层展开：

```text
memory/current.md
-> memory/index.md
-> topics/ 主题节点
-> facts / episodes / skills 具体节点
-> [[raw:msg_xxx]] 原始证据
```

执行约束：

- Memory Agent 收到 recall query 后，优先 `read memory/current.md` 和 `read memory/index.md`。
- 如果 current/index 给出明确线索，沿 `[[path/to/page.md]]` 链接继续 read topic、fact、episode 或 skill。
- 如果链接线索不足，再用 `search_memory` 生成候选。
- `search_memory` 只返回候选线索；Memory Agent 不能直接把 snippet 当事实结论。
- 命中 fact、conflicted、superseded、dormant 或 archive 相关内容时，必须区分状态。
- 涉及事实结论时，必须沿 `raw_refs` 或页面中的 `[[raw:msg_xxx]]` 调用 `read_raw_messages` 核查。
- 只有当记忆图没有足够线索时，才使用 `search_raw_messages` 回到原始消息归档找线索。

## Reranker 决策

第一版不默认引入额外模型 reranker，原因是 `search_memory` 当前只给 Memory Agent 使用，而 Memory Agent 本身会 read、查证据、判断状态。

保留 `MemoryReranker` 作为后续扩展点：

- 只在非 Memory Agent 直接消费搜索结果时启用。
- 只在候选过多、排序不足或评测证明需要时启用。
- 只允许对 TopN 候选重排，不能对全量 Markdown 或 raw archive 重排。

## 重型搜索服务决策

短期不引入 IK、Elasticsearch 或 OpenSearch。当前 Markdown 记忆规模和查询负载还不需要独立搜索服务，GSE + 领域词典 + BM25 + embedding cache 更轻、更容易内嵌发布。

只有当后续评测或真实使用证明出现以下问题时，才重新评估重型搜索：

- 单员工 Markdown 记忆页数量明显增大，文件扫描成为真实瓶颈。
- 需要跨大量 raw message 做复杂过滤和聚合。
- 本地 BM25 + embedding cache 的召回或延迟无法达标。

## 当前判断

- embedding 不能替代分词。embedding 负责语义相似度，分词负责关键词匹配、精确过滤和可解释召回。
- embedding cache 是后续语义召回必须先做的基础设施，否则搜索成本会随记忆规模线性增长。
- 关键词词典是可以接受的，因为记忆系统有明显领域词，人工维护一小批高价值词比引入重型搜索服务更稳。
- Analyzer 第一版采用 GSE 基础分词、项目领域词典和 CJK 2-gram 兜底，不在运行时下载词典。
- 短期不建议直接上 Elasticsearch/IK，除非 Markdown 记忆规模和查询性能先成为真实瓶颈。
- 当前架构下，Memory Agent 本身就是模型裁判，`search_memory` 不应重复引入默认模型 reranker；先让工具返回更好的候选和元数据，再由 Memory Agent 查证、筛选和总结。
