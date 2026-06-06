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
- [ ] 评估是否需要 IK/Elasticsearch/OpenSearch；默认不引入重型搜索服务，除非数据规模证明有必要。
- [x] 为 Markdown 记忆页实现 embedding 缓存，避免每次搜索都重新向量化全部文件。
- [x] 为 raw message 搜索实现 embedding 缓存，按 message_id 和内容 hash 判定是否复用。
- [x] 为 query embedding 设计短期缓存，按 normalized query、模型和维度缓存。
- [x] 明确 embedding cache 的存储位置，优先复用 SQLite。
- [x] 设计 embedding cache 表结构，至少包含 conversation_id、agent_id、source_type、source_key、content_hash、model、dimensions、vector、updated_at。
- [x] 给 embedding cache 加失效规则：内容 hash 变化、模型变化、维度变化时重新生成。
- [x] 给 embedding scorer 增加批量补齐逻辑，只请求缺失或过期的向量。
- [ ] 增加搜索指标测试，覆盖关键词召回、语义召回、过期记忆过滤、冲突记忆召回。
- [x] 重新确认 reranker 的定位：当前 `search_memory` 是 Memory Agent 的工具，第一阶段不默认引入额外模型 reranker。
- [x] 把 `search_memory` 定位为候选生成器，只负责高召回、低成本、可解释地返回候选记忆，不宣称候选就是事实结论。
- [x] 强化 Memory Agent 自主筛选：拿到候选后必须 read 关键页面，涉及事实必须核查 raw 证据。
- [x] 优化 `search_memory` 返回内容，增加 category、status、score、snippet、raw_refs 等信息，帮助 Memory Agent 自己判断候选价值。
- [x] 在 Memory Agent prompt 中明确：search 结果只是线索，不能直接当结论；active/conflicted/superseded/dormant 等状态必须被区别对待。
- [ ] 保留 `MemoryReranker` 接口设计作为后续备用能力，只在非 Memory Agent 直接消费搜索结果、候选过多或评测证明排序不足时启用。
- [ ] 如果后续启用 reranker，只允许对 TopN 候选重排，不能全量重排。
- [ ] 讨论 graph recall：优先从 current/index/topic 开始逐层扩展，而不是只把 Markdown 页平铺搜索。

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

- 开发期选定并固定词典来源，确认许可证后随代码或构建产物一起分发。
- 运行时只读取本地词典，不依赖网络下载。
- 基础词典优先使用 GSE 自带或嵌入词典。
- 项目领域词典由仓库维护，第一版文件建议放在 `internal/resources/memory_dict/domain.txt`。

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
internal/runtime/memory_analyzer.go
internal/runtime/memory_analyzer_test.go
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

## 当前判断

- embedding 不能替代分词。embedding 负责语义相似度，分词负责关键词匹配、精确过滤和可解释召回。
- embedding cache 是后续语义召回必须先做的基础设施，否则搜索成本会随记忆规模线性增长。
- 关键词词典是可以接受的，因为记忆系统有明显领域词，人工维护一小批高价值词比引入重型搜索服务更稳。
- Analyzer 第一版采用 GSE 基础分词、项目领域词典和 CJK 2-gram 兜底，不在运行时下载词典。
- 短期不建议直接上 Elasticsearch/IK，除非 Markdown 记忆规模和查询性能先成为真实瓶颈。
- 当前架构下，Memory Agent 本身就是模型裁判，`search_memory` 不应重复引入默认模型 reranker；先让工具返回更好的候选和元数据，再由 Memory Agent 查证、筛选和总结。
