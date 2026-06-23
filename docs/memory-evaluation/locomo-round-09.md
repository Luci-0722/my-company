# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:42:19+08:00
- 结束时间：2026-06-23T21:45:52+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：10
- 总体准确率：10/10 100.00%
- multi-hop：1/1 100.00%
- single-hop：3/3 100.00%
- temporal：6/6 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答正确推断出Caroline在2023年5月7日参加了LGBTQ支持小组，与标准答案一致，且引用了证据原文D1:3中提到的'yesterday'（2023年5月8日说昨天即5月7日）。
- 耗时：organize 1m3.01311675s / recall 9222ms / judge 2287ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日** 参加了 LGBTQ 支持小组。

## 相关节点

- [[episodes/caroline-melanie-friendship-2023.md]]（Session 1 — 2023-05-08）
- [[facts/caroline-profile.md]]

## 证据

- 记忆页记录 Session 1 发生在 2023-05-08，Caroline 参加了 LGBTQ 支持小组 [[raw:D1:1]]–[[raw:D1:18]]
- 2023-05-08 当天 Caroline 说："I went to a LGBTQ support group yesterday and it was so powerful."（昨天去的，即 2023-05-07）[[raw:D1:3]]

## 不确定

无。证据直接、明确。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答正确回答了问题，明确提到Melanie在2022年画了湖上日出，并根据证据原文中2023年5月8日的对话推断出时间，与标准答案一致。
- 耗时：organize 1m3.01311675s / recall 9905ms / judge 3580ms

```markdown
## 回忆结果

Melanie 在 **2022 年**画了一幅湖上日出（lake sunrise）画作。

这个时间来自她在 2023 年 5 月 8 日的对话中说的："I painted that lake sunrise last year!"——以 2023 年 5 月为参照，"last year"即 2022 年。

## 相关节点

- `memory/facts/melanie-profile.md`（第 14 行：油画—湖上日出）
- `memory/episodes/caroline-melanie-friendship-2023.md`

## 证据

- [[raw:D1:14]] — Melanie: "Yeah, I painted that lake sunrise last year! It's special to me."（2023-05-08）
- [[raw:D1:15]] — Caroline 回复称赞画作色彩 blending 很好

## 不确定

无。证据清晰，Melanie 在 2023 年 5 月 8 日明确提到她在前一年（2022 年）画了日出画。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到心理学/心理健康领域下的咨询方向，与标准答案的Psychology和counseling certification一致，语义上正确回答了问题。
- 耗时：organize 1m3.01311675s / recall 17151ms / judge 4057ms

```markdown
## 回忆结果

根据现有证据，Caroline 很可能追求 **Psychology / mental health**（心理学/心理健康）领域下的 **counseling / clinical mental health counseling**（心理咨询/临床心理健康咨询），并专注于服务 **transgender / LGBTQ+** 群体。

具体职业方向为 **counseling or working in mental health**，目标帮助跨性别群体（"working with trans people, helping them accept themselves and supporting their mental health"）——这是 Caroline 在多次对话中反复确认的 career goal（原文事实）。她还专门参加了 LGBTQ+ counseling workshop，学习 therapeutic methods 和如何 best work with trans people。从这些显式证据合理派生：她若接受正式教育，大概率会进入 counseling psychology 或 clinical mental health counseling 方向，辅以 LGBTQ+ 文化胜任力相关 training。

## 相关节点

- `memory/facts/caroline-profile.md` — Caroline 个人档案（职业生涯方向章节）
- `memory/current.md` — 当前头脑摘要
- `memory/episodes/caroline-melanie-friendship-2023.md` — 原始对话记录

## 证据

- `[[raw:D1:11]]` — Caroline："I'm keen on **counseling or working in mental health** - I'd love to support those with similar issues."
- `[[raw:D4:13]]` — Caroline："I'm thinking of working with trans people... Last Friday, I went to an **LGBTQ+ counseling workshop**... They talked about different **therapeutic methods** and how to best **work with trans people**."
- `[[raw:D4:15]]` — Caroline："I saw how counseling and support groups improved my life... Now I'm passionate about creating a safe, inviting place for people to grow."
- `[[raw:D7:7]]` — Caroline："I started looking into **counseling and mental health career options**, so I could help other people on their own journeys."

## 不确定

原始消息中 **没有** 提到 Caroline 已入读任何大学、学院或具体学位项目（如 bachelor's / master's program）。她说的"looking into counseling and mental health career options"和"

...（已截断）
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答明确提到Caroline正在研究收养机构（Adoption agencies），与标准答案一致，因此正确回答了问题。
- 耗时：organize 1m3.01311675s / recall 10486ms / judge 2480ms

