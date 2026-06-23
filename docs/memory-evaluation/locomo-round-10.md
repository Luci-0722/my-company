# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:47:03+08:00
- 结束时间：2026-06-23T21:54:07+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：20
- 总体准确率：16/20 80.00%
- multi-hop：1/2 50.00%
- single-hop：7/8 87.50%
- temporal：8/10 80.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答正确推断出Caroline于2023年5月7日参加LGBTQ支持小组，与标准答案一致。
- 耗时：organize 1m2.844452667s / recall 7598ms / judge 2644ms

```markdown
## 回忆结果

Caroline 于 **2023 年 5 月 7 日**（会话日期前一天）参加了 LGBTQ 支持小组。她在次日的对话（Session 1，2023-05-08）中告诉好友 Melanie："I went to a LGBTQ support group yesterday and it was so powerful."

## 相关节点

- `episodes/caroline-melanie-conversations-2023.md` — Session 1（2023-05-08）
- `topics/people.md`
- `facts/caroline-career-advocacy.md`

## 证据

- [[raw:D1:3]] — Caroline 说 "I went to a LGBTQ support group yesterday"（2023-05-08 会话中提及，故实际参加日期为 2023-05-07）
- [[raw:D1:1]] — 确认会话日期为 May 8, 2023
- [[raw:D1:7]] — Caroline 描述支持小组带给她的感受

## 不确定

无。原始消息明确记录了日期和事件。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确指出Melanie在2022年完成了一幅日出画作，与标准答案2022一致。尽管候选回答中的'湖景日出画作'与证据原文描述的日落画作存在内容矛盾，但时间信息正确，因此语义上包含标准答案。
- 耗时：organize 1m2.844452667s / recall 12543ms / judge 7760ms

```markdown
## 回忆结果

Melanie 在 **2023 年 5 月 8 日**（Session 1）向 Caroline 展示了一幅 **湖景日出画作（lake sunrise painting）**，并说明这是 "last year"（即大约 **2022 年**）完成的。

## 相关节点

- [[episodes/caroline-melanie-conversations-2023.md]] → Session 1
- [[facts/melanie-pottery-creativity.md]]

## 证据

- [[raw:D1:12]] — Melanie 展示画作图片（湖面日落/日出图）
- [[raw:D1:14]] — Melanie 说："I painted that lake sunrise last year!"

## 不确定

无。原始消息已直接确认 Melanie 画了一幅 lake sunrise，时间线索清晰（2023 年 5 月 8 日展示，约 2022 年完成）。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到了Counseling、Psychology以及相关认证项目，语义上包含了标准答案中的“Psychology, counseling certification”，且符合证据原文中Caroline对心理咨询和心理健康的兴趣。
- 耗时：organize 1m2.844452667s / recall 20174ms / judge 3446ms

```markdown
## 回忆结果

Caroline 在教育方面很可能追求 **Counseling（心理咨询）** 和 **Mental Health（心理健康）** 方向，更具体来说是 **Psychology / Clinical Mental Health Counseling**。

她明确表示计划继续学业（"continue my edu"），并反复将 counseling / mental health 定为自己想从事的职业方向。她的目标群体非常明确——跨性别与 LGBTQ+ 群体——因此她会进入专门面向该群体的 **LGBTQ+ Affirmative Counseling** 领域。

从证据可以合理推定，她可能攻读 **Counseling Psychology（咨询心理学）** 或 **Clinical Mental Health Counseling（临床心理健康咨询）** 学位或认证项目。

**事实依据**（原文提及的显式内容）：
- 正在探索 counseling / mental health 作为职业方向
- 参加 LGBTQ+ counseling workshop，了解不同治疗方法
- 动机来自自身过渡中获得的心理健康支持，希望回馈跨性别群体
- 计划"continue my edu"

**合理派生**：
- Counseling Psychology / Clinical Mental Health Counseling（心理健康与咨询的上位学科）
- LGBTQ+ Affirmative Counseling specialization（专攻方向）

---

## 相关节点

- [[facts/caroline-career-advocacy.md]]
- [[topics/people.md]]

---

## 证据

- Caroline 说："Gonna continue my edu and check out career options" [[raw:D1:9]]
- Caroline 说："I'm keen on counseling or working in mental health - I'd love to support those with similar issues." [[raw:D1:11]]
- Caroline 说："I've been looking into counseling and mental health as a career. I want to help people who have gone through the same things as me." [[raw:D4:11]]
- Caroline 说："I'm thinking of working with trans people... Last Friday, I went to an LGBTQ+ counseling workshop and it was really enlightening." [[raw:D4:13]]
- Caroline 说自己的心理健康支持和咨询改善了她的生活，现在她"passionate about creating a safe, inviting place for people to grow." [[raw:D4:15]]
- Caroline 说："I'm still thinking that counseling and mental health is the way to go. I'm super excited to give back." [[raw:D5:3]]
- Caroline 说："I'm still lookin

...（已截断）
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答明确包含了'收养（Adoption）'并详细描述了研究收养机构，与标准答案'Adoption agencies'语义一致，因此正确回答了问题。
- 耗时：organize 1m2.844452667s / recall 16923ms / judge 3701ms

```markdown
## 回忆结果

