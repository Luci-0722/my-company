# LoCoMo 评测索引

| 报告 | 状态 | 总体准确率 | 较上一完成报告 | run_id | git_commit | dataset_sha256 | 错误 | 平均总耗时 | multi-hop | open-domain | single-hop | temporal |
| --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| docs/memory-evaluation/locomo-round-32.md | 完成 | 91/98 92.86% | - | locomo-20260624T032344.364379000Z | 2cdd6dc0 | 79fa87e90f04 | 0 | 1m0.132665991s | 5/5 100.00% | 54/58 93.10% | 9/10 90.00% | 19/20 95.00% |
| docs/memory-evaluation/locomo-round-33.md | 完成 | 96/98 97.96% | +5.10pp | locomo-20260624T045257.801801000Z | 6c79b19e | 79fa87e90f04 | 0 | 1m5.203057738s | 5/5 100.00% (+0.00pp) | 58/58 100.00% (+6.90pp) | 10/10 100.00% (+10.00pp) | 18/20 90.00% (-5.00pp) |
| docs/memory-evaluation/locomo-rerun-round-32-failures-after-followup-and-judge-rules.md | 复测完成 | 7/7 100.00% | +2.04pp | locomo-20260624T043353.264356000Z | c112b17f | 79fa87e90f04 | 0 | 1m1.165892279s | - | 4/4 100.00% | 1/1 100.00% | 1/1 100.00% |
| docs/memory-evaluation/locomo-rerun-round-33-date-failures-after-time-rules.md | 复测完成 | 2/2 100.00% | +2.04pp | locomo-20260624T052541.012016000Z | 6c79b19e | 79fa87e90f04 | 0 | 54.523209646s | - | - | - | 2/2 100.00% |

## 当前优化焦点

- 最新完成报告：docs/memory-evaluation/locomo-round-33.md
- 总体差距：2.04pp 到 100%
- 最低分类：temporal，18/20 90.00%，差距 10.00pp

## 当前失败焦点

- 失败清单：docs/memory-evaluation/locomo-round-33-failures.md
- 来源报告：docs/memory-evaluation/locomo-round-33.md
- 失败题数：2
- 失败模式：其他 2
- 首要建议动作：人工检查失败条目并补充更细的模式规则。
- 已通过复测题目：2
- 失败分类：temporal 2
- 剩余失败分类：无

### 下一步推荐主评测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=10 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=10 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=10 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-round-34.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```
