# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:07:33+08:00
- 结束时间：2026-06-23T21:09:30+08:00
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
- 理由：候选回答明确给出了2023年5月7日，与标准答案完全一致，且提供了合理的日期推算证据。
- 耗时：organize 1m9.353373417s / recall 11037ms / judge 1372ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日**（周日）参加了 LGBTQ 支持小组，并在次日与 Melanie 的对话中分享了感受。

## 相关节点

- `memory/episodes/caroline-melanie-conversations.md` — Session 1
- `memory/topics/caroline.md`

## 证据

- 2023年5月8日 13:56的对话中，Caroline 说："I went to a LGBTQ support group yesterday" [[raw:D1:3]]
- 同一 Session 的完整记录确认对话日期为 2023-05-08，因此支持小组在前一日（5月7日） [[raw:D1:1]] ～ [[raw:D1:18]]

## 不确定

无。原始消息明确给出了"yesterday"和对话日期，日期推算清晰。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确提到Melanie在2022年画了一幅湖上日出画作，与标准答案‘2022’一致。
- 耗时：organize 1m9.353373417s / recall 10531ms / judge 1268ms

```markdown
## 回忆结果

Melanie 在 **2022年** 画了一幅湖上日出画作。她在 2023年5月8日与 Caroline 的对话（Session 1）中提到："I painted that lake sunrise last year!"

## 相关节点

- `memory/facts/melanie-profile.md`（第20行）
- `memory/episodes/caroline-melanie-conversations.md`（第15行，Session 1 — 2023-05-08）

## 证据

- Melanie 画的是湖上日出（lake sunrise），创作于 **2022年**（对话中称"last year"）[[raw:D1:14]]

## 不确定

无。证据已直接回答。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：0
- 理由：候选回答未提及标准答案中的“Psychology”（心理学）领域，仅涉及咨询和心理健康，语义上不完整，缺失关键信息。
- 耗时：organize 1m9.353373417s / recall 12469ms / judge 5739ms

```markdown
## 回忆结果

Caroline 会追求 **心理咨询（counseling）和心理健康（mental health）** 领域的教育，细分方向聚焦于 **帮助跨性别者接纳自我和改善心理健康**。

从2023年5月到7月的七次对话中，她反复提及这一目标：最初表示 "keen on counseling or working in mental health"，随后持续研究该方向、参加 LGBTQ+ 心理咨询工作坊，并明确表示想专攻跨性别群体的心理支持。动因来自她自身从心理咨询和支持小组中获得的帮助，希望回馈社区。

## 相关节点

- [[facts/caroline-profile.md]] — 职业规划章节
- [[episodes/caroline-melanie-conversations.md]] — Session 1、4、6、7

## 证据

- [[raw:D1:11]] — "I'm keen on counseling or working in mental health - I'd love to support those with similar issues."
- [[raw:D4:11]] — "I've been looking into counseling and mental health as a career. I want to help people who have gone through the same things as me."
- [[raw:D4:13]] — "I'm thinking of working with trans people, helping them accept themselves and supporting their mental health." 并已参加 LGBTQ+ 心理咨询工作坊。
- [[raw:D4:15]] — 自身经历让她意识到心理咨询的重要性，希望为他人创造安全的空间。
- [[raw:D6:3]] — "I've been looking into counseling or mental health work more."
- [[raw:D7:7]] — "I started looking into counseling and mental health career options, so I could help other people on their own journeys."

## 不确定

无。Caroline 的教育/职业方向在多个对话 session 中一致且明确。
```