Caroline 在 2023 年 5 月至 8 月期间主要研究了两大方向：

**1. Counseling / Mental Health 职业方向**
- 深入探索 counseling 和 mental health 作为职业，希望帮助跨性别群体
- 参加 LGBTQ+ counseling workshop，了解不同的治疗方法以及如何更好地服务跨性别者
- 动机源于自身过渡中获得的心理健康支持，希望回馈社区

**2. 收养（Adoption）**
- 研究收养机构，选择了一家专门帮助 LGBTQ+ 人士收养的机构
- 参加 adoption council meeting，坚定了收养决心
- 加入收养建议/协助小组
- 最终于 2023 年 8 月向收养机构提交申请

此外还参与了 LGBTQ+ 大会（transgender conference、LGBTQ conference）、加入 activist group "Connected LGBTQ Activists"、筹划 LGBTQ 主题艺术展，以及担任 LGBTQ+ 青年导师。

## 相关节点

- [[memory/facts/caroline-career-advocacy.md]]
- [[memory/facts/caroline-adoption.md]]
- [[memory/episodes/caroline-melanie-conversations-2023.md]]
- [[memory/topics/people.md]]

## 证据

- 研究 counseling / mental health 职业：[[raw:D4:11]]、[[raw:D4:13]]、[[raw:D7:5]]
- 研究收养机构（选择 LGBTQ+ friendly 机构）：[[raw:D2:8]]、[[raw:D2:12]]、[[raw:D2:14]]
- 参加收养 council meeting：[[raw:D8:9]]
- 提交收养申请并加入收养协助小组：[[raw:D13:1]]
- 参加 transgender conference：[[raw:D5:13]]、[[raw:D7:1]]
- 筹划 LGBTQ 主题艺术展：[[raw:D9:12]]、[[raw:D11:8]]

## 不确定

无。所有研究内容均有原始对话记录直接支持。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确指出了Caroline的性别身份是跨性别女性（transgender woman），与标准答案一致，且符合证据原文。
- 耗时：organize 1m2.844452667s / recall 12182ms / judge 2264ms

