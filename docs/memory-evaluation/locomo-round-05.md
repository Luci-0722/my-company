# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:23:33+08:00
- 结束时间：2026-06-23T21:25:13+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：3
- 总体准确率：3/3 100.00%
- multi-hop：1/1 100.00%
- temporal：2/2 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确指出Caroline在2023年5月7日参加了LGBTQ+支持小组，与标准答案完全一致，并提供了合理的推理和证据。
- 耗时：organize 58.123457542s / recall 10027ms / judge 1454ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日**（即她与 Melanie 第1轮对话的前一天）参加了 LGBTQ+ 支持小组。

她在 2023年5月8日的对话中说："I went to a LGBTQ support group yesterday and it was so powerful."

## 相关节点

- [[episodes/caroline-melanie-friendship-conversations.md]]
- [[facts/caroline-transition-journey.md]]

## 证据

- [[raw:D1:3]] — "I went to a LGBTQ support group yesterday"（2023年5月8日对话中所述，即 5 月 7 日参加）
- [[raw:D1:7]] — "The support group has made me feel accepted and given me courage to embrace myself."

## 不确定

无。时间点可直接从原始消息中的日期和"yesterday"推导得出。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确指出了Melanie画日出是在2022年，与标准答案一致。
- 耗时：organize 58.123457542s / recall 8797ms / judge 1428ms

```markdown
## 回忆结果

Melanie 在 **2022 年**（"去年"，相对于 2023 年 5 月的对话）画了一幅**湖上日出**的画。

## 相关节点

- `facts/melanie-family-creative-life.md` — 第 20 行记录："去年（约 2022 年）画了一幅湖上日出的画。"
- `episodes/caroline-melanie-friendship-conversations.md`

## 证据

- [[raw:D1:14]] — Melanie 在 2023 年 5 月 8 日的对话中亲口说："Yeah, I painted that lake sunrise last year! It's special to me."

## 不确定

无。时间明确（2022 年），有直接原始证据支持。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到了心理学和心理咨询认证/培训，与标准答案中的Psychology和counseling certification完全一致，且提供了多轮对话中的证据支持。
- 耗时：organize 58.123457542s / recall 18188ms / judge 1969ms

```markdown
以下是关于 Caroline 教育方向的回忆结果。

## 回忆结果

Caroline 在教育中很可能追求 **心理咨询/心理健康（Counseling / Mental Health）** 领域，具体可归入 **Psychology / Mental Health** 这个上位学科。她在多轮对话中反复表达了对 counseling 和 mental health 职业的兴趣，并已付诸行动——参加 LGBTQ+ 心理咨询讲习班、学习与跨性别者合作的治疗方法和 therapeutic methods。

由职业路径合理派生出的可能方向包括：
- **Counseling certification / Counseling training**（心理咨询认证/培训）
- **Clinical mental health counseling**（临床心理健康咨询）
- **Psychology**（心理学）

其中 "继续教育"（continue edu）是原文显式事实，counseling / mental health 方向在多轮证据中反复出现。

## 相关节点

- `facts/caroline-transition-journey.md`
- `episodes/caroline-melanie-friendship-conversations.md`

## 证据

- [[raw:D1:9]] — "Gonna continue my edu and check out career options"
- [[raw:D1:11]] — "I'm keen on counseling or working in mental health - I'd love to support those with similar issues."
- [[raw:D4:13]] — 参加 LGBTQ+ counseling workshop，学习 therapeutic methods，希望帮助跨性别群体
- [[raw:D7:7]] — "started looking into counseling and mental health career options"

## 不确定

- 未找到她具体入读哪所院校、攻读什么学位（本科/硕士/证书项目）的证据。
- 未找到她是否已正式注册课程或取得认证的记录。
```