# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:16:26+08:00
- 结束时间：2026-06-23T21:18:10+08:00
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
- 理由：候选回答明确给出了日期'2023年5月7日'，与标准答案'7 May 2023'一致，且提供了合理证据，正确回答了问题。
- 耗时：organize 1m3.360058583s / recall 7048ms / judge 1981ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日**（周日）去参加了 LGBTQ support group。她在次日的对话中说道："I went to a LGBTQ support group yesterday and it was so powerful."

## 相关节点

- `episodes/friendship-caroline-melanie.md`
- `facts/caroline-profile.md`

## 证据

- [[raw:D1:3]] — Caroline: "I went to a LGBTQ support group yesterday"（2023年5月8日 session_1）

## 不确定

无。时间点和事件均直接从原始消息确认。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确提到Melanie在2022年画了湖上日出，与标准答案一致。
- 耗时：organize 1m3.360058583s / recall 11042ms / judge 1211ms

```markdown
## 回忆结果

Melanie 在 2022 年画了一幅**湖上日出（lake sunrise）**画作。她在 2023年5月8日 与 Caroline 的对话中提及这幅画，说那是"去年"画的。

## 相关节点

- `memory/facts/melanie-profile.md` — 第13行：绘画（湖上日出）
- `memory/episodes/friendship-caroline-melanie.md` — 会话 1，2023年5月8日

## 证据

- `[[raw:D1:14]]` — Melanie 原话："Yeah, I painted that lake sunrise last year! It's special to me."

## 不确定

无。证据直接回答了问题。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：0
- 理由：候选回答未提及标准答案中的“Psychology”，只部分覆盖了“counseling”相关内容，缺少关键领域，语义上不完整。
- 耗时：organize 1m3.360058583s / recall 15735ms / judge 2763ms

```markdown
## 回忆结果

基于 Caroline 在 2023 年 5 月至 7 月期间的多次自我表述，她很可能在教育中追求以下领域：

1. **Counseling（心理咨询）** — 她反复提到对 counseling 工作的热情，参加了 LGBTQ+ counseling workshop，并研究不同的 therapeutic methods（疗法）。[[raw:D1:11]] [[raw:D4:13]] [[raw:D7:5]]
2. **Mental Health（心理健康）** — 她想专注于帮助跨性别者和 LGBTQ+ 群体的心理健康支持，并持续关注 mental health 方向的职业。[[raw:D1:11]] [[raw:D4:13]] [[raw:D7:5]]
3. **LGBTQ+ Advocacy / Social Work（LGBTQ+ 倡导与社会工作）** — 她出席跨性别会议和 LGBTQ 会议，在学校演讲分享跨性别经历，倡导权益，这些方向与 counseling 深度交织。[[raw:D3:1]] [[raw:D5:13]] [[raw:D7:1]]

综合判断：Caroline 的教育方向将围绕 **Counseling / Mental Health**，并专门面向 **transgender 和 LGBTQ+ 群体**，可能同时涉及 advocacy 或 social work 相关学习。

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/episodes/friendship-caroline-melanie.md`

## 证据

- [[raw:D1:11]] — Caroline："I'm keen on counseling or working in mental health — I'd love to support those with similar issues."
- [[raw:D4:13]] — Caroline 参加 LGBTQ+ counseling workshop，想帮助跨性别者接纳自己和维护心理健康。
- [[raw:D7:5]] — Caroline："I'm still looking into counseling and mental health jobs."
- [[raw:D3:1]] — Caroline 在学校演讲跨性别旅程，鼓励学生参与 LGBTQ 社区。
- [[raw:D5:13]] — Caroline 计划参加跨性别会议，了解更多 advocacy 知识。
- [[raw:D7:1]] — Caroline 参加 LGBTQ 会议，坚定了为跨性别权益发声的决心。

## 不确定

未找到 Caroline 提及具体学位名称（如心理学本科、社会工作硕士等）或计划入读哪所学校的原始证据。目前依据的是她反复表达的 **职业兴趣方向**，而非已注册的学术项目。
```