```markdown
## 回忆结果

Caroline 的核心身份包括以下几方面：

**性别身份**：跨性别女性（transgender woman），来自瑞典，已移居国外约 4 年（截至 2023 年 6 月），三年前开始过渡（transition）。过渡得到了亲友的持续支持，她通过 LGBTQ 支持小组获得了自我接纳的勇气。

**职业方向**：正在探索 counseling / mental health 领域，希望以心理咨询师或心理健康工作者的身份帮助跨性别群体。她自身在过渡中获得的心理健康支持启发她回馈社区。

**家庭计划**：希望作为单亲母亲通过收养组建家庭，已向收养机构提交申请，并加入了收养建议/协助小组。

**倡导身份**：积极参与 LGBTQ+ advocacy — 加入 activist group "Connected LGBTQ Activists"、担任 LGBTQ 青年导师、参加 pride parade 和 transgender conference、计划举办 LGBTQ 主题艺术展。

**个人爱好**：绘画、学习钢琴、阅读。

**宠物**：养了一只豚鼠 Oscar。

**珍视物品**：祖母赠送的十字爱心项链（来自瑞典老家），18 岁生日朋友赠送的手绘碗。

## 相关节点

- [[facts/caroline-transition-identity.md]]
- [[facts/caroline-career-advocacy.md]]
- [[facts/caroline-adoption.md]]
- [[topics/people.md]]

## 证据

- Caroline 是跨性别女性，三年前开始过渡 [[raw:D3:1]]
- 原籍瑞典，移居国外 4 年，经历艰难分手 [[raw:D3:13]]
- 参加 LGBTQ 支持小组后感受到被接纳 [[raw:D1:3]] [[raw:D1:7]]
- 正在探索 counseling / mental health 职业方向 [[raw:D4:11]] [[raw:D4:13]] [[raw:D7:5]]
- 动机来自自身在过渡中获得的心理健康支持 [[raw:D7:7]]
- 希望作为单亲母亲收养孩子 [[raw:D2:8]] [[raw:D2:14]]，已向收养机构提交申请 [[raw:D13:1]]
- 学习钢琴 [[raw:D5:5]]，计划举办 LGBTQ 艺术展 [[raw:D9:12]] [[raw:D11:8]]

## 不确定

无。以上身份信息有充分的原始消息证据支撑。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答根据证据原文推断出Melanie在2023年5月20日（周六）参加慈善赛跑，与对话发生的5月25日周四的‘last Saturday’一致。标准答案写的是‘Sunday before 25 May 2023’，与证据原文冲突，故以证据原文为准。gold_conflict
- 耗时：organize 1m2.844452667s / recall 8972ms / judge 3246ms

```markdown
## 回忆结果

Melanie 于 **2023 年 5 月 20 日（周六）** 参加了一场 mental health charity race。

## 相关节点

