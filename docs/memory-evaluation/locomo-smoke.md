# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:03:26+08:00
- 结束时间：2026-06-23T21:04:57+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：1
- 总体准确率：1/1 100.00%
- temporal：1/1 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确给出了日期“2023年5月7日”，与标准答案“7 May 2023”完全一致。
- 耗时：organize 1m18.0458305s / recall 10304ms / judge 1745ms

```markdown
## 回忆结果

Caroline 在 **2023 年 5 月 7 日**参加了 LGBTQ 支持小组。

## 相关节点

- **episodes/session-1-2023-05-08.md** — 2023-05-08 的对话记录，包含 Caroline 提及前一日参加支持小组
- **facts/caroline-profile.md** — Caroline 个人档案，包含参加 LGBTQ 支持小组的事实

## 证据

- Caroline 在 2023 年 5 月 8 日的对话中说："I went to a LGBTQ support group yesterday" [[raw:D1:3]]
- 跨性别故事让她深受鼓舞 [[raw:D1:5]]
- 该支持小组让她感到被接纳，获得了接纳自己的勇气 [[raw:D1:7]]

## 不确定

无。证据清晰且一致，时间点直接由原始消息确认。
```