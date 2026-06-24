# LoCoMo 评测索引

| 报告 | 状态 | 总体准确率 | 较上一完成报告 | run_id | git_commit | dataset_sha256 | 错误 | 平均总耗时 | multi-hop | open-domain | single-hop | temporal |
| --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| docs/memory-evaluation/locomo-round-26.md | 完成 | 92/100 92.00% | - | - | - | - | - | - | 13/15 86.67% | 2/2 100.00% | 27/28 96.43% | 50/55 90.91% |
| docs/memory-evaluation/locomo-round-27.md | 完成 | 98/100 98.00% | +6.00pp | - | - | - | - | - | 14/15 93.33% (+6.66pp) | 2/2 100.00% (+0.00pp) | 27/28 96.43% (+0.00pp) | 55/55 100.00% (+9.09pp) |
| docs/memory-evaluation/locomo-round-29.md | 完成 | 90/100 90.00% | -8.00pp | - | - | - | - | - | 12/16 75.00% (-18.33pp) | 16/16 100.00% (+0.00pp) | 20/24 83.33% (-13.10pp) | 42/44 95.45% (-4.55pp) |
| docs/memory-evaluation/locomo-round-30.md | 完成 | 96/100 96.00% | +6.00pp | - | - | - | - | - | 16/16 100.00% (+25.00pp) | 15/16 93.75% (-6.25pp) | 23/24 95.83% (+12.50pp) | 42/44 95.45% (+0.00pp) |
| docs/memory-evaluation/locomo-rerun-failures-newkey.md | 预检失败 | 0/0 0.00% | - | locomo-20260623T224733.662277000Z | ec16a14d | 79fa87e90f04 | 0 | 0s | - | - | - | - |
| docs/memory-evaluation/locomo-rerun-failures-single-hop.md | 复测完成 | 1/1 100.00% | +4.00pp | locomo-20260624T021903.826034000Z | 5ef5fff8 | 79fa87e90f04 | 0 | 1m28.716899166s | - | - | 1/1 100.00% | - |
| docs/memory-evaluation/locomo-rerun-failures-temporal.md | 预检失败 | 0/0 0.00% | - | locomo-20260624T010042.296311000Z | bf51de31 | 79fa87e90f04 | 0 | 0s | - | - | - | - |
| docs/memory-evaluation/locomo-rerun-three-failures-after-guard.md | 复测完成 | 3/3 100.00% | +4.00pp | locomo-20260624T020748.084227000Z | 1a039f99 | 79fa87e90f04 | 0 | 1m9.059056694s | - | 1/1 100.00% | - | 2/2 100.00% |

## 当前运行问题

- 最近预检失败：docs/memory-evaluation/locomo-rerun-failures-temporal.md
- 性质：API 或模型配置问题，不计入 LoCoMo 准确率。
- 原因：模型预检失败：LoCoMo 模型预检失败：openai request failed: status=402 body={"error":{"message":"Insufficient Balance","type":"unknown_error","param":null,"code":"invalid_request_error"}}

## 当前优化焦点

- 最新完成报告：docs/memory-evaluation/locomo-round-30.md
- 总体差距：4.00pp 到 100%
- 最低分类：open-domain，15/16 93.75%，差距 6.25pp

## 当前失败焦点

- 失败清单：docs/memory-evaluation/locomo-round-30-failures.md
- 来源报告：docs/memory-evaluation/locomo-round-30.md
- 失败题数：4
- 失败模式：答案遗漏 2，答案不收敛 1，证据矛盾 1
- 首要建议动作：扩展召回线索并强制补全清单项。
- 已通过复测分类：single-hop
- 已通过复测题目：4
- 失败分类：temporal 2，open-domain 1，single-hop 1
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
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-round-31.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```