```markdown
## 回忆结果

Caroline 在 2023 年 5–8 月期间主要研究了两件事：

1. **收养（Adoption）** — 正在研究收养机构，优先选择支持 LGBTQ+ 的机构；参加了收养委员会会议（council meeting for adoption），进一步坚定了收养决心；并开始为未来的孩子建立家庭图书馆。

2. **心理咨询/心理健康（Counseling / Mental Health）** — 参加了 LGBTQ+ 咨询研讨会（LGBTQ+ counseling workshop），学习不同治疗方法（therapeutic methods）以及如何最好地与跨性别群体工作；职业目标是从事心理咨询/心理健康工作，专门帮助跨性别群体。

## 相关节点

- [[memory/facts/caroline-profile.md]]
- [[memory/episodes/caroline-melanie-friendship-2023.md]]

## 证据

- 收养研究：[[raw:D2:8]]、[[raw:D2:12]]、[[raw:D8:9]]、[[raw:D6:7]]
- 心理咨询/心理健康研究：[[raw:D4:13]]、[[raw:D1:11]]

## 不确定

无。证据充分，可直接回答。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确指出了Caroline是跨性别女性（transgender woman），与标准答案完全一致。
- 耗时：organize 1m3.01311675s / recall 7234ms / judge 2412ms

```markdown
## 回忆结果

Caroline 是一名 **跨性别女性（transgender woman）**，来自 **瑞典（Sweden）**，截至 2023 年 6 月已 transition 约 3 年（约 2020 年开始）。她移居至现居国 4 年，已建立本地朋友圈。

**职业生涯方向：** 目标从事 **心理咨询/心理健康（counseling / mental health）** 工作，专门帮助 **跨性别群体（transgender community）**。她正在参加 LGBTQ+ 咨询研讨会，学习治疗方法和跨性别群体工作技巧。

**LGBTQ+ 倡导经历：** 活跃于多项倡导活动——在学校演讲跨性别历程、参加骄傲游行和跨性别会议、加入 **LGBTQ 青年导师计划** 辅导跨性别青少年、加入 **"Connected LGBTQ Activists"** 活动团体，并计划举办 LGBTQ 艺术展。

**收养计划：** 正在研究收养机构，偏好支持 LGBTQ+ 的机构，计划作为单亲家长收养孩子，已参加收养委员会会议，并为未来孩子建立多元文化家庭图书馆。

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/episodes/caroline-melanie-friendship-2023.md`
- `memory/current.md`

## 证据

- `[[raw:D4:3]]` — 跨性别女性，来自瑞典
- `[[raw:D3:1]]` — transition 约 3 年
- `[[raw:D1:11]]` — 目标从事心理咨询/心理健康工作，帮助跨性别群体
- `[[raw:D4:13]]` — 参加 LGBTQ+ 咨询研讨会
- `[[raw:D4:15]]` — 心理健康经历促使她回报社区
- `[[raw:D2:8]]` / `[[raw:D2:12]]` / `[[raw:D2:14]]` — 研究收养机构，计划单亲收养
- `[[raw:D9:2]]` / `[[raw:D9:6]]` — 加入 LGBTQ 青年导师计划
- `[[raw:D10:5]]` — 加入 "Connected LGBTQ Activists" 活动团体

## 不确定

无。以上信息均有明确的 raw evidence 支持。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答正确指出Melanie在2023年5月20日（星期六）参加慈善赛跑，与证据原文D2:1中'last Saturday'一致。标准答案称'Sunday before 25 May 2023'与证据冲突（gold_conflict），但候选回答符合证据原文，故判score=1。
- 耗时：organize 1m3.01311675s / recall 8986ms / judge 3682ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（星期六）** 参加了一场心理健康慈善赛跑（charity race for mental health）。

她在 2023年5月25日（Session 2）与 Caroline 的对话中提到："I ran a charity race for mental health last Saturday"——即 5 月 20 日。

## 相关节点

- [[memory/facts/melanie-profile.md]]
- [[memory/episodes/caroline-melanie-friendship-2023.md]]

## 证据

- [[raw:D2:1]] — Melanie 在 2023年5月25日的对话中说她上周六（2023年5月20日）参加了一场心理健康慈善赛跑。

## 不确定

无。证据明确，时间可直接推算。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划在2023年6月（next month）去露营，与标准答案June 2023一致，且证据原文支持这一结论。
- 耗时：organize 1m3.01311675s / recall 21965ms / judge 2004ms

```markdown
根据记忆记录，Melanie 在 **2023 年 5 月 25 日**（session_2）提到她和家人计划 **"next month"（下个月）去露营**，即 **2023 年 6 月**。

## 回忆结果

