# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T23:27:39+08:00
- 结束时间：2026-06-23T23:40:17+08:00
- 模型：deepseek-v4-flash
- sample_limit：3
- qa_limit：10
- 总体准确率：30/30 100.00%
- multi-hop：2/2 100.00%
- open-domain：2/2 100.00%
- single-hop：10/10 100.00%
- temporal：16/16 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答准确给出了2023年5月7日，与标准答案一致，且正确推理自证据原文中‘yesterday’相对2023-05-08的语境。
- 耗时：organize 1m29.724273958s / recall 9306ms / judge 2442ms

```markdown
## 回忆结果

Caroline 于 **2023年5月7日** 参加了 LGBTQ 支持小组（support group）。

## 相关节点

- `facts/caroline-goals-activism.md` — 第22行
- `episodes/caroline-melanie-friendship-2023.md` — 会话1（2023-05-08）

## 证据

- Caroline 在 2023-05-08 的对话中说 "I went to a LGBTQ support group yesterday" [[raw:D1:3]]
- Caroline 表示支持小组让她感到被接纳，获得了做自己的勇气 [[raw:D1:7]]

## 不确定

无。证据直接且明确，时间可精确到 2023-05-07。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答正确回答了问题的时间维度，明确指出Melanie在2022年画了日出画作，与标准答案2022一致。
- 耗时：organize 1m29.724273958s / recall 9242ms / judge 5575ms

```markdown
## 回忆结果

Melanie 在 **2022 年**画了一幅湖上日出画作。她在 2023 年 5 月 8 日与 Caroline 的对话中提及此事，称之为对她而言意义特殊的一幅画。

## 相关节点

- `facts/melanie-background.md`
- `episodes/caroline-melanie-friendship-2023.md`

## 证据

- [[raw:D1:14]] — Melanie: "Yeah, I painted that lake sunrise last year! It's special to me."（2023 年 5 月 8 日对话中说"去年"，即 2022 年）

## 不确定

无。证据直接且充分。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确指出Caroline会追求心理咨询/精神健康领域（counseling/mental health），与标准答案中的‘counseling’核心一致，且未与证据原文冲突。虽然标准答案包含‘Psychology’和‘counseling certification’，但候选回答中的‘Psychology / Mental Health Counseling’语义上覆盖了该维度，补充的LGBTQ+细节不影响核心答案的正确性。
- 耗时：organize 1m29.724273958s / recall 21872ms / judge 12136ms

```markdown
## 回忆结果

Caroline 很可能会继续深造，进入 **心理咨询 / 精神健康（counseling / mental health）** 领域，专注于 **跨性别和 LGBTQ+ 人群的心理健康支持**。

具体线索：

- **继续教育**：她在 2023 年 5 月首次提到会 "continue my edu and check out career options"（继续学业并探索职业方向）。
- **主攻方向**：在多轮对话中反复明确将 **counseling and mental health** 作为职业目标，特别希望帮助跨性别群体完成自我接纳和心理健康支持。
- **实际行动**：已参加 **LGBTQ+ 咨询工作坊**（counseling workshop），学习治疗方法和如何与跨性别者合作。
- **动机**：自身的心理健康历程和得到的支持让她想回馈社群，为他人创造安全包容的成长空间。

综合以上证据，她最可能 pursuing 的学科领域是 **Psychology / Mental Health Counseling**，尤其是 **LGBTQ+ / trans-affirmative mental health**。

## 相关节点

- `memory/facts/caroline-goals-activism.md`
- `memory/facts/caroline-background.md`
- `memory/current.md`

## 证据

- **继续教育意向**：[[raw:D1:9]] — "Gonna continue my edu and check out career options"
- **明确职业方向（counseling / mental health）**：[[raw:D1:11]] — "I'm keen on counseling or working in mental health"
- **深入探索 counseling as a career，关注跨性别群体**：[[raw:D4:11]] — "looking into counseling and mental health as a career"、"thinking of working with trans people"
- **参加 LGBTQ+ counseling workshop**：[[raw:D4:13]] — "went to an LGBTQ+ counseling workshop... talked about different therapeutic methods and how to best work with trans people"
- **动机：自身经历驱动回馈**：[[raw:D4:15]] — "my own journey and the support I got made a huge difference. Now I want to help people go through it too"
- **持续关注 counseling 职业选项**：[[raw:D7:7]] — "started looking into counseling and mental health career options, so I could help other people"

## 不确定

所有核心证据均直接来自 Caroline 本人的陈述，方向明确。未发现她提及具体申请哪所大学、学位类型（本科/硕士/认证）或时间线，因此无法推断具体的教育路径细节。
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答正确包含了标准答案“Adoption agencies”，虽额外补充其他研究内容但核心答案无误。
- 耗时：organize 1m29.724273958s / recall 13717ms / judge 5350ms

```markdown
## 回忆结果

Caroline 研究了三件事：

1. **收养机构（Adoption agencies）** — 2023年5月，Caroline 正在研究收养机构，梦想组建家庭、给需要帮助的孩子一个有爱的家。她最终选择了一家帮助 LGBTQ+ 群体的收养机构，因为其包容性和支持态度。

