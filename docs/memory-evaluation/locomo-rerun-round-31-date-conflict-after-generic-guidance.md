# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T11:12:44+08:00
- 结束时间：2026-06-24T11:14:03+08:00
- run_id：locomo-20260624T031244.157979000Z
- git_commit：0855dd6c
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-41
- question_regex：What type of workout class did Maria start doing in December 2023\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 总体准确率：1/1 100.00%
- 运行错误：0
- 平均 organize：54.560577s
- 平均 recall：12608ms
- 平均 judge：12333ms
- 平均总耗时：1m19.501577s
- open-domain：1/1 100.00%

## QA 明细

### 01 What type of workout class did Maria start doing in December 2023?

- 样本：conv-41
- 类型：open-domain
- 标准答案：aerial yoga
- 证据：D1:3
- 证据原文：
  - D1:3：[11:01 am on 17 December, 2022 session_1] Maria：Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?
- judge：1
- 理由：gold_conflict: 标准答案说2023年12月开始aerial yoga，但证据原文显示Maria在2022年12月17日开始aerial yoga。候选回答正确指出无2023年12月记录，符合证据原文。
- 耗时：organize 54.560577s / recall 12608ms / judge 12333ms

```markdown
## 回忆结果

记忆图中没有 Maria 在 **2023年12月** 开始任何 workout class 的记录。现有数据仅覆盖 2022年12月至2023年2月的对话，其中 Maria 在 **2022年12月17日** 提到刚刚开始做 **空中瑜伽（aerial yoga）**，但这不是 2023年12月的事件。

## 相关节点

- `memory/facts/maria-profile.md` — Maria 人物档案，记录兴趣包括 aerial yoga
- `memory/episodes/maria-john-session-1.md` — 2022-12-17 会话，Maria 提及开始 aerial yoga

## 证据

Maria 在 2022年12月17日（非 2023年12月）说：「Just started doing aerial yoga, it's great.」[[raw:D1:3]]

## 不确定

记忆图和原始消息归档中均无任何关于 Maria 在 **2023年12月** 开始 workout class 的线索。无法确认她在该月开始了哪种 workout class。
```