Melanie 计划在 **2023 年 6 月**（next month）带家人去露营。后续对话证实该计划已执行——她在 6 月 27 日提到"上周刚带家人去山区露营"。

## 相关节点

- [[memory/facts/melanie-profile.md]]
- [[memory/episodes/caroline-melanie-friendship-2023.md]]

## 证据

- [[raw:D2:7]] — 2023-05-25：Melanie 说孩子们期待暑假，"We're thinking about going camping next month."
- [[raw:D4:6]] — 2023-06-27：Melanie 说"just took my fam camping in the mountains last week"，确认计划已执行。

## 不确定

- 没有发现超出 2023 年 6 月之外的更远期的具体露营计划（如 2024 年或之后的计划）。D10:12 提到"always look forward to our family camping trip"是年度传统的一般性描述，未指定具体日期。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确指出Caroline目前是单身，与标准答案'Single'一致，且引用的证据原文支持该结论。
- 耗时：organize 1m3.01311675s / recall 8980ms / judge 2217ms

```markdown
## 回忆结果

Caroline 目前是单身。她曾经历过一次艰难的分手（"tough breakup"），并计划以单亲家长身份收养孩子。

## 相关节点

- [[memory/facts/caroline-profile.md]]
- [[memory/episodes/caroline-melanie-friendship-2023.md]]

## 证据

- D3:13 — Caroline 提到 friends and family 的支持，特别是在"that tough breakup"之后，表明她经历过一次艰难的分手（过去时）。
- D2:14 — Caroline 说"It'll be tough as a single parent"，明确以单亲家长身份规划收养，暗示当前无伴侣关系。

## 不确定

无。两处原始证据一致指向 Caroline 目前为单身、无恋爱关系状态。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答指出演讲发生在2023年6月9日之前的“上周”，即2023年5月底至6月初，语义上与标准答案“The week before 9 June 2023”一致，且符合证据原文。
- 耗时：organize 1m3.01311675s / recall 8654ms / judge 2574ms

```markdown
## 回忆结果

Caroline 在 **2023 年 6 月初**（Session 3 的日期为 2023-06-09，她提到 "last week"，即 2023 年 5 月底至 6 月初）在一所学校发表演讲，分享她的跨性别历程（transgender journey），鼓励学生参与 LGBTQ 社区。

## 相关节点

- `memory/facts/caroline-profile.md`（第 24 行）
- `memory/episodes/caroline-melanie-friendship-2023.md`（Session 3）

## 证据

- Caroline 在 2023 年 6 月 9 日告诉 Melanie，她上周在学校演讲了自己跨性别历程，鼓励学生加入 LGBTQ 社区 [[raw:D3:1]]

## 不确定

无。该事件的时间（2023 年 5 月底至 6 月初）和内容均已通过 raw evidence 核验。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答明确指出了“2023年6月9日之前的一周”这一时间，与标准答案“The week before 9 June 2023”一致。尽管额外提到了另一个时间点，但并未否定或与标准答案冲突，因此语义上包含了标准答案。
- 耗时：organize 1m3.01311675s / recall 16039ms / judge 5184ms

```markdown
## 回忆结果

根据 Caroline 在 2023 年与朋友 Melanie 的对话记录，她至少提到了两次与朋友、家人和/或导师的聚会：

1. **2023 年 5 月底/6 月初** — Caroline 提到她的朋友、家人和导师（"friends, family and mentors"）是她的精神支柱，并分享了一张「上周聚会时」拍的照片。这意味着她在 **2023 年 6 月 9 日之前的一周**（约 5 月底至 6 月初）与朋友、家人和导师有过聚会。
2. **2023 年 6 月底/7 月初** — Caroline 提到与朋友和家人一起野餐，表示「上周我们还一起野餐了」（"We even had a picnic last week!"）。这意味着她在 **2023 年 7 月 6 日之前的一周**（约 6 月底至 7 月初）与朋友和家人有过一次野餐聚会。

## 相关节点

- [[episodes/caroline-melanie-friendship-2023.md]]
- [[facts/caroline-profile.md]]
- [[topics/people.md]]

## 证据

- [[raw:D3:11]] — Caroline 在 2023 年 6 月 9 日说："My friends, family and mentors are my rocks… Here's a pic from when we met up last week!"，明确提到与朋友、家人和导师「上周」聚过。
- [[raw:D6:11]] — Caroline 在 2023 年 7 月 6 日说："We even had a picnic last week!"，提到与朋友和家人「上周」野餐。

## 不确定

- 两次聚会具体日期未知，只有相对时间（"last week" from June 9 和 "last week" from July 6）。
- 第二次野餐（D6:11）只明确提到 friends and family，未提及 mentors；但不排除 mentors 也在场。
```