2. **心理咨询/精神健康职业方向（Counseling / mental health career）** — 2023年6月，Caroline 深入研究了心理咨询和精神健康领域的职业道路，并参加了 LGBTQ+ 咨询工作坊（counseling workshop），学习治疗方法以及如何最好地与跨性别者合作。

3. **收养市政会议（Council meeting for adoption）** — 2023年7月，她参加了收养相关的市政会议，进一步坚定了收养的决心。

## 相关节点

- `memory/facts/caroline-goals-activism.md`
- `memory/facts/caroline-background.md`
- `memory/episodes/caroline-melanie-friendship-2023.md`

## 证据

- **研究收养机构**：[[raw:D2:8]]、[[raw:D2:10]]、[[raw:D2:12]]
- **研究心理咨询/精神健康职业，参加LGBTQ+咨询工作坊**：[[raw:D4:11]]、[[raw:D4:13]]
- **参加收养市政会议**：[[raw:D8:9]]

## 不确定

无。证据直接覆盖了 Caroline 的研究活动。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确说Caroline是“跨性别女性”，与标准答案“Transgender woman”语义一致，核心身份正确。补充细节不改变答案正确性。
- 耗时：organize 1m29.724273958s / recall 10094ms / judge 2174ms

```markdown
## 回忆结果

Caroline 是一名瑞典裔跨性别女性（约28岁，2023年时），约2019年从瑞典移居现居国，2020年左右开始性别过渡。单身，正计划通过LGBTQ友好收养机构成为单亲家长。

**核心身份维度：**
- **个人身份**：跨性别女性，来自瑞典，现单身
- **职业方向**：希望从事跨性别心理咨询/精神健康工作，已参加LGBTQ+咨询工作坊
- **行动者身份**：加入 "Connected LGBTQ Activists" 维权组织，担任LGBTQ青年导师（辅导一名跨性别青少年），参加骄傲游行和跨性别会议
- **创意身份**：热爱阅读、正在学钢琴、喜欢画画，正筹备LGBTQ主题画展
- **家庭梦想**：为需要帮助的孩子提供有爱的家，正通过收养机构推进单亲收养，已参加收养相关的市政会议

## 相关节点

- [[facts/caroline-background.md]]
- [[facts/caroline-goals-activism.md]]
- [[episodes/caroline-melanie-friendship-2023.md]]

## 证据

- 跨性别女性，来自瑞典，约4年前移居，2020年开始过渡 [[raw:D3:13]] [[raw:D3:1]] [[raw:D4:3]]
- 28岁左右，单身，计划通过收养成为单亲家长 [[raw:D4:5]] [[raw:D2:14]]
- 希望从事心理咨询/精神健康工作，专门帮助跨性别群体 [[raw:D4:11]] [[raw:D4:13]]
- 加入 Connected LGBTQ Activists，参加骄傲游行、跨性别会议 [[raw:D10:3]] [[raw:D5:1]] [[raw:D7:1]]
- 担任LGBTQ青年导师，辅导一名跨性别青少年 [[raw:D9:2]] [[raw:D9:6]]
- 正在学钢琴，热爱阅读，喜欢画画，筹备LGBTQ主题画展 [[raw:D5:5]] [[raw:D7:11]] [[raw:D9:12]]

## 不确定

无。Caroline的身份信息已有多条原始消息交叉验证。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答正确推算出日期为2023年5月20日（星期六），与证据原文中'last Saturday'（相对于2023年5月25日）一致。标准答案称'Sunday'与证据原文冲突，已按规则以证据原文为准，标记gold_conflict。
- 耗时：organize 1m29.724273958s / recall 15905ms / judge 4019ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（星期六）** 参加了一场精神健康慈善跑（charity race for mental health）。她在2023年5月25日与Caroline的对话中提到此事，说慈善跑非常有意义，并促使她开始重视自我照顾（self-care）。

## 相关节点

- `memory/facts/melanie-background.md` — 第26行记录
- `memory/episodes/caroline-melanie-friendship-2023.md` — 会话2（2023-05-25）

## 证据

- `[[raw:D2:1]]` — "[1:14 pm on 25 May, 2023 session_2] Melanie：I ran a charity race for mental health last Saturday – it was really rewarding. Really made me think about taking care of our minds."

## 不确定

无。raw evidence 明确给出了慈善跑的时间参照（"last Saturday" 相对于 2023年5月25日），可推算出实际日期为2023年5月20日。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划在2023年6月去露营，与标准答案'June 2023'一致。虽然额外提及了实际执行时间，但未改变核心时间回答的正确性。
- 耗时：organize 1m29.724273958s / recall 27694ms / judge 2144ms

```markdown
## 回忆结果

根据2023年的对话记录：

- **2023年5月25日**（会话2），Melanie 说孩子们对暑假很兴奋，**计划下个月（即2023年6月）去露营**。
- **2023年6月27日**（会话4），Melanie 说 **上周刚带家人去山里露营了**——说明计划已执行，时间在 **2023年6月中下旬**。

