# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T11:19:02+08:00
- 结束时间：2026-06-24T11:20:56+08:00
- run_id：locomo-20260624T031902.954008000Z
- git_commit：0855dd6c
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-30
- question_regex：What do the dancers in the photo represent\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 总体准确率：1/1 100.00%
- 运行错误：0
- 平均 organize：46.63517275s
- 平均 recall：61639ms
- 平均 judge：4902ms
- 平均总耗时：1m53.17617275s
- open-domain：1/1 100.00%

## QA 明细

### 01 What do the dancers in the photo represent?

- 样本：conv-30
- 类型：open-domain
- 标准答案：They are performing at the festival
- 证据：D1:25
- 证据原文：
  - D1:25：[4:04 pm on 20 January, 2023 session_1] Gina：Wow, it looks awesome! Are they yours at the festival? They're so graceful!
- judge：1
- 理由：标准答案与证据原文冲突（标准答案说'正在节日表演'，但证据原文表明舞者在排练，候选回答正确描述了排练和准备参加节日表演，符合证据原文，因此判1分，并注明gold_conflict。
- 耗时：organize 46.63517275s / recall 61639ms / judge 4902ms

```markdown
## 回忆结果

The photo shows Jon's dance crew — a group of dancers in white dresses on a stage — who are rehearsing choreography for an upcoming festival performance. They represent Jon's dance group's dedication, teamwork, and preparation to perform at a nearby festival.

## 相关节点

- `memory/facts/jon-profile.md`
- `memory/episodes/gina-jon-story-2023.md`

## 证据

- [[raw:D1:24]] — Jon: "I rehearsed with a small group of dancers after work… Finishing up choreography to perform at a nearby festival next month." 图片描述：a photo of a group of dancers in white dresses on a stage.
- [[raw:D1:16]] — Jon: "my dance crew took home first in a local comp last year… I'm super keen to spread that intensity with other peeps."
- [[raw:D1:25]] — Gina: "Are they yours at the festival? They're so graceful!"

## 不确定

If the query refers to the photo of a woman in a tutu ([[raw:D5:16]]), that dancer represents freedom and self-expression — "dance gives me an escape to be myself" — rather than a group performance context. The photo cannot be disambiguated without the preceding conversation context.
```