# 记忆搜索规模性能评测

## 方法

- 生成确定性的 Markdown 记忆页集合，其中 1 个目标 fact 页和其余干扰页。
- 使用真实 `search_memory` 工具路径，覆盖目录扫描、Markdown 读取、BM25 排序、治理过滤和结果渲染。
- 当前评测不接入外部 embedding scorer，结果代表本地 BM25 + analyzer + governance 的基线性能。

## 结果

| 记忆页数 | 迭代次数 | 命中率 | 冷启动 search | search p50 | search p95 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 100 个 Markdown 记忆页 | 20 | 1.00 | 17.392ms | 12.173ms | 13.39ms |
| 1000 个 Markdown 记忆页 | 20 | 1.00 | 120.048ms | 123.666ms | 126.228ms |

## 结论

- 该报告用于补齐 100/1000 个 Markdown 记忆页下的检索延迟指标。
- 如果后续接入 embedding scorer，应单独增加包含 embedding cache 命中率的规模评测。