此外，Melanie 在2023年7月20日（会话10）提到家庭夏季露营是他们每年的传统，并回忆起去年看英仙座流星雨的露营经历，但未提及新的具体露营日期计划。

## 相关节点

- `memory/facts/melanie-background.md`
- `memory/episodes/caroline-melanie-friendship-2023.md`

## 证据

- “We're thinking about going camping next month.”（2023-05-25，计划6月露营）[[raw:D2:7]]
- “I just took my fam camping in the mountains last week.”（2023-06-27，确认已在上周完成露营）[[raw:D4:6]]
- “We always look forward to our family camping trip... It's the highlight of our summer!”（2023-07-20，夏季露营传统）[[raw:D10:12]]

## 不确定

无。原始证据清晰显示了计划的时间（下个月→6月）和实际执行时间（6月中下旬）。没有证据表明她还有其他未执行的未来露营计划。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确指出Caroline是单身，与标准答案'Single'一致，且引用的证据支持该结论。
- 耗时：organize 1m29.724273958s / recall 12199ms / judge 1762ms

```markdown
## 回忆结果

Caroline 是 **单身**。她在 2023 年 5 月时明确表示自己将以单亲家长身份收养孩子，并在 2023 年 6 月的对话中提及此前经历过一段艰难的分手（tough breakup）。现有记忆中没有她开始新恋情的任何信息。

## 相关节点

- [[facts/caroline-background.md]]
- [[episodes/caroline-melanie-friendship-2023.md]]

## 证据

- Caroline 在 2023 年 5 月说："It'll be tough as a single parent, but I'm up for the challenge!" [[raw:D2:14]]
- Caroline 在 2023 年 6 月提到经历了一次艰难分手（tough breakup），好友在此期间给予了重要支持 [[raw:D3:13]]

## 不确定

- 无。证据清晰一致，Caroline 在 2023 年 5–6 月时是单身状态，后续对话中没有出现新恋情或伴侣的相关信息。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答正确指出演讲发生在2023年6月9日之前的‘上周’，即约2023年5月底至6月初，与标准答案‘the week before 9 June 2023’语义一致。
- 耗时：organize 1m29.724273958s / recall 14224ms / judge 3081ms

```markdown
## 回忆结果

Caroline 在 2023 年 6 月 9 日与 Melanie 的对话中提到，**上周**（即约 2023 年 5 月底至 6 月初）在一场学校活动中发表演讲，分享了自己的跨性别经历（transgender journey），并鼓励学生参与 LGBTQ 社区。

## 相关节点

- [[episodes/caroline-melanie-friendship-2023.md]] — 会话3（2023-06-09）
- [[facts/caroline-goals-activism.md]]

## 证据

- Caroline 在 2023 年 6 月 9 日的对话中说："I wanted to tell you about my school event last week... I talked about my transgender journey and encouraged students to get involved in the LGBTQ community." [[raw:D3:1]]

## 不确定

无。证据直接给出了学校演讲的上下文时间（2023 年 6 月初前后）。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答正确指出了与朋友、家人和导师见面的时间大约在2023年5月底/6月初（即2023年6月9日前一周），与标准答案'2023年6月9日前一周'语义一致。虽然额外提到了另一次聚会，但核心时间回答正确，且未改变被问维度。
- 耗时：organize 1m29.724273958s / recall 16283ms / judge 8762ms

```markdown
## 回忆结果

Caroline 在 2023 年与朋友、家人和导师聚会了至少两次：

1. **约 2023 年 5 月底 / 6 月初** — Caroline 与朋友、家人和导师（"friends, family and mentors"）见面并合影。这是在 2023 年 6 月 9 日的对话中提到的（"met up last week"）。
2. **约 2023 年 6 月底 / 7 月初** — Caroline 与朋友和家人在公园野餐（"picnic last week"）。这是在 2023 年 7 月 6 日的对话中提到的。

## 相关节点

- [[episodes/caroline-melanie-friendship-2023.md]]
- [[facts/caroline-background.md]]

## 证据

- [[raw:D3:11]] — Caroline 在 2023 年 6 月 9 日提到"last week"与朋友、家人和导师见面并分享合影。
- [[raw:D6:11]] — Caroline 在 2023 年 7 月 6 日提到"last week"与朋友和家人一起野餐。

## 不确定

无。证据直接回答了问题，两个日期都有明确的 raw 证据支撑。
```

### 11 When Jon has lost his job as a banker?

- 样本：conv-30
- 类型：temporal
- 标准答案：19 January, 2023
- 证据：D1:2
- judge：1
- 理由：候选回答正确推断出Jon失去银行家工作的日期为2023年1月19日，与标准答案一致，且符合证据原文。
- 耗时：organize 1m4.476028708s / recall 10177ms / judge 2352ms

```markdown
## 回忆结果

Jon 在 **2023 年 1 月 19 日** 失去了银行家工作。

## 相关节点

- [[episodes/jon-gina-entrepreneur-journey.md]]
- [[facts/jon-dance-studio-founder.md]]

## 证据

- Jon 在 2023 年 1 月 20 日的会话中表示："Lost my job as a banker yesterday"（昨天失去了银行家工作）[[raw:D1:2]]

## 不确定

无。证据清晰，日期明确。
```

