# embedding 缓存命中率评测

## 方法

- 使用确定性的 fake embedding client，不访问外部 API。
- 通过真实 `EmbeddingMemorySearchScorer` 和 `MemoryEmbeddingCache` 接口评测 query 与 Markdown 文档向量缓存。
- 每轮输入数量 = 1 个 query + N 个 Markdown 文档。
- warm 阶段填充缓存；repeat 阶段复用完全相同 query 和文档；changed 阶段只修改 1 个文档内容。

## 结果

- 文档数量：100

| 阶段 | 输入数量 | cache hits | cache misses | hit rate | embedding 请求输入数 | 耗时 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| warm | 101 | 0 | 101 | 0.00 | 101 | 172µs |
| repeat | 101 | 101 | 0 | 1.00 | 0 | 175µs |
| changed | 101 | 100 | 1 | 0.99 | 1 | 168µs |

## 结论

- repeat 阶段命中率应为 1.00，证明相同 query 和 Markdown 文档不会重复向量化。
- changed 阶段只应 miss 变更文档，其余 query 和未变更文档继续复用缓存。
