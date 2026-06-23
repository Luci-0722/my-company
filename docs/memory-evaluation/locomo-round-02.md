# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:11:23+08:00
- 结束时间：2026-06-23T21:13:02+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：3
- 总体准确率：2/3 66.67%
- multi-hop：0/1 0.00%
- temporal：2/2 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确给出了‘2023-05-07’，与标准答案‘7 May 2023’语义一致。
- 耗时：organize 52.3260975s / recall 12009ms / judge 1313ms

```markdown
## 回忆结果

Caroline 于 **2023-05-07** 参加了 LGBTQ 支持小组（她在 2023-05-08 的对话中提到"yesterday"）。

## 相关节点

- [[episodes/caroline-melanie-conversations.md]] — 会话 1 (2023-05-08)
- [[facts/caroline.md]]

## 证据

- [[raw:D1:3]] — Caroline 在 2023-05-08 的对话中说："I went to a LGBTQ support group yesterday and it was so powerful."
- [[raw:D1:5]] — Caroline 补充跨性别故事鼓舞人心，感到开心和感激。
- [[raw:D1:7]] — Caroline 说该支持小组让她感到被接纳、获得勇气。

## 不确定

无。证据充分，时间明确。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确给出了创作年份为2022年，与标准答案一致，并提供了合理的推理和证据。
- 耗时：organize 52.3260975s / recall 18575ms / judge 1491ms

```markdown
## 回忆结果

根据 Melanie 在 2023 年 5 月 8 日与 Caroline 的对话，她画的是一幅湖景日出（lake sunrise），创作时间是 **去年** —— 即 **2022 年**。没有更精确的月份或日期。

## 相关节点

- `memory/facts/melanie.md`（第 16 行误记为"日落画"，应更正为"日出画"）
- `memory/episodes/caroline-melanie-conversations.md`（会话 1）
- `memory/current.md`

## 证据

- `[[raw:D1:14]]` — Melanie 原话："Yeah, I painted that lake sunrise last year! It's special to me."
- 对话发生在 2023-05-08，"last year" 即 2022 年。

## 不确定

- 没有更具体的创作月份或日期。只知道是 **2022 年**，无法确定是年初还是年末。
- `memory/facts/melanie.md` 第 16 行写的是"日落画"，但 raw evidence 明确说是 "lake sunrise"，事实页面存在记录错误，需修正。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：0
- 理由：候选回答只提到了counseling and mental health，但标准答案包含Psychology和counseling certification两个领域，候选回答遗漏了Psychology部分，语义上不完整。
- 耗时：organize 52.3260975s / recall 10089ms / judge 3098ms

```markdown
## 回忆结果

Caroline 正在 pursuit **心理咨询与心理健康 (counseling and mental health)** 领域，方向聚焦于 **帮助跨性别群体 (working with transgender people)**。

## 相关节点

- [[facts/caroline.md]] — 职业方向
- [[episodes/caroline-melanie-conversations.md]] — 会话 1、4、5、7

## 证据

- `[[raw:D1:11]]` — Caroline 明确表示对 counseling / mental health 感兴趣，想支持有类似经历的人。
- `[[raw:D4:11]]` — 她持续研究 counseling and mental health 作为职业，希望帮助有相同经历的人。
- `[[raw:D4:13]]` — 她具体说明想与 trans people 合作，帮助他们接纳自我、支持心理健康；并参加了 LGBTQ+ counseling workshop。
- `[[raw:D5:3]]` — 她重申 counseling and mental health "is the way to go"。
- `[[raw:D7:5]]` — 最后一条会话中，她仍表示在 looking into counseling and mental health jobs。

## 不确定

无。Caroline 的职业/教育方向在多个独立会话中一致确认。
```