### 12 When Gina has lost her job at Door Dash?

- 样本：conv-30
- 类型：temporal
- 标准答案：January, 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确指出Gina在2023年1月失去Door Dash的工作，与标准答案‘January, 2023’一致，时间维度正确。
- 耗时：organize 1m4.476028708s / recall 8793ms / judge 2409ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月** 失去了 Door Dash 的工作。她在 2023 年 1 月 20 日与 Jon 的对话中说 "I also lost my job at Door Dash this month"。

## 相关节点

- [[memory/facts/gina-fashion-entrepreneur.md]]
- [[memory/episodes/jon-gina-entrepreneur-journey.md]]

## 证据

- 2023 年 1 月失去 Door Dash 工作 [[raw:D1:3]]

## 不确定

无。证据明确。
```

### 13 How do Jon and Gina both like to destress?

- 样本：conv-30
- 类型：open-domain
- 标准答案：by dancing
- 证据：D1:7, D1:6
- judge：1
- 理由：候选回答明确指出Jon和Gina都通过舞蹈（dance）来减压，与标准答案'by dancing'一致，核心信息正确，且未与证据原文冲突。
- 耗时：organize 1m4.476028708s / recall 12453ms / judge 3241ms

```markdown
## 回忆结果

Jon 和 Gina 都通过 **舞蹈（dance）** 来减压。两人在 2023 年 5 月 11 日的对话中明确表达：

- **Gina** 说舞蹈是她的 "stress fix"，一旦开始跳舞所有烦恼都会消失。
- **Jon** 说舞蹈帮助他减压（de-stress），是让他感觉最有活力的时刻。

两人从第一次对话就发现彼此都热爱 **当代舞（contemporary）**，舞蹈贯穿了整个创业历程，也是他们共同的减压出口和自我表达方式。

## 相关节点

- `memory/facts/jon-dance-studio-founder.md`
- `memory/facts/gina-fashion-entrepreneur.md`
- `memory/episodes/jon-gina-entrepreneur-journey.md`

## 证据

- Gina："Dance is my stress fix too. As soon as I start, all my worries vanish." [[raw:D11:6]]
- Jon："Dancing helps me de-stress. It's where I'm most alive." [[raw:D11:7]]

## 不确定

无。两人对舞蹈作为减压方式的表述清晰且一致。
```

### 14 What do Jon and Gina both have in common?

- 样本：conv-30
- 类型：single-hop
- 标准答案：They lost their jobs and decided to start their own businesses.
- 证据：D1:2, D1:3, D1:4, D2:1
- judge：1
- 理由：候选回答明确包含了标准答案的核心内容——Jon和Gina都失去了工作并决定创业（第1点和第5点），虽然还列举了其他共同点，但未改变或否定核心答案，因此语义上正确回答了问题。
- 耗时：organize 1m4.476028708s / recall 16604ms / judge 5020ms

```markdown
## 回忆结果

Jon 和 Gina 有以下共同点：

1. **2023 年 1 月同时失业** — Jon 失去银行家工作，Gina 失去 Door Dash 工作，成为两人创业的共同起点。
2. **都热爱当代舞（contemporary dance）** — Jon 说当代舞是他的首选，Gina 也说当代舞最能打动她。
3. **都有舞蹈比赛经历** — Jon 的舞蹈团曾在本地比赛中夺冠；Gina 15 岁时团队以当代舞《Finding Freedom》获得地区赛第一名。
4. **都把舞蹈作为减压方式** — Jon 说舞蹈帮他减压、是他感觉最鲜活的时刻；Gina 说舞蹈是她的 stress fix，一旦开始所有烦恼消失。
5. **都在失业后转型创业** — Jon 开舞蹈工作室，Gina 开线上服装店，后又获得时装实习。
6. **相互支持、彼此鼓励** — 两人在整个创业过程中持续分享进展、互相打气，是彼此的主要精神支柱。

## 相关节点

- [[memory/facts/jon-dance-studio-founder.md]]
- [[memory/facts/gina-fashion-entrepreneur.md]]
- [[memory/episodes/jon-gina-entrepreneur-journey.md]]

## 证据

- 同时失业：[[raw:D1:2]]，[[raw:D1:3]]
- 都热爱当代舞：[[raw:D1:8]]，[[raw:D1:9]]
- 都有比赛经历：[[raw:D1:16]]，[[raw:D1:19]]
- 都视舞蹈为减压/必需品：[[raw:D11:6]]，[[raw:D11:7]]，[[raw:D11:8]]

## 不确定

无。以上共同点均有原始对话证据直接支持。
```

### 15 Why did Jon decide to start his dance studio?

- 样本：conv-30
- 类型：open-domain
- 标准答案：He lost his job and decided to start his own business to share his passion.
- 证据：D1:2, D1:4
- judge：1
- 理由：候选回答明确包含了‘失业触发’和‘分享舞蹈的热情’两个核心原因，与标准答案语义一致；其他扩展描述不影响核心答案的正确性。
- 耗时：organize 1m4.476028708s / recall 16442ms / judge 3074ms

```markdown
## 回忆结果

Jon 决定创办舞蹈工作室的动机是多层次的：

1. **失业触发** — 2023 年 1 月 19 日失去银行工作后，决定"take a shot"创业开办自己的舞蹈工作室。
2. **终身热爱与精神出口** — 从小热爱舞蹈，舞蹈一直是他的 passion 和 escape，是他的"happy place"和减压方式，也是他感觉"most alive"的时刻。
3. **分享舞蹈的快乐** — 他想通过舞蹈工作室教别人舞蹈带来的喜悦（"teach others the joy that dancing brings me"）。
4. **传播竞技舞台的 intensity** — 他所在的舞团曾在本地比赛中夺冠，他希望把那种舞台上的 intensity 传递给更多人。
5. **舞蹈与创业互相激发** — 舞蹈给他执行商业目标的动力，商业成功也反哺舞步创意。

**核心结论**：Jon 是在失业的推动下，把从小到大的热爱转化为事业——他不仅是"被迫转型"，更是主动选择用自己最热爱、最擅长的方式重新定义职业道路。

## 相关节点

- [[facts/jon-dance-studio-founder.md]]
- [[episodes/jon-gina-entrepreneur-journey.md]]

## 证据

- 失业当天决定创业：[[raw:D1:2]]
- 从小热爱舞蹈，想通过工作室教给别人舞蹈的快乐：[[raw:D1:6]]
- 舞团夺冠经历，想传播那种 intensity：[[raw:D1:16]]
- 舞蹈是 happy place，不在乎他人看法：[[raw:D9:7]]
- 舞蹈是减压方式，是感觉最鲜活的状态：[[raw:D11:7]]
- 舞蹈与创业互相促进：[[raw:D5:20]]
- 失去工作但正在追逐梦想：[[raw:D6:11]]

## 不确定

无需核验的已确认事实。
```

### 16 What Jon thinks the ideal dance studio should look like?

- 样本：conv-30
- 类型：single-hop
- 标准答案：By the water, with natural light and Marley flooring
- 证据：D1:20, D2:4, D2:8
- judge：1
- 理由：候选回答明确包含了标准答案中的三个核心要素：by the water（海边/水畔）、natural light（自然光充足）、Marley flooring（Marley地板），语义上与标准答案一致，因此得分1。
- 耗时：organize 1m4.476028708s / recall 25283ms / judge 2716ms

```markdown
## 回忆结果

Jon 最早且最直接的理想舞蹈工作室形象是 **海边/水畔舞蹈工作室（seaside dance studio）**：一个能看到海景的房间，配有瑜伽垫。这是他在 2023 年 1 月 20 日主动展示给 Gina 的图片，并明确称之为 "my ideal dance studio by the water"。

随后在实际选址时（2023 年 1 月 29 日），他寻找的理想空间要素包括：
- **Downtown 位置** — 便于到达
- **自然光充足**（great natural light）
- **Marley 地板** — 有抓力又能灵活移动，耐用且易清洁，适合安全跳舞
- **足够大小和弹性** — 确保他和学生跳舞安全

## 相关节点

- [[memory/facts/jon-dance-studio-founder.md]]（第 20 行）
- [[memory/episodes/jon-gina-entrepreneur-journey.md]]（Session 1 第 25 行，Session 2 第 30 行）

## 证据

- 最早/最直接的理想偏好：Jon 展示海边舞蹈工作室图片，称其为 "my ideal dance studio by the water" [[raw:D1:20]]
- 实际选址时关注的要素：downtown 位置、自然光、尺寸和地板质量 [[raw:D2:6]]
- 对 Marley 地板的具体偏好：抓力好、可移动、耐用、易清洁 [[raw:D2:8]]

## 不确定

无。证据直接覆盖了 Jon 的理想舞蹈工作室形象和实际选址偏好。
```

### 17 When is Jon's group performing at a festival?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D1:24
- judge：1
- 理由：候选回答明确指出演出在2023年2月，与标准答案一致，且引用的证据原文（1月20日说下个月，2月8日确认完成）支持该时间。
- 耗时：organize 1m4.476028708s / recall 14267ms / judge 2481ms

```markdown
## 回忆结果

Jon 的舞蹈团在 **2023 年 2 月** 参加了附近音乐节的演出。

- 2023 年 1 月 20 日，Jon 说团队正在完成编舞，准备"下个月"在附近音乐节表演。
- 2023 年 2 月 8 日，Jon 确认音乐节演出已完成，观众反应很好。

## 相关节点

- `memory/facts/jon-dance-studio-founder.md`（活动和赛事部分）
- `memory/episodes/jon-gina-entrepreneur-journey.md`（Session 1 和 Session 5）

## 证据

- 2023-01-20：Jon 说团队正在完成编舞，准备下个月在附近音乐节表演 [[raw:D1:24]]
- 2023-02-08：Jon 确认音乐节演出成功，观众称赞他的舞步 [[raw:D5:2]]

## 不确定

无。两条证据互相印证，时间线和事件均清晰。
```

### 18 When did Gina launch an ad campaign for her store?

- 样本：conv-30
- 类型：temporal
- 标准答案：29 January, 2023
- 证据：D2:1
- judge：1
- 理由：候选回答明确给出了‘2023年1月29日’，与标准答案‘29 January, 2023’完全一致，且引用了证据原文中的时间信息，正确回答了问题的时间维度。
- 耗时：organize 1m4.476028708s / recall 8810ms / judge 2708ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月 29 日**（Session 2）为她自己的服装店启动了一次广告宣传（ad campaign）。

## 相关节点

- `memory/facts/gina-fashion-entrepreneur.md` — 第 20 行
- `memory/episodes/jon-gina-entrepreneur-journey.md` — Session 2（2023-01-29）

## 证据

- 记忆页记载："2023 年 1 月为服装店启动广告宣传" [[raw:D2:1]]
- 原始消息（2023-01-29）：Gina 说 "I just launched an ad campaign for my clothing store" [[raw:D2:1]]

## 不确定

无。时间、事件和证据均明确。
```

### 19 When was Jon in Paris?

- 样本：conv-30
- 类型：temporal
- 标准答案：28 January 2023
- 证据：D2:4
- judge：1
- 理由：候选回答正确推断出Jon在巴黎的时间为2023年1月28日，与标准答案一致，且符合证据原文（1月29日对话中的'yesterday'）。
- 耗时：organize 1m4.476028708s / recall 14717ms / judge 2102ms

```markdown
## 回忆结果

Jon 于 **2023年1月28日**（周六）在巴黎。

在 2023年1月29日的对话中，Jon 告诉 Gina："Oh, I've been to Paris yesterday!"，说明他去巴黎的时间是对话前一天——2023年1月28日。

## 相关节点

- `memory/facts/jon-dance-studio-founder.md` — 第38行已记录 "2023 年 1 月下旬去过巴黎旅游"
- `memory/episodes/jon-gina-entrepreneur-journey.md` — Session 2 (2023-01-29) 提及巴黎旅行

## 证据

- Jon 在 2023年1月29日说："Oh, I've been to Paris yesterday!" [[raw:D2:4]]
- Gina 回应确认提到巴黎 [[raw:D2:5]]

## 不确定

无。证据清晰，可直接确定具体日期。
```

### 20 When did Gina team up with a local artist for some cool designs?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D5:5
- judge：1
- 理由：候选回答给出了2023年2月8日，属于2023年2月，与标准答案February, 2023一致，正确回答了问题的时间维度。
- 耗时：organize 1m4.476028708s / recall 6269ms / judge 2964ms

```markdown
## 回忆结果

Gina 在 **2023年2月8日**（上午9:32，session_5）告诉 Jon，她刚刚与一位当地艺术家合作，为自己的线上服装店推出了一些很酷的设计。

## 相关节点

- `episodes/jon-gina-entrepreneur-journey.md`
- `facts/gina-fashion-entrepreneur.md`

## 证据

- [[raw:D5:5]] — Gina："I've been working hard on my online store and just teamed up with a local artist for some cool designs."

## 不确定

无。时间点和事件已在 raw evidence 中明确记录。
```

### 21 When did Maria donate her car?

- 样本：conv-41
- 类型：temporal
- 标准答案：21 December 2022
- 证据：D2:1
- judge：1
- 理由：候选回答正确指出时间为2022年12月21日，与标准答案一致，且符合证据原文中"yesterday"的推断。
- 耗时：organize 1m19.547594166s / recall 8000ms / judge 2566ms

```markdown
## 回忆结果

Maria 在 **2022 年 12 月 21 日** 捐出了她的旧车。她于 2022 年 12 月 22 日（session_2）告诉 John，前一天将自己经常去帮忙的一家流浪者收容所作为受捐方。

## 相关节点

- `facts/maria-profile.md`
- `topics/conv-locomo-03.md`

## 证据

- `[[raw:D2:1]]` — Maria 在 2022 年 12 月 22 日说："I donated my old car to a homeless shelter I volunteer at yesterday."

## 不确定

无。
```

### 22 What martial arts has John done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Kickboxing, Taekwondo
- 证据：D2:28, D1:4
- judge：1
- 理由：候选回答正确列出了Kickboxing和Taekwondo两种武术，与标准答案一致。
- 耗时：organize 1m19.547594166s / recall 9679ms / judge 1879ms

```markdown
## 回忆结果

John 练习过两种武术：

1. **Kickboxing（踢拳）** — 2022年12月时在做 kickboxing，并表示这让他精力充沛。
2. **Taekwondo（跆拳道）** — 2022年12月时练习跆拳道。

## 相关节点

- [[memory/facts/john-profile.md]] — 健身活动章节
- [[memory/topics/conv-locomo-03.md]]

## 证据

- [[raw:D1:4]] — John 说自己在做 kickboxing，感到精力充沛
- [[raw:D2:28]] — John 说自己要去练 taekwondo

## 不确定

无。两种武术均有明确的 raw evidence 支持。
```

### 23 What type of volunteering have John and Maria both done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Volunteering at a homeless shelter
- 证据：D3:5, D2:1
- judge：1
- 理由：候选回答明确提到两人都参与了庇护所志愿服务（homeless shelter），与标准答案“Volunteering at a homeless shelter”一致。补充描述“食物/餐食相关”不改变核心答案，且证据原文支持该判断。
- 耗时：organize 1m19.547594166s / recall 22774ms / judge 2984ms

```markdown
## 回忆结果

John 和 Maria 都参与过**食物/餐食相关的庇护所志愿服务**。两人曾在去年（2022年）一起做志愿者，Maria 描述为"如此充实的经历"，对应的照片显示两人在一个食物托盘前握手，指向庇护所或食物银行的食品分发活动。

## 相关节点

- [[episodes/maria-john-friendship.md]] — Session 9（2023-04-02）两人回忆一起做志愿者的经历
- [[facts/john-profile.md]] — John 在庇护所发放食物和物资、发起食物募捐
- [[facts/maria-profile.md]] — Maria 长期在庇护所做志愿者、组织餐食

## 证据

- Maria 问 John："Remember when we volunteered together last year? It was such a fulfilling experience." 配图为两人在食物托盘前握手 [[raw:D9:17]]
- John 回应："Yeah, I remember that! It was cool to see how our actions can make a big impact." [[raw:D9:18]]
- John 曾参加服务型群组，前往庇护所发放食物和物资 [[raw:D3:5]]
- Maria 长期在流浪者庇护所做志愿者，组织餐食供应 [[raw:D11:14]]

## 不确定

两人一起做志愿者的具体日期（2022年何时）和所在机构名称未见记录。
```

### 24 When did John join the online support group?

- 样本：conv-41
- 类型：temporal
- 标准答案：The week before 1 January 2023
- 证据：D3:1
- judge：1
- 理由：候选回答指出John在2022年12月最后一周加入，与标准答案“the week before 1 January 2023”语义一致，正确回答了时间维度。
- 耗时：organize 1m19.547594166s / recall 11780ms / judge 2605ms

```markdown
## 回忆结果

John 在 **2022年12月最后一周**（大约 2022年12月25日前后）加入了一个服务导向的线上支持群组（service-focused online group）。他在 2023年1月1日的对话中提及此事，称 "I joined a service-focused online group **last week**"。

## 相关节点

- memory/facts/john-profile.md（第40行）
- memory/episodes/maria-john-friendship.md（session_3）

## 证据

- [[raw:D3:1]] — John 在 2023-01-01 对话中说 "I joined a service-focused online group last week"

## 不确定

无。原始证据明确给出了加入时间（"last week" relative to 2023-01-01）和群组性质。
```

### 25 When did Maria go to the beach?

- 样本：conv-41
- 类型：temporal
- 标准答案：December 2022
- 证据：D3:15
- judge：1
- 理由：候选回答明确给出了时间“2022年12月”，与标准答案“December 2022”一致，并引用了相关证据，正确回答了问题的核心时间维度。
- 耗时：organize 1m19.547594166s / recall 15926ms / judge 2243ms

```markdown
## 回忆结果

Maria 在 **2022年12月**（上个月）去了海滩看日落。她在 2023年1月1日（session_3）与 John 的对话中分享了一张自己在海滩拍摄的日落照片，说那是"上个月"拍的，看日落让她感到平静。

## 相关节点

- [[facts/maria-profile.md]]
- [[episodes/maria-john-friendship.md]] — session_3（2023-01-01）
- [[topics/conv-locomo-03.md]]

## 证据

- [[raw:D3:14]] — Maria 在 2023年1月1日说："I took it at the beach last month. Watching the sunset was so peaceful…"
- [[raw:D3:15]] — John 回复称赞她的海滩照片

## 不确定

D8:5 中 Maria 在 2023年3月6日也曾分享一张"人在海滩走、带着冲浪板"的照片，但该消息语境是她回应 John 关于育儿的话题，图片描述未指明被拍的是 Maria 本人，无法确认那是 Maria 自己去海滩。
```

### 26 What items des John mention having as a child?

- 样本：conv-41
- 类型：single-hop
- 标准答案：A doll, a film camera
- 证据：D5:13, D3:15
- judge：1
- 理由：候选回答准确列出了约翰提到的童年物品：一个小玩偶（doll）和一台胶片相机（film camera），与标准答案一致。
- 耗时：organize 1m19.547594166s / recall 11542ms / judge 2477ms

```markdown
## 回忆结果

John 提到他小时候拥有以下物品：

1. **一个小玩偶/娃娃（a little doll）** — 让他感觉好起来，提醒他关心他人。
2. **一台胶片相机（a film camera）** — 他小时候用这台相机拍了很多海滩照片。

## 相关节点

- `facts/john-profile.md`
- `D5:13`
- `D3:15`

## 证据

- [[raw:D5:13]] — "I had a little doll like this and it always made me feel better."
- [[raw:D3:15]] — "It reminds me of the film camera I had as a kid, I took plenty of beach pics."

## 不确定

无。两条证据均直接来自 John 本人的原始消息，明确陈述了他童年时拥有的物品。
```

### 27 What might John's financial status be?