- [[facts/melanie-family-selfcare.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]
- [[topics/people.md]]

## 证据

- Session 2 对话发生于 2023 年 5 月 25 日（周四），Melanie 提到 "I ran a charity race for mental health **last Saturday**"——即 2023 年 5 月 20 日（周六）。[[raw:D2:1]]

## 不确定

无。证据清晰，可直接确定具体日期。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划于2023年6月去露营，与标准答案'June 2023'一致，且引用证据原文支持。
- 耗时：organize 1m2.844452667s / recall 11677ms / judge 1841ms

```markdown
## 回忆结果

根据 2023 年 5 月 25 日的对话，Melanie 计划 **下个月（即 2023 年 6 月）** 带家人去露营。孩子们当时对暑假非常期待，她提到正在考虑这件事。

后续在 2023 年 6 月 27 日的对话中，Melanie 确认已经带孩子去了山里露营，说明计划已执行。

## 相关节点

- [[facts/melanie-family-selfcare.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]

## 证据

- [[raw:D2:7]] — 2023-05-25 Session 2：Melanie 说孩子们对暑假很兴奋，"We're thinking about going camping next month."

## 不确定

- 未找到 Melanie 在 2023 年 6 月之后有明确的未来露营计划声明。所有提及的露营要么是已发生的事件，要么是夏季传统（未指定具体日期）。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确表示Caroline‘目前是单身’，与标准答案‘Single’一致，并引用证据原文中‘as a single parent’和‘tough breakup’支持该结论，语义上正确回答了问题。
- 耗时：organize 1m2.844452667s / recall 11345ms / judge 2281ms

```markdown
## 回忆结果

Caroline 目前是**单身**，正在以单亲母亲的身份规划收养孩子。她曾经历过一次**艰难分手**（tough breakup），之后一直有亲友支持系统陪伴。

## 相关节点

- `memory/facts/caroline-adoption.md`
- `memory/facts/caroline-transition-identity.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`
- `memory/topics/people.md`

## 证据

- 她明确表示会以单亲母亲身份抚养孩子："It'll be tough as a single parent" [[raw:D2:14]]
- 她曾经历艰难分手，亲友的支持在分手后尤为重要："Their love and help have been so important especially after that tough breakup" [[raw:D3:13]]

## 不确定

- 当前的记忆没有提及 Caroline 分手发生的具体时间，也没有提及分手后是否有新的恋爱关系。所有信息均截至 2023 年 8 月对话记录。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答正确推断出Caroline的演讲发生在2023年6月9日之前的一周（约2023年6月初），与标准答案“The week before 9 June 2023”语义一致。
- 耗时：organize 1m2.844452667s / recall 13670ms / judge 2873ms

```markdown
## 回忆结果

Caroline 在 **2023 年 6 月 9 日（Session 3）** 的对话中告诉 Melanie，**上周**（即约 2023 年 6 月初）她在学校活动中发表演讲，分享自己的跨性别经历（transgender journey），并鼓励学生参与 LGBTQ 社区。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md` → Session 3 (2023-06-09)
- `memory/facts/caroline-career-advocacy.md`

## 证据

- `[[raw:D3:1]]` — Caroline 说："I wanted to tell you about my school event last week. It was awesome! I talked about my transgender journey and encouraged students to get involved in the LGBTQ community."

## 不确定

- 原始消息只提到 "last week"（相对 2023-06-09），未指明学校演讲的具体日期（哪一天或具体哪一周），因此无法确定精确的日期，只能推断约为 2023 年 6 月初。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答正确识别了Caroline与朋友、家人和导师见面的时间为2023年6月初（约6月2日那周），即2023年6月9日之前的那一周，与标准答案“the week before 9 June 2023”语义一致。
- 耗时：organize 1m2.844452667s / recall 19383ms / judge 6209ms

```markdown
## 回忆结果

Caroline 共有两次明确的与朋友、家人和/或导师的见面记录：

1. **2023 年 6 月初（约 6 月 2 日那周）** — 与 **friends, family and mentors** 集体见面。在 2023 年 6 月 9 日的对话中，Caroline 分享了一张"上周"聚会的照片，称朋友、家人和导师是她的支柱。
2. **2023 年 6 月底（约 6 月 29 日那周）** — 与 **friends and family** 在公园野餐。在 2023 年 7 月 6 日的对话中，Caroline 提到上周与亲友一起野餐。

## 相关节点

- `facts/caroline-transition-identity.md`（提及亲友支持）
- `episodes/caroline-melanie-conversations-2023.md`（Session 3 & Session 6）

## 证据

- [[raw:D3:11]] — 2023-06-09 session_3：Caroline 说 "My friends, family and mentors are my rocks... Here's a pic from when we met up last week!"
- [[raw:D6:11]] — 2023-07-06 session_6：Caroline 说 "We even had a picnic last week!" 配图为公园野餐

## 不确定

- 两次见面的具体日期不是精确的日历日期，而是根据对话日期推算的"上周"。第一次约在 2023 年 5 月 29 日–6 月 4 日之间，第二次约在 2023 年 6 月 26 日–7 月 2 日之间。
- 第二场野餐是否同时有 mentors 参加，raw evidence 中只提到 friends and family，未明确包含 mentors。
```

### 11 How long has Caroline had her current group of friends for?

- 样本：conv-26
- 类型：temporal
- 标准答案：4 years
- 证据：D3:13
- judge：0
- 理由：候选回答虽然提及了标准答案中的'4年'，但随后推算到当前时间约为7年，与标准答案（4年）及证据原文（4年）矛盾，整体回答不准确。
- 耗时：organize 1m2.844452667s / recall 16964ms / judge 7183ms

```markdown
## 回忆结果

截至 2023 年 6 月，Caroline 已认识她当前这群朋友 **4 年**，从她搬离祖国（瑞典）开始算起。据此推算，到当前时间（2026 年 6 月）大约已有 **7 年**。

## 相关节点

- [[topics/people.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]

## 证据

- 2023-06-09 Session 3 对话中 Caroline 的原话：已认识这些朋友 4 年，自她从祖国搬来 [[raw:D3:13]]

## 不确定

- 记忆图中仅有 2023 年 6 月的这一条直接证据，之后 Caroline 未再更新朋友认识时长。7 年是基于 "4 年（2023 年 6 月时）" 到当前日期（2026 年 6 月）的合理推算，而非原始陈述。
```

### 12 Where did Caroline move from 4 years ago?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Sweden
- 证据：D3:13, D4:3
- judge：1
- 理由：候选回答明确指出Caroline4年前从瑞典搬来，与标准答案一致，且证据原文（D4:3）确认其祖国为瑞典。
- 耗时：organize 1m2.844452667s / recall 14704ms / judge 2052ms

```markdown
## 回忆结果

Caroline 4年前（相对于 2023 年 6 月的对话时间）从 **瑞典（Sweden）** 搬来。

## 相关节点

- `memory/topics/people.md` — Caroline 条目注明"来自瑞典（原籍）"
- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 3 记录"朋友已认识 4 年（自她从祖国搬来）"

## 证据

- [[raw:D3:13]] — Caroline 亲述："I've known these friends for 4 years, since I moved from my home country."
- `memory/topics/people.md` 第 5 行 — 明确 Caroline 原籍为瑞典，佐证 "home country" 即瑞典。

## 不确定

无。证据充分且一致。
```

### 13 How long ago was Caroline's 18th birthday?

- 样本：conv-26
- 类型：temporal
- 标准答案：10 years ago
- 证据：D4:5
- judge：0
- 理由：候选回答计算出的“13年”与标准答案“10 years ago”矛盾。问题要求回答“多久以前”，标准答案明确是10年前，候选回答错误地基于当前日期重新推算，导致与证据原文及标准答案不符。
- 耗时：organize 1m2.844452667s / recall 17249ms / judge 2931ms

```markdown
现在我有确凿证据了。让我整理答案。

## 回忆结果

Caroline 的 18 岁生日大约在 **2013 年 6 月前后**，距今约 **13 年**（从今天 2026-06-23 往回推算）。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md`（Session 4 — 2023-06-27）
- `memory/facts/caroline-adoption.md`

## 证据

- 2023-06-27 Session 4 中，Caroline 展示一个手绘碗，说朋友是为她 **18 岁生日**制作的，**距今 10 年前**（"ten years ago"）[[raw:D4:5]]

2023 年往前推 10 年到 2013 年，再往今天 2026 年推 3 年，合计约 **13 年**。

## 不确定

无法确定 Caroline 18 岁生日的**具体日期**（月/日），只知道约在 2013 年中期。
```

### 14 What career path has Caroline decided to persue?

- 样本：conv-26
- 类型：single-hop
- 标准答案：counseling or mental health for Transgender people
- 证据：D4:13, D1:11
- judge：1
- 理由：候选回答明确提到了Caroline决定从事counseling/mental health职业，并专注于帮助跨性别群体，与标准答案完全一致。
- 耗时：organize 1m2.844452667s / recall 11109ms / judge 1761ms

```markdown
## 回忆结果

Caroline 已决定 pursue **counseling / mental health** 作为职业方向，专注于帮助跨性别（trans）群体。她在多轮对话中反复确认这一方向，并已采取实际行动（参加 LGBTQ+ counseling workshop、加入 LGBTQ+ 青年导师项目辅导跨性别青少年、参加 transgender conference 等）。其动机源于自身过渡期间获得的心理健康支持，希望回馈社区。

## 相关节点

- [[facts/caroline-career-advocacy.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]

## 证据

- **Session 1 (2023-05-08)**：Caroline 表示对 counseling / mental health 感兴趣，想帮助有类似经历的人 [[raw:D1:11]]
- **Session 4 (2023-06-27)**：进一步考虑 counseling 方向，参加 LGBTQ+ counseling workshop，明确想帮助 trans 群体 [[raw:D4:11]] [[raw:D4:13]] [[raw:D4:15]]
- **Session 5 (2023-07-03)**：参加 pride parade 后确认 counseling / mental health "is the way to go" [[raw:D5:3]]
- **Session 6 (2023-07-06)**：继续推进 counseling / mental health 方向 [[raw:D6:3]]
- **Session 7 (2023-07-12)**：再次确认想通过 counseling / mental health 回馈社区，因自身心理健康支持经历深受触动 [[raw:D7:5]] [[raw:D7:7]]

## 不确定

无。Caroline 的职业方向在 2023 年 5 月至 7 月的多轮对话中被反复确认，证据充分且一致。
```

### 15 Would Caroline still want to pursue counseling as a career if she hadn't received support growing up?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Likely no
- 证据：D4:15, D3:5
- judge：0
- 理由：候选回答虽然正确指出了Caroline的动机依赖于所获支持，但最终结论是‘无法给出确定的判断’，未能明确给出标准答案‘Likely no’（很可能不会），因此语义上不包含标准答案。
- 耗时：organize 1m2.844452667s / recall 30083ms / judge 4042ms

```markdown
## 回忆结果

根据现有记忆，Caroline 追求 counseling 职业的核心动机直接源自她得到的支持。她在多个场合反复强调：正是因为自己在 transition（过渡）和心理健康挣扎中获得了来自家人、朋友和导师的强有力支持（support system），才让她意识到支持系统的重要性，并渴望通过 counseling 回馈、帮助有类似经历的人。

关键表述：
- "My own journey **and the support I got** made a huge difference. Now I want to help people go through it too." [[raw:D4:15]]
- "I struggled with mental health, **and support I got was really helpful**. It made me realize how important it is for others to have a support system." [[raw:D7:7]]
- "I'm keen on counseling or working in mental health - I'd love to support those with similar issues." [[raw:D1:11]]

**结论**：从现有证据看，Caroline 追求 counseling 职业的驱动力直接建立在她亲身获得的帮助和支持之上。如果没有这些支持，她最核心、最明确的动机理由（"因为我被帮助了，所以想帮助别人"）就不成立。但这本质是一个反事实问题——记忆中没有记录她 "没有支持" 情况下的替代动机或独立于支持系统之外的职业驱动力，因此无法给出确定的判断。

## 相关节点

- `memory/facts/caroline-career-advocacy.md`
- `memory/facts/caroline-transition-identity.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`

## 证据

- [[raw:D4:15]] — Caroline 明确表示：自己得到的支持产生了巨大影响，因此想帮助他人度过同样历程
- [[raw:D7:7]] — Caroline 说明：心理健康挣扎中得到的帮助让她意识到支持系统的重要性，从而开始探索 counseling / mental health 职业
- [[raw:D1:11]] — Caroline 首次表达对 counseling / mental health 的兴趣，想帮助有类似经历的人
- [[raw:D4:3]] — Caroline 从小得到的家庭支持：祖母赠予的十字爱心项链，象征爱与家庭支持
- [[raw:D3:13]] — Caroline 的朋友自她从瑞典搬来后陪伴她 4 年，是她重要的支持来源
- [[raw:D6:11]] [[raw:D6:13]] [[raw:D6:15]] — Caroline 反复强调亲友对她 transition 的支持至关重要，"couldn't have done it without them"
- [[raw:D13:7]] — Caroline 童年和父亲一起骑马的美好回忆

## 不确定

记忆中没有记录 Caroline 在 "没有支持" 场景下的任何替代动机。她的 career motivation 证据全部指向 "因为得到了支持所以想回馈" 这一因果链。如果脱离这个动机链，她是否仍会 pursue counseling 无法根据现有事实推断——不排除她有独立于

...（已截断）
```

### 16 What activities does Melanie partake in?

- 样本：conv-26
- 类型：single-hop
- 标准答案：pottery, camping, painting, swimming
- 证据：D5:4, D9:1, D1:12, D1:18
- judge：0
- 理由：候选回答包含了pottery、camping和painting，但未明确提及swimming，而标准答案要求包含swimming，因此缺失该项活动。
- 耗时：organize 1m2.844452667s / recall 13713ms / judge 6313ms

```markdown
## 回忆结果

Melanie（已婚5年，有丈夫和多名子女）参与以下活动：

| 活动类别 | 具体活动 |
|---------|---------|
| **陶艺 (Pottery)** | 每周上陶艺课，制作黑白色设计碗、彩色碗、花瓶等；视陶艺为情感表达方式，称其"像 therapy" |
| **绘画 (Painting)** | 与孩子一起绘画，主题包括日落棕榈树、自然花卉 |
| **跑步 (Running)** | 自我照顾方式，越跑越远，用于减压和清空思绪 |
| **拉小提琴 (Violin)** | 个人"me-time"的一部分 |
| **阅读 (Reading)** | 日常自我照顾活动之一 |
| **家庭露营 (Family Camping)** | 夏季传统，烤棉花糖、篝火讲故事、看英仙座流星雨 |
| **徒步/登山 (Hiking / Mountain hiking)** | 与家人一起探索山林、森林 |
| **海滩 (Beach)** | 带孩子去海滩 |
| **慈善跑 (Charity race)** | 参加了 mental health charity race，从此重视自我照顾 |
| **带孩子参加陶艺工坊** | 孩子做了狗脸杯 |
| **带孩子参观博物馆** | 恐龙展 |

## 相关节点

- [[facts/melanie-pottery-creativity.md]]
- [[facts/melanie-family-selfcare.md]]
- [[topics/people.md]]

## 证据

- 陶艺是爱好且像 therapy：[[raw:D5:4]] [[raw:D5:10]]
- 制作黑白色碗、彩色碗、花瓶：[[raw:D5:6]] [[raw:D5:8]] [[raw:D12:4]]
- 带孩子参加陶艺工坊：[[raw:D8:2]] [[raw:D8:4]]
- 与孩子一起绘画：[[raw:D8:6]] [[raw:D8:8]] [[raw:D9:17]]
- 参加 mental health charity race：[[raw:D2:1]]
- 自我照顾方式：跑步、拉小提琴、阅读：[[raw:D2:5]] [[raw:D7:20]] [[raw:D7:22]]
- 家庭露营、烤棉花糖、篝火故事：[[raw:D10:12]]
- 看英仙座流星雨：[[raw:D10:14]]
- 家庭登山/森林探索：[[raw:D8:34]]
- 家庭海滩/露营：[[raw:D4:6]]
- 带孩子去博物馆、海滩、音乐会：[[raw:D6:4]] [[raw:D10:8]] [[raw:D11:1]]

## 不确定

无。所有活动信息均有原始对话记录直接支持。
```

### 17 When did Melanie sign up for a pottery class?

- 样本：conv-26
- 类型：temporal
- 标准答案：2 July 2023
- 证据：D5:4
- judge：1
- 理由：候选回答正确从证据原文中推断出Melanie报名陶艺课的日期为2023年7月2日，与标准答案一致。
- 耗时：organize 1m2.844452667s / recall 10314ms / judge 1934ms

```markdown
## 回忆结果

Melanie 于 **2023 年 7 月 2 日**（周日）报名了陶艺课。

她在第二天（2023 年 7 月 3 日）的对话中告诉 Caroline："I just signed up for a pottery class yesterday."

## 相关节点

- `memory/facts/melanie-pottery-creativity.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`（Session 5 — 2023-07-03）

## 证据

- [[raw:D5:4]] — 2023 年 7 月 3 日 Session 5，Melanie 说："I just signed up for a pottery class yesterday."

## 不确定

无。证据清晰，可直接得出报名日期为 2023 年 7 月 2 日。
```

### 18 When is Caroline going to the transgender conference?

- 样本：conv-26
- 类型：temporal
- 标准答案：July 2023
- 证据：D5:13
- judge：1
- 理由：候选回答明确给出了标准答案‘July 2023’，并引用了证据原文确认该时间，虽然补充了推测日期，但核心回答正确。
- 耗时：organize 1m2.844452667s / recall 13661ms / judge 2009ms

```markdown
## 回忆结果

Caroline 计划在 **2023 年 7 月** 参加 transgender conference。根据后续对话，她于 **2023 年 7 月 10 日左右**（Session 7 中提及"两天前"）参加了一场 LGBTQ conference，描述与之前提到的 transgender conference 吻合——与社区成员交流、感受到接纳和归属感。

## 相关节点

- [[facts/caroline-career-advocacy.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]

## 证据

- 2023 年 7 月 3 日（Session 5）：Caroline 说 "I'm going to a transgender conference **this month**。" [[raw:D5:13]]
- 2023 年 7 月 12 日（Session 7）：Caroline 说 "I went to an LGBTQ conference **two days ago**"（即 7 月 10 日），描述与 transgender conference 一致。 [[raw:D7:1]]

## 不确定

原始证据未明确声明"transgender conference"和"LGBTQ conference"是同一场活动，但从时间（同为 7 月）和内容（结识社区成员、感受接纳）来看高度吻合。如果严格区分，则 transgender conference 的确切日期未单独指定，仅知在 2023 年 7 月内。
```

### 19 Where has Melanie camped?

- 样本：conv-26
- 类型：single-hop
- 标准答案：beach, mountains, forest
- 证据：D6:16, D4:6, D8:32
- judge：1
- 理由：候选回答明确列出了海滩（beach）、山中（mountains）和森林（forest），与标准答案完全一致，且符合证据原文。
- 耗时：organize 1m2.844452667s / recall 15971ms / judge 1633ms

```markdown
## 回忆结果

Melanie 在 2023 年夏季多次和家人一起露营，共记录了至少三次不同地点的家庭露营经历：

1. **山中露营（mountains）**—— 2023 年 6 月下旬，她带家人去山里露营。
2. **海滩露营（beach）**—— 2023 年 7 月初，分享了家人在海滩篝火旁的照片。
3. **森林露营（forest）**—— 2023 年 7 月中旬，又去森林里露营了一次。

此外，她在 2023 年 5 月底就计划下个月（6 月）带孩子去露营。家庭露营是她的夏季传统，包括烤棉花糖、篝火故事等活动。

## 相关节点

- `memory/facts/melanie-family-selfcare.md`
- `memory/topics/people.md`

## 证据

- [[raw:D2:7]]（2023-05-25，计划下个月带孩子去露营）
- [[raw:D4:6]]（2023-06-27，刚带家人在山中露营）
- [[raw:D6:16]]（2023-07-06，家人在海滩露营的照片）
- [[raw:D9:1]]（2023-07-17，两周前和家人去露营）
- [[raw:D8:32]]（2023-07-15，又去森林露营了一次）
- `memory/facts/melanie-family-selfcare.md` 第 7、10 行记载了多次家庭露营及夏季露营传统

## 不确定

无。所有露营记录均有明确的 raw evidence 支持。
```

### 20 What do Melanie's kids like?

- 样本：conv-26
- 类型：single-hop
- 标准答案：dinosaurs, nature
- 证据：D6:6, D4:8
- judge：1
- 理由：候选回答中包含‘博物馆（恐龙展）’和‘户外自然活动’等，明确涵盖了标准答案中的dinosaurs和nature。
- 耗时：organize 1m2.844452667s / recall 14115ms / judge 2665ms

```markdown
## 回忆结果

Melanie 的孩子们喜欢以下活动（基于 2023 年 5 月–8 月的对话记录）：

- **博物馆（恐龙展）** — 孩子们在博物馆看恐龙展时眼睛发光
- **陶艺工坊** — 全家一起做陶艺，孩子做了狗脸杯
- **绘画** — 家庭一起画自然主题作品（如日落棕榈树）
- **海滩** — 孩子们在海滩玩得尽兴（放风筝等）
- **家庭露营** — 夏季传统，烤棉花糖、篝火故事
- **看英仙座流星雨** — 全家一起看流星雨许愿
- **音乐会（Matt Patterson）** — 为庆祝女儿生日全家去听音乐会
- **爬山、森林探索** — 在山上徒步、探索森林
- **户外自然活动** — 整体热爱大自然相关的家庭活动

Melanie 有多个孩子（至少一个女儿和一个最小的孩子刚学走路）。

## 相关节点

- `memory/facts/melanie-family-selfcare.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`

## 证据

- 博物馆（恐龙展）：[[raw:D6:4]]
- 陶艺工坊，孩子做狗脸杯：[[raw:D8:2]]
- 家庭一起画日落棕榈树：[[raw:D8:6]]
- 海滩玩耍：[[raw:D10:8]]
- 家庭露营、烤棉花糖、篝火故事：[[raw:D10:12]]
- 看英仙座流星雨：[[raw:D10:14]]
- Matt Patterson 音乐会庆祝女儿生日：[[raw:D11:1]]
- 森林露营：[[raw:D8:32]]
- 爬山、森林探索：[[raw:D8:34]]
- 孩子一起完成画作：[[raw:D9:17]]

## 不确定

- 每个孩子具体的个人偏好（如各自最喜欢的活动）未详细记录；以上为家庭共同参与的活动。
```