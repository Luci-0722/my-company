# LoCoMo 评测索引

| 报告 | 状态 | 总体准确率 | 较上一完成报告 | run_id | git_commit | dataset_sha256 | 错误 | 平均总耗时 | multi-hop | open-domain | single-hop | temporal |
| --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| docs/memory-evaluation/locomo-round-32.md | 完成 | 91/98 92.86% | - | locomo-20260624T032344.364379000Z | 2cdd6dc0 | 79fa87e90f04 | 0 | 1m0.132665991s | 5/5 100.00% | 54/58 93.10% | 9/10 90.00% | 19/20 95.00% |
| docs/memory-evaluation/locomo-round-33.md | 完成 | 96/98 97.96% | +5.10pp | locomo-20260624T045257.801801000Z | 6c79b19e | 79fa87e90f04 | 0 | 1m5.203057738s | 5/5 100.00% (+0.00pp) | 58/58 100.00% (+6.90pp) | 10/10 100.00% (+10.00pp) | 18/20 90.00% (-5.00pp) |
| docs/memory-evaluation/locomo-round-34.md | 完成 | 97/98 98.98% | +1.02pp | locomo-20260624T052837.289895000Z | 00535cb3 | 79fa87e90f04 | 0 | 1m2.857189368s | 5/5 100.00% (+0.00pp) | 58/58 100.00% (+0.00pp) | 10/10 100.00% (+0.00pp) | 19/20 95.00% (+5.00pp) |
| docs/memory-evaluation/locomo-round-35.md | 完成 | 97/98 98.98% | +0.00pp | locomo-20260624T060401.565181000Z | 5d2314c9 | 79fa87e90f04 | 0 | 1m4.641662495s | 5/5 100.00% (+0.00pp) | 57/58 98.28% (-1.72pp) | 10/10 100.00% (+0.00pp) | 20/20 100.00% (+5.00pp) |
| docs/memory-evaluation/locomo-rerun-round-34-sam-season-event-after-event-centric-answer.md | 复测完成 | 1/1 100.00% | +1.02pp | locomo-20260624T060031.850653000Z | 00535cb3 | 79fa87e90f04 | 0 | 1m27.302914875s | - | - | - | 1/1 100.00% |

## 当前优化焦点

- 最新完成报告：docs/memory-evaluation/locomo-round-35.md
- 总体差距：1.02pp 到 100%
- 最低分类：open-domain，57/58 98.28%，差距 1.72pp

## 当前失败焦点

- 失败清单：docs/memory-evaluation/locomo-round-35-failures.md
- 来源报告：docs/memory-evaluation/locomo-round-35.md
- 失败题数：1
- 失败模式：答案遗漏 1
- 首要建议动作：扩展召回线索并强制补全清单项。
- 首要条目建议：读取命中 raw 的 adjacent_message_ids，并补全证据原文中的具体项。
- 失败分类：open-domain 1
- 优先复测分类：open-domain（1 题）

### 下一步推荐复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ did\ Calvin\ receive\ as\ a\ gift\ from\ another\ artist\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-35-failures-next-open-domain.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```
