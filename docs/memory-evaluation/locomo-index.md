# LoCoMo 评测索引

| 报告 | 状态 | 总体准确率 | 较上一完成报告 | run_id | git_commit | dataset_sha256 | 错误 | 平均总耗时 | multi-hop | open-domain | single-hop | temporal |
| --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| docs/memory-evaluation/locomo-round-29.md | 完成 | 90/100 90.00% | - | - | - | - | - | - | 12/16 75.00% | 16/16 100.00% | 20/24 83.33% | 42/44 95.45% |
| docs/memory-evaluation/locomo-round-30.md | 完成 | 96/100 96.00% | +6.00pp | - | - | - | - | - | 16/16 100.00% (+25.00pp) | 15/16 93.75% (-6.25pp) | 23/24 95.83% (+12.50pp) | 42/44 95.45% (+0.00pp) |
| docs/memory-evaluation/locomo-rerun-failures-newkey.md | 预检失败 | 0/0 0.00% | - | locomo-20260623T224733.662277000Z | ec16a14d | 79fa87e90f04 | 0 | 0s | - | - | - | - |

## 当前优化焦点

- 最新完成报告：docs/memory-evaluation/locomo-round-30.md
- 总体差距：4.00pp 到 100%
- 最低分类：open-domain，15/16 93.75%，差距 6.25pp

## 当前失败焦点

- 失败清单：docs/memory-evaluation/locomo-round-30-failures.md
- 来源报告：docs/memory-evaluation/locomo-round-30.md
- 失败题数：4
- 失败分类：temporal 2，open-domain 1，single-hop 1
- 优先复测分类：temporal（2 题）