- 样本：conv-41
- 类型：multi-hop
- 标准答案：Middle-class or wealthy
- 证据：D5:5
- judge：1
- 理由：候选回答明确指出了John可能属于middle-class或wealthy阶层，与标准答案一致。补充的短期现金流压力不改变核心答案，符合非核心补充描述不影响评分的规则。
- 耗时：organize 1m19.547594166s / recall 26431ms / judge 3563ms

```markdown
## 回忆结果

John 可能属于 **middle-class（中产）或 wealthy（富裕）** 阶层，同时短期内有现金流压力。

**长期财务阶层**：John 曾对 Maria 说 **"My kids have so much and others don't"**（我的孩子拥有的很多，而别人没有），这是一个比较性资源陈述，说明他家在经济/物质条件上相对于周围社区明显充裕。此外，他带家人去太平洋西北海岸公路旅行、造访国家公园、参加音乐会，这些生活方式也与 middle-class 或 wealthy 相符。没有直接的收入或资产数字，但现有证据支持 **middle-class or wealthy** 的范围判断。

**短期现金流压力**：2023年4月他的车坏了，维修困难，他表示 **"putting a strain on my wallet"** 和 **"tough with car trouble and money problems"**。这是短期事件带来的资金紧张，不影响其长期阶层归属。

## 相关节点

- [[facts/john-profile.md]]
- [[episodes/maria-john-friendship.md]]

## 证据

- "My kids have so much and others don't" — 家庭资源充裕的相对表述 [[raw:D5:5]]
- 全家去太平洋西北海岸公路旅行、造访国家公园 [[raw:D11:5]]
- 带家人去公园野餐、听小提琴音乐会等家庭活动 [[raw:D8:8]] [[raw:D8:12]]
- 车坏了，维修造成钱包压力、资金困难 [[raw:D11:1]] [[raw:D11:3]]

## 不确定

- 没有直接的收入数字、资产数据、房产信息或职业/薪资描述，无法精确定位其具体财务阶层（如 upper-middle、wealthy 的具体程度）。判断基于比较性资源陈述和生活方式推断。
```

### 28 Who gave Maria's family money when she was younger and her family was going through tough times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Her aunt
- 证据：D6:9, D5:8
- judge：1
- 理由：候选回答明确指出是Maria的阿姨（auntie）在小时候家庭困难时给予经济帮助，与标准答案‘Her aunt’一致，且证据原文支持。
- 耗时：organize 1m19.547594166s / recall 8762ms / judge 2749ms

```markdown
## 回忆结果

Maria 小时候家里经济困难时，依靠她的**阿姨（auntie）**给予的经济帮助度过了难关。

## 相关节点

- [[memory/facts/maria-profile.md]] — Maria 人物事实
- [[memory/episodes/maria-john-friendship.md]] — Maria 与 John 的友谊历程

## 证据

- [[raw:D6:9]] — Maria 在 2023年2月5日的对话中说："When I was younger, we had some money problems and had to rely on outside help from our auntie."

## 不确定

无。证据明确，无需进一步核验。
```

### 29 When did Maria meet Jean?

- 样本：conv-41
- 类型：temporal
- 标准答案：February 24, 2023
- 证据：D7:1
- judge：1
- 理由：候选回答正确给出了2023年2月24日，与标准答案一致。
- 耗时：organize 1m19.547594166s / recall 11569ms / judge 3591ms

```markdown
## 回忆结果

Maria 于 **2023年2月24日**（在 2023-02-25 的会话中提及前一天）在流浪者庇护所（homeless shelter）做志愿者时结识了 Jean。

## 相关节点

- [[episodes/maria-john-friendship.md]] — session_7 (2023-02-25)
- [[facts/maria-profile.md]] — Maria 人物事实

## 证据

- Maria 在 2023-02-25 的会话中告诉 John："While volunteering yesterday, I met this amazing woman, Jean" [[raw:D7:5]]
- 同一会话开场标记日期为 2023-02-25 [[raw:D7:1]]
- Maria 补充描述 Jean 经历了离婚、失业、流离失所仍保持乐观 [[raw:D7:7]]

## 不确定

无。原始证据明确标有完整日期和事件经过。
```

### 30 What test has John taken multiple times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：The military aptitude test
- 证据：D8:18, D3:11
- judge：1
- 理由：候选回答正确指出John多次参加的测试是军事能力测试（military aptitude test），与标准答案一致。回答中提及的首次考试失败和重考细节与证据原文相符，核心答案正确。
- 耗时：organize 1m19.547594166s / recall 9744ms / judge 2873ms

```markdown
## 回忆结果

John 多次参加的测试是 **军事能力测试（military aptitude test）**。他于 2023 年初首次考试失利，随后在 2023 年 3 月重考并取得好成绩。

## 相关节点

- `facts/john-profile.md` — 教育与军考章节

## 证据

- 2023 年初 John 向 Maria 提及自己 failed the military aptitude test，感到压力很大 [[raw:D3:11]]
- 2023 年 3 月 John 告知 Maria 上周重考（retook the aptitude test），取得好成绩，渴望通过服役服务国家 [[raw:D8:18]]

## 不确定

无。两项证据均直接明确指向 military aptitude test，且重考逻辑清晰。
```