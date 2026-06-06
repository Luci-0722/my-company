# 记忆搜索词典评估记录

## 结论

第一版不再额外下载外部中文基础词典，继续使用 `github.com/go-ego/gse v1.0.2` 的嵌入中文词典作为基础分词来源，并叠加仓库内维护的领域词典 `internal/resources/memory_dict/domain.txt`。

原因：

- GSE 已经通过 Go module 固定版本和校验和，运行时不需要联网下载词典。
- GSE 包本身使用 Apache-2.0 许可证。
- GSE 嵌入简体、繁体、IDF 和停用词数据，规模足够覆盖第一版中文基础分词。
- 项目领域词典仍然单独维护，用来保护 Memory Agent、current.md、raw message、recall、员工团队等产品概念。
- 额外引入第三方大词典前必须先确认许可证和体积收益；当前召回评测还没有证明需要引入重型外部词典。

## 词典来源

当前基础词典来自 Go 依赖：

```text
module: github.com/go-ego/gse
version: v1.0.2
license: Apache-2.0
checksum: go.sum 固定
runtime network: 不需要
```

本地模块检查到的嵌入词典文件：

```text
data/dict/zh/s_1.txt           352279 行，约 4.9 MB
data/dict/zh/t_1.txt           236754 行，约 3.4 MB
data/dict/zh/idf.txt           270131 行，约 5.9 MB
data/dict/zh/stop_tokens.txt     1161 行
```

GSE 的 data README 说明部分 `dict/zh` 数据来自 `fxsjy/jieba`，并提到 `GuocaiL/nlp_corpus`。公开页面显示 jieba 使用 MIT License；`GuocaiL/nlp_corpus` 页面没有明确 LICENSE，因此短期不直接把该仓库作为新的外部词典来源。

## 入库校验

第一版校验落在 `internal/memory/memory_analyzer_test.go`：

- Analyzer 初始化耗时不能超过 10 秒。
- GSE 嵌入词典必须成功加载，词条数至少 100000。
- 项目领域词典词条数至少 20。
- 典型查询必须保住 `Memory Agent`、`current.md`、`记忆图`、`raw message`、`橙子` 这些关键 token。

## 后续触发条件

只有当评测或真实使用出现下面问题时，才重新评估外部基础词典：

- 中文普通词召回率明显低于目标。
- CJK 2-gram 兜底带来过多噪声，导致精度下降。
- GSE 嵌入词典初始化或二进制体积不可接受。
- 需要行业专有名词，而领域词典维护成本开始过高。

如果触发，需要先做许可证确认，再把候选词典、版本、下载地址、处理脚本、体积影响和样例分词结果一起入库。
