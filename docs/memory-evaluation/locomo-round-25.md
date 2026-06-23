# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T01:14:33+08:00
- 结束时间：2026-06-24T01:34:23+08:00
- 模型：deepseek-v4-flash
- sample_limit：5
- qa_limit：10
- 总体准确率：50/50 100.00%
- multi-hop：8/8 100.00%
- open-domain：2/2 100.00%
- single-hop：14/14 100.00%
- temporal：26/26 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答正确给出了2023年5月7日，与标准答案和证据原文一致。
- 耗时：organize 1m0.548279292s / recall 9473ms / judge 1972ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日**（即 2023年5月8日对话的前一天）参加了 LGBTQ+ 支持小组。

## 相关节点

- `episodes/conv-session-01.md` — 2023年5月8日会话

## 证据

- Caroline 在 2023年5月8日的对话中说："I went to a LGBTQ support group yesterday" [[raw:D1:3]]
- 她接着分享了支持小组让她感到被接纳并获得勇气做自己 [[raw:D1:7]]

## 不确定

无。证据清晰，日期可直接推算。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答正确给出了时间2022年，与标准答案一致；虽然证据原文图片描述为sunset，但Melanie口头陈述为sunrise，候选回答引用口头陈述，时间维度正确。
- 耗时：organize 1m0.548279292s / recall 7627ms / judge 3628ms

```markdown
## 回忆结果

Melanie 在 **2022年** 画了那幅湖景日出画。她在 2023年5月8日的会话中提到："I painted that lake sunrise last year!"（去年画的）。

## 相关节点

- `memory/episodes/conv-session-01.md`

## 证据

- [[raw:D1:14]] — Melanie: "Yeah, I painted that lake sunrise last year! It's special to me."（2023年5月8日会话中提及，画于2022年）

## 不确定

无。证据清晰，Melanie 自述画于去年（即2022年）。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到了Psychology和Counseling，与标准答案的Psychology和counseling certification核心一致。虽然没有直接提及‘certification’，但Counseling方向已包含其意，且补充细节不影响核心答案的正确性。
- 耗时：organize 1m0.548279292s / recall 24705ms / judge 3920ms

```markdown
## 回忆结果

Caroline 明确计划"continue my edu"（继续学业），她反复表达的核心方向是 **Psychology / Mental Health**（心理学/心理健康），具体聚焦于 **Counseling**（心理咨询），特别是面向 LGBTQ+ 群体（尤其是跨性别者）的咨询方向。

她曾参加 LGBTQ+ 心理咨询工作坊学习治疗方法和如何服务跨性别群体，并多次表示想用自己的经历帮助有类似困境的人。基于她的职业目标和已参与的培训活动，她在教育中最可能追求以下领域：
- **Psychology / Mental Health**（心理学/心理健康） — 上位学科
- **Counseling**（心理咨询），方向为 **LGBTQ+ / Trans-affirming counseling**（LGBTQ+ / 跨性别友好咨询）

## 相关节点
- `memory/facts/caroline.md`
- `memory/episodes/conv-session-01.md`
- `memory/episodes/conv-session-04.md`
- `memory/episodes/conv-session-05.md`
- `memory/episodes/conv-session-06.md`
- `memory/episodes/conv-session-07.md`

## 证据

- [[raw:D1:9]] — "Gonna continue my edu and check out career options"
- [[raw:D1:11]] — "I'm keen on counseling or working in mental health - I'd love to support those with similar issues."
- [[raw:D4:11]] — "Lately, I've been looking into counseling and mental health as a career."
- [[raw:D4:13]] — 参加 LGBTQ+ 心理咨询工作坊，关注治疗方法和如何服务跨性别群体
- [[raw:D6:3]] — "I've been looking into counseling or mental health work more."
- [[raw:D7:5]] — "I'm still looking into counseling and mental health jobs."
- [[raw:D7:7]] — 自己的心理健康经历和支持系统促使她选择 counseling / mental health 方向

## 不确定

未找到她是否已持有前置学位（如本科）或计划攻读具体学位类型（如 Master's in Counseling、certification 等）的直接证据。她说的"continue my edu"暗示已有一定教育基础，但具体学校和学位层级未知。
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答明确包含“收养机构 (Adoption agencies)”，与标准答案“Adoption agencies”一致，核心答案正确。额外补充的LGBTQ+心理咨询工作坊内容不影响对问题维度的回答，因此判为正确。
- 耗时：organize 1m0.548279292s / recall 14518ms / judge 3756ms

```markdown
## 回忆结果

Caroline 主要研究了两件事：

1. **收养机构 (Adoption agencies)** — Caroline 在研究收养机构，希望收养孩子组建家庭，并选择了一家支持 LGBTQ+ 群体的收养机构。她计划以单亲身份收养。
2. **LGBTQ+ 心理咨询工作坊 (LGBTQ+ counseling workshop)** — 她参加了针对跨性别群体的心理咨询工作坊，了解治疗方法以及如何最好地服务跨性别群体。

## 相关节点

- `memory/episodes/conv-session-02.md`
- `memory/episodes/conv-session-04.md`
- `memory/facts/caroline.md`

## 证据

- **[收养机构研究]** [[raw:D2:8]] — Caroline 正在研究收养机构，梦想组建家庭给有需要的孩子一个家。
- **[选择 LGBTQ+ 友好机构]** [[raw:D2:12]] — Caroline 选择了帮助 LGBTQ+ 群体的收养机构。
- **[心理咨询工作坊]** [[raw:D4:13]] — Caroline 参加 LGBTQ+ 心理咨询工作坊，了解跨性别群体治疗方法。

## 不确定

无。证据直接支持上述内容。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确阐述了Caroline是一名跨性别女性，与标准答案一致。
- 耗时：organize 1m0.548279292s / recall 10113ms / judge 1931ms

```markdown
## 回忆结果

Caroline 是一名 **跨性别女性**（transgender woman），原籍 **瑞典**（Sweden），约 2020 年开始性别过渡。她目前单身，正在研究收养机构，希望组建家庭。职业方向上，她目标从事 **心理咨询/心理健康工作**，特别关注 LGBTQ+ 群体和跨性别者。她活跃于 LGBTQ+ 社区，参加支持小组、在学校演讲、加入导师计划、组织艺术展，并加入活动家团体。个人兴趣包括学习钢琴、绘画、阅读（最爱《Becoming Nicole》），喜欢的颜色是蓝色。她有一位朋友 Melanie，两人在 2023 年 5 月至 8 月间有 11 段友好对话。

## 相关节点

- [[facts/caroline.md]]
- [[topics/caroline-melanie-friendship.md]]
- [[current.md]]
- [[episodes/conv-session-01.md]]

## 证据

- 跨性别女性，约三年前（2020年）开始性别过渡 [[raw:D3:1]]
- 原籍瑞典，约四年前（2019年）移居现居住国 [[raw:D3:13]]
- 目标从事心理咨询/心理健康工作，特别希望帮助 LGBTQ+ 群体 [[raw:D1:11]] [[raw:D4:11]] [[raw:D4:13]]
- 单身，正在研究收养机构，希望组建家庭 [[raw:D2:8]] [[raw:D2:14]]
- 参加 LGBTQ+ 支持小组、学校演讲、骄傲游行、导师计划、艺术展 [[raw:D1:3]] [[raw:D3:1]] [[raw:D5:1]] [[raw:D9:2]] [[raw:D9:12]]
- 加入"Connected LGBTQ Activists"活动家团体 [[raw:D10:3]]
- 学习钢琴 [[raw:D5:5]]，喜欢蓝色 [[raw:D8:11]]，阅读《Becoming Nicole》 [[raw:D7:11]]

## 不确定

无。Caroline 的身份信息在记忆中有充分的事实和原始证据支撑。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答给出的时间2023年5月20日（星期六）与证据原文‘last Saturday’一致，而标准答案‘The sunday before 25 May 2023’与证据原文冲突，以证据原文为准，故判score=1，并注明gold_conflict。
- 耗时：organize 1m0.548279292s / recall 7656ms / judge 3883ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（星期六）** 参加了一场心理健康慈善跑（charity race for mental health）。

## 相关节点

- `episodes/conv-session-02.md`

## 证据

- [[raw:D2:1]] — Melanie 在 2023年5月25日的会话中称 "I ran a charity race for mental health **last Saturday**"，即 2023年5月20日。

## 不确定

无。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划在2023年6月去露营，与标准答案‘June 2023’及证据原文‘next month’（从5月25日算起）一致，时间正确。
- 耗时：organize 1m0.548279292s / recall 15601ms / judge 2019ms

```markdown
## 回忆结果

Melanie 在 2023 年 5 月 25 日（Session 2）提到她正在计划 **下个月（2023 年 6 月）** 带家人去露营。

## 相关节点

- [[episodes/conv-session-02.md]]
- [[episodes/conv-session-10.md]]
- [[facts/melanie.md]]

## 证据

- 2023 年 5 月 25 日，Melanie 说："We're thinking about going camping next month." [[raw:D2:7]]

## 不确定

- 没有证据显示她在 2023 年 7 月之后有明确的未来露营计划。她在 Session 10（7 月 20 日）提及的是家庭露营的夏日传统和去年的 Perseid 流星雨回忆，而非具体的未来计划。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确给出Caroline的恋情状态为单身，与标准答案一致，并引用了证据原文支持。
- 耗时：organize 1m0.548279292s / recall 10294ms / judge 1876ms

```markdown
## 回忆结果

Caroline 目前是**单身**（single）。她曾经历一段艰难的分手（a tough breakup），之后一直单身，并正在以单亲身份研究收养机构，希望组建家庭。

## 相关节点

- [[facts/caroline.md]]
- [[episodes/conv-session-02.md]]
- [[episodes/conv-session-03.md]]

## 证据

- 单身，正在研究收养机构，希望为有需要的孩子提供爱 [[raw:D2:8]] [[raw:D2:14]]
- 坦言"作为单亲家长会很艰难，但愿意接受挑战" [[raw:D2:14]]
- 提及经历了一次艰难的分手 [[raw:D3:13]]

## 不确定

无。Caroline 的单身状态有多条原始消息直接支持。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答给出的时间范围“2023年5月底至6月初”与标准答案“The week before 9 June 2023”语义上一致（均指向同一周），且符合证据原文中“last week”的推断。问题类型为temporal，时间正确即为正确，其他描述差异不影响评分。
- 耗时：organize 1m0.548279292s / recall 9753ms / judge 7634ms

```markdown
## 回忆结果

Caroline 在 2023年6月9日的会话中提到，她 **上周（last week）** 在一所学校做了一场演讲，分享她的跨性别旅程和出柜后的成长，并鼓励学生参与 LGBTQ+ 社区。据此推算，演讲时间约为 **2023年5月底至6月初**。

## 相关节点

- `episodes/conv-session-03.md`：2023年6月9日的会话，Caroline 提及学校演讲

## 证据

- 会话日期为 2023年6月9日，Caroline 在会话中称学校活动发生在 "last week" [[raw:D3:1]]
- Caroline 在演讲中分享了个人经历、struggles 以及出柜后的成长，现场观众产生共鸣 [[raw:D3:3]]

## 不确定

无。会话日期和 "last week" 表述清楚，可推断演讲时间约为 2023年5月底至6月初。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答正确给出了与标准答案一致的时间：6月9日前一周（约6月2-3日），符合证据原文D3:11中的'last week'。尽管候选回答额外提到了另一个后续活动，但不影响核心答案的正确性。
- 耗时：organize 1m0.548279292s / recall 18272ms / judge 5760ms

```markdown
Now I have enough to answer. Let me compile the findings.

## 回忆结果

Caroline mentioned two specific meetups with her friends, family, and mentors during the 11-session conversation series:

1. **Early June 2023 (around June 2–3)** — Caroline shared a photo from a meetup with friends, family, and mentors "last week" during Session 3 on **June 9, 2023**. She called them her "rocks" who motivate and strengthen her.

2. **Late June / early July 2023 (around June 29–July 5)** — Caroline mentioned she had a picnic with friends and family "last week" during Session 6 on **July 6, 2023**, describing how their support made all the difference in her transition.

## 相关节点

- `episodes/conv-session-03.md`
- `episodes/conv-session-06.md`
- `facts/caroline.md`

## 证据

- `[[raw:D3:11]]` — Session 3 (June 9, 2023): Caroline says "My friends, family and mentors are my rocks … Here's a pic from when we met up last week!" with a photo of a family in a yard.
- `[[raw:D6:11]]` — Session 6 (July 6, 2023): Caroline says "We even had a picnic last week!" with a photo of a group of women on a blanket in a park, in context of how friends and family help with her transition.
- `[[raw:D6:13]]` — Caroline reiterates that "this support network has been amazing" with love, guidance, and acceptance.

## 不确定

- The exact dates of the two meetups are only given as "last week" relative to the session dates (June 9 and July 6, 2023), so the precise day within those weeks is not specified.
- No additional meetups with friends, family, or mentors beyond these two were mentioned in the recorded conversations.
```

### 11 When Jon has lost his job as a banker?

- 样本：conv-30
- 类型：temporal
- 标准答案：19 January, 2023
- 证据：D1:2
- judge：1
- 理由：候选回答正确给出了时间2023年1月19日，与标准答案一致，且引用了证据原文中的'yesterday'逻辑。非核心描述差异不影响时间答案的正确性。
- 耗时：organize 1m10.444026875s / recall 11686ms / judge 2510ms

```markdown
## 回忆结果

Jon 在 **2023年1月19日** 失去了银行家工作。他在2023年1月20日的对话中告诉 Gina "Lost my job as a banker yesterday"。

## 相关节点

- [[facts/conv30-jon-gina-entrepreneurship.md]]
- [[episodes/conv30-sessions.md]]

## 证据

- [[raw:D1:2]] — Jon 在 2023年1月20日说 "Lost my job as a banker yesterday"

## 不确定

无。raw evidence 明确支持日期为 2023年1月19日。
```

### 12 When Gina has lost her job at Door Dash?

- 样本：conv-30
- 类型：temporal
- 标准答案：January, 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确给出2023年1月，与标准答案'January, 2023'一致，且证据原文支持该时间。
- 耗时：organize 1m10.444026875s / recall 7567ms / judge 1767ms

```markdown
## 回忆结果

Gina 在 **2023年1月** 失去了 Door Dash 的工作。

## 相关节点

- [[facts/conv30-jon-gina-entrepreneurship.md]]
- [[episodes/conv30-sessions.md]]

## 证据

- 2023年1月20日对话中，Gina 说："I also lost my job at Door Dash this month." [[raw:D1:3]]

## 不确定

无。时间明确，证据直接。
```

### 13 How do Jon and Gina both like to destress?

- 样本：conv-30
- 类型：open-domain
- 标准答案：by dancing
- 证据：D1:7, D1:6
- judge：1
- 理由：候选回答明确指出Jon和Gina都通过舞蹈（包括当代舞）来减压，与标准答案‘by dancing’一致，且证据原文支持这一结论。
- 耗时：organize 1m10.444026875s / recall 12009ms / judge 2424ms

```markdown
## 回忆结果

Jon 和 Gina 都通过**舞蹈（当代舞）**来减压。

- **Jon**：舞蹈是从小到大的"stress-buster"（减压器），舞动能让他感觉良好。
- **Gina**：舞蹈是她的"stress fix"，一跳舞烦恼就消散；她也会用"dance it out"的方式释放压力。

## 相关节点

- [[facts/conv30-jon-gina-entrepreneurship.md]]
- [[episodes/conv30-sessions.md]]

## 证据

- [[raw:D1:8]] — Jon 说当代舞 expressive and powerful
- [[raw:D1:9]] — Gina 说当代舞 expressive and graceful
- [[raw:D11:5]] — Jon 说 dance has been his "stress-buster since childhood"
- [[raw:D11:6]] — Gina 说 "Dance is my stress fix too. As soon as I start, all my worries vanish."
- [[raw:D10:6]] — Gina 说 "I dance it out" 来保持动力

## 不确定

无。证据清晰一致。
```

### 14 What do Jon and Gina both have in common?

- 样本：conv-30
- 类型：single-hop
- 标准答案：They lost their jobs and decided to start their own businesses.
- 证据：D1:2, D1:3, D1:4, D2:1
- judge：1
- 理由：候选回答明确包含了两人都失业并决定创业的核心共同点，与标准答案语义一致。虽然额外列举了其他共同点，但不影响核心答案的正确性。
- 耗时：organize 1m10.444026875s / recall 12912ms / judge 3747ms

```markdown
## 回忆结果

Jon 和 Gina 有以下共同点：

1. **两人都热爱当代舞（contemporary dance）** — 这是他们友谊的核心纽带。Jon 说当代舞是他的最爱，Gina 也表示当代舞最打动她 [[raw:D1:8]] [[raw:D1:9]]。

2. **两人在 2023 年 1 月先后失业** — Jon 失去银行家工作，Gina 失去 Door Dash 工作 [[raw:D1:2]] [[raw:D1:3]]。

3. **两人都把失业转化为创业动力** — Jon 创办舞蹈工作室，Gina 创办服装店（实体+线上），将各自对舞蹈和时尚的热爱融入事业 [[raw:D1:4]] [[raw:D2:1]]。

4. **两人都曾是获奖舞者** — Jon 带领舞团在本地比赛获第一名 [[raw:D1:16]]；Gina 15 岁时凭当代舞作品"Finding Freedom"在地区赛获第一名 [[raw:D1:17]] [[raw:D1:19]]。

5. **两人是亲密朋友，持续互相鼓励** — 2023 年 1–5 月保持至少 12 次对话，互为精神支柱和创业伙伴。

## 相关节点

- [[facts/conv30-jon-gina-entrepreneurship.md]]
- [[topics/people.md]]
- [[episodes/conv30-sessions.md]]

## 证据

- [[raw:D1:2]] — Jon 失业
- [[raw:D1:3]] — Gina 失业
- [[raw:D1:8]] — Jon 最喜爱当代舞
- [[raw:D1:9]] — Gina 也最爱当代舞
- [[raw:D1:16]] — Jon 舞团本地比赛第一名
- [[raw:D1:17]] — Gina 舞团地区赛第一名
- [[raw:D1:19]] — Gina 作品"Finding Freedom"

## 不确定

无。以上共同点均有直接的 raw evidence 支持。
```

### 15 Why did Jon decide to start his dance studio?

- 样本：conv-30
- 类型：open-domain
- 标准答案：He lost his job and decided to start his own business to share his passion.
- 证据：D1:2, D1:4
- judge：1
- 理由：候选回答准确包含了标准答案中的两个核心原因：失业后创业以及分享对舞蹈的热爱，与证据原文一致。
- 耗时：organize 1m10.444026875s / recall 11000ms / judge 2757ms

```markdown
## 回忆结果

Jon 决定创办舞蹈工作室有两个核心原因：

1. **失业后创业转机** — 2023年1月20日，Jon 被银行裁员，他把这次失业转化为创业的契机，决定做自己的生意。
2. **从小对舞蹈的热爱** — Jon 自幼热爱舞蹈，舞蹈一直是他的 passion 和 escape（热情和逃离方式）。他希望开办舞蹈工作室，教别人跳舞，把舞蹈带来的 joy（喜悦）传递给他人。

## 相关节点

- [[facts/conv30-jon-gina-entrepreneurship.md]]
- [[episodes/conv30-sessions.md]]
- [[topics/people.md]]

## 证据

- [[raw:D1:2]] — Jon 提到前一天被银行裁员，决定自己创业
- [[raw:D1:6]] — Jon 说从小热爱舞蹈，想开舞蹈工作室教别人 dance joy
- [[raw:D1:8]] — Jon 提到喜欢当代舞（contemporary），舞蹈是表达自我的方式

## 不确定

无。原始证据直接且清晰地回答了原因。
```

### 16 What Jon thinks the ideal dance studio should look like?

- 样本：conv-30
- 类型：single-hop
- 标准答案：By the water, with natural light and Marley flooring
- 证据：D1:20, D2:4, D2:8
- judge：1
- 理由：候选回答正确包含了标准答案中的三个核心要素：临水（by the water）、自然光（natural light）和Marley地板（Marley flooring），尽管还补充了downtown位置和空间大小等额外细节，但核心答案与标准答案一致。
- 耗时：organize 1m10.444026875s / recall 14059ms / judge 3170ms

```markdown
## 回忆结果

Jon 理想中的舞蹈工作室包含两方面：

- **愿景概念**：临水／海景工作室（a room with a view of the ocean），他在 Session 1 展示了一张构想图，描绘了能看到海洋的房间，配有瑜伽垫。
- **实际场地要求**：downtown 位置（交通便利）、充足 natural light、足够大小的空间、Marley 地板（防滑有弹性、耐用易清洁）。

## 相关节点

- [[facts/conv30-jon-gina-entrepreneurship.md]]
- [[episodes/conv30-sessions.md]]

## 证据

- [[raw:D1:20]] — Jon 展示理想中海边舞蹈工作室构想图，描述为 a room with a view of the ocean
- [[raw:D2:6]] — Jon 偏好 downtown 位置、natural light，需检查面积和地板质量
- [[raw:D2:8]] — Jon 倾向 Marley 地板，grippy、可自由移动、耐用易清洁

## 不确定

无。证据直接覆盖了 Jon 对理想舞蹈工作室的愿景和具体场地偏好。
```

### 17 When is Jon's group performing at a festival?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D1:24
- judge：1
- 理由：候选回答给出的时间范围包含2023年2月，与标准答案'February, 2023'一致。
- 耗时：organize 1m10.444026875s / recall 14595ms / judge 3236ms

```markdown
## 回忆结果

Jon 的舞蹈团在 **2023年2月上旬**（1月20日至2月8日之间）在一个附近的 festival 上进行了表演。

Jon 在 **2023年1月20日**（Session 1）提到正在为一月后的附近 festival 编排舞蹈（"performing at a nearby festival next month"）。到 **2023年2月8日**（Session 5）时，他已向 Gina 报告 festival 表演很成功，观众好评如潮。

## 相关节点

- `episodes/conv30-sessions.md` — Session 1 (2023-01-20) 和 Session 5 (2023-02-08)
- `facts/conv30-jon-gina-entrepreneurship.md` — Jon 的舞蹈工作室活动

## 证据

- [[raw:D1:24]] — 2023-01-20：Jon 说 "Finishing up choreography to perform at a nearby festival next month."
- [[raw:D5:2]] — 2023-02-08：Jon 说 "Remember the festival I told you about? Had that performance and it was awesome."

## 不确定

原始消息没有给出 festival 的具体日期，只知道表演发生在 **2023年1月20日至2月8日之间**。无法确定 exact 日期。
```

### 18 When did Gina launch an ad campaign for her store?

- 样本：conv-30
- 类型：temporal
- 标准答案：29 January, 2023
- 证据：D2:1
- judge：1
- 理由：候选回答正确给出了广告活动推出的日期为2023年1月29日，与标准答案一致。
- 耗时：organize 1m10.444026875s / recall 7340ms / judge 1621ms

```markdown
## 回忆结果

Gina 在 **2023年1月29日**（Session 2）为她的服装店推出了一次 ad campaign。

## 相关节点

- [[episodes/conv30-sessions.md]] — Session 2 (2023-01-29)
- [[facts/conv30-jon-gina-entrepreneurship.md]]

## 证据

- [[raw:D2:1]] — 2023年1月29日，Gina 对 Jon 说："I just launched an ad campaign for my clothing store in hopes of growing the business."

## 不确定

无。时间点和内容均通过 raw evidence 确认。
```

### 19 When was Jon in Paris?

- 样本：conv-30
- 类型：temporal
- 标准答案：28 January 2023
- 证据：D2:4
- judge：1
- 理由：候选回答正确给出了Jon在巴黎的时间是2023年1月28日，与标准答案一致，且基于证据原文中的'yesterday'推理正确。
- 耗时：organize 1m10.444026875s / recall 8508ms / judge 2046ms

```markdown
## 回忆结果

Jon 在 **2023年1月28日**（周六）在巴黎。他在2023年1月29日的对话中提到"昨天刚去过巴黎"。

## 相关节点

- [[episodes/conv30-sessions.md]]（Session 2 — 2023-01-29）
- [[facts/conv30-jon-gina-entrepreneurship.md]]

## 证据

- [[raw:D2:4]] — Jon 在2023年1月29日的对话中说："I've been to Paris yesterday!"

## 不确定

无。日期可直接从 raw evidence 确认。
```

### 20 When did Gina team up with a local artist for some cool designs?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D5:5
- judge：1
- 理由：候选回答给出的日期2023年2月8日属于标准答案的2023年2月范围内，且与证据原文一致，正确回答了时间维度。
- 耗时：organize 1m10.444026875s / recall 8114ms / judge 3662ms

```markdown
## 回忆结果

Gina 在 **2023年2月8日**（Session 5）与一位本地艺术家（local artist）合作，为其线上服装店推出了新设计。

## 相关节点

- `episodes/conv30-sessions.md` — Session 5 (2023-02-08)
- `facts/conv30-jon-gina-entrepreneurship.md` — Gina 的服装事业

## 证据

- [[raw:D5:5]] — Gina 在 2023年2月8日告诉 Jon："I've been working hard on my online store and just teamed up with a local artist for some cool designs."

## 不确定

无。原始消息明确记录了合作日期和内容。
```

### 21 When did Maria donate her car?

- 样本：conv-41
- 类型：temporal
- 标准答案：21 December 2022
- 证据：D2:1
- judge：1
- 理由：候选回答正确给出了捐赠日期为2022年12月21日，与标准答案一致。
- 耗时：organize 55.470787s / recall 8315ms / judge 1590ms

```markdown
根据原始消息证据：

**Maria 在 2022年12月21日** 捐出了她的旧车。

证据来自 2022年12月22日的会话中她亲口说："I donated my old car to a homeless shelter I volunteer at **yesterday**."（她把车捐给了她做志愿者的那家收容所。）

## 回忆结果

Maria 在 **2022年12月21日** 将自己的旧车捐给了她长期做志愿者的 homeless shelter（无家可归者收容所）。

## 相关节点

- [[facts/maria.md]]

## 证据

- [[raw:D2:1]] — Maria 在 2022年12月22日说 "I donated my old car... yesterday"，即 2022年12月21日捐车

## 不确定

无。证据明确显示了捐车时间。
```

### 22 What martial arts has John done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Kickboxing, Taekwondo
- 证据：D2:28, D1:4
- judge：1
- 理由：候选回答正确列出了Kickboxing和Taekwondo，与标准答案一致，且明确区分了瑜伽不属于武术。核心答案正确。
- 耗时：organize 55.470787s / recall 14002ms / judge 1582ms

```markdown
## 回忆结果

John 练习过的 martial arts（格斗/搏击类运动）有：

- **Kickboxing（搏击操/踢拳）**—— 2022年12月时他正在做 kickboxing，表示这项运动让他精力充沛。
- **Taekwondo（跆拳道）**—— 2022年12月他提到要去练 taekwondo。

此外 John 也练 **yoga（瑜伽，初级周末班）**，但瑜伽不属于 martial arts。

## 相关节点

- `memory/facts/john.md`

## 证据

- `[[raw:D1:4]]` — "I'm doing kickboxing and it's giving me so much energy."
- `[[raw:D2:28]]` — "I'm off to do some taekwondo!"
- `[[raw:D10:1]]` / `[[raw:D10:5]]` / `[[raw:D10:7]]` — 开始周末初级瑜伽班（非 martial art，仅供参考）

## 不确定

无需核验其他证据。
```

### 23 What type of volunteering have John and Maria both done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Volunteering at a homeless shelter
- 证据：D3:5, D2:1
- judge：1
- 理由：候选回答明确指出John和Maria都参与过homeless shelter志愿服务，与标准答案一致。
- 耗时：organize 55.470787s / recall 20034ms / judge 2075ms

```markdown
## 回忆结果

John 和 Maria 都参与过 **homeless shelter（无家可归者收容所）志愿服务**。

- **Maria** 长期在 homeless shelter 做志愿者，包括组织活动、演讲、捐车、准备餐食等。
- **John** 随其服务导向的线上群组前往 homeless shelter 发放食物和物资，并为有需要的孩子组织了玩具募捐（toy drive）。
- Maria 还曾提到两人去年一起做过志愿服务。

## 相关节点

- [[facts/maria.md]]
- [[facts/john.md]]

## 证据

- [[raw:D1:3]] — Maria: "Been busy volunteering at the homeless shelter"
- [[raw:D7:3]] — Maria: "I've been volunteering at a homeless shelter"
- [[raw:D8:21]] — Maria: "volunteering at the homeless shelter"
- [[raw:D3:5]] — John: "We went to a homeless shelter to give out food and supplies. We also organized a toy drive for kids in need."
- [[raw:D9:17]] — Maria: "Remember when we volunteered together last year?"

## 不确定

无。已找到两人共同参与 shelter-related volunteering 的直接证据。
```

### 24 When did John join the online support group?

- 样本：conv-41
- 类型：temporal
- 标准答案：The week before 1 January 2023
- 证据：D3:1
- judge：1
- 理由：候选回答给出的时间“2022年12月最后一周（约2022年12月下旬）”与标准答案“The week before 1 January 2023”含义一致，且符合证据原文D3:1中John说的“last week”（上周）相对于2023年1月1日。候选回答中对群组描述的差异不影响时间维度的判断。
- 耗时：organize 55.470787s / recall 15610ms / judge 2603ms

```markdown
## 回忆结果

John 在 **2022年12月最后一周**（约 2022 年 12 月下旬）加入了一个以服务为导向的线上群组。他在 2023 年 1 月 1 日的对话中提到自己"上周"（last week）加入了该群组。

## 相关节点

- `memory/facts/john.md`（第26行）
- 原始消息 `D3:1`、`D3:3`

## 证据

- `[[raw:D3:1]]` — John 在 2023 年 1 月 1 日说："I joined a service-focused online group last week"

## 不确定

- 原始消息中 John 描述的群组是 "service-focused online group"（以服务为导向的线上群组），而非直接使用 "online support group" 一词，但该群组具有互相支持、分享故事和鼓励的性质。
```

### 25 When did Maria go to the beach?

- 样本：conv-41
- 类型：temporal
- 标准答案：December 2022
- 证据：D3:15
- judge：1
- 理由：{"score":1,"reason":"候选回答明确给出Maria于2022年12月去海滩，与标准答案December 2022一致，且引用了证据中的"last month"推断，正确回答了时间维度的询问。"}
- 耗时：organize 55.470787s / recall 18951ms / judge 2477ms

```markdown
## 回忆结果

Maria 于 **2022 年 12 月**（December 2022）去了海滩。她在 2023 年 1 月 1 日的对话中提到，自己在海滩拍了一张日落照片。

## 相关节点

- `memory/facts/maria.md`（第 35 行提及喜欢海滩放松）
- `memory/facts/maria.md`（[[raw:D3:14]]）

## 证据

- [[raw:D3:14]] — 2023 年 1 月 1 日，Maria 说："I took it at the beach last month."（上个月在海滩拍的），即 2022 年 12 月。

## 不确定

- 没有更精确的日期（具体哪一天），只知道是 2022 年 12 月（last month before January 1, 2023）。
- D8:5（3 月 6 日）中 Maria 描述了一张有人在海滩冲浪的照片，但不确定是她本人还是别人，不能作为她再次去海滩的明确证据。
```

### 26 What items des John mention having as a child?

- 样本：conv-41
- 类型：single-hop
- 标准答案：A doll, a film camera
- 证据：D5:13, D3:15
- judge：1
- 理由：候选回答正确列出了John小时候拥有的两样物品：小玩偶和胶片相机，与标准答案一致。
- 耗时：organize 55.470787s / recall 10897ms / judge 2130ms

```markdown
## 回忆结果

John 提到小时候拥有以下物品：

1. **film camera（胶片相机）** — 他曾有一台胶片相机，拍过很多海滩照片。
2. **little doll（小玩偶）** — 他小时候有一个类似的小玩偶，玩偶让他感觉更好。

## 相关节点

- `memory/facts/john.md`（第11行）
- `memory/facts/john.md` — 由 `D5:13` 补充

## 证据

- [[raw:D3:15]] — "It reminds me of the film camera I had as a kid, I took plenty of beach pics."
- [[raw:D5:13]] — "I had a little doll like this and it always made me feel better."

## 不确定

无。两件物品均有明确原始证据支持。
```

### 27 What might John's financial status be?

- 样本：conv-41
- 类型：multi-hop
- 标准答案：Middle-class or wealthy
- 证据：D5:5
- judge：1
- 理由：候选回答明确指出John的财务状况属于middle-class到wealthy的范围，与标准答案"Middle-class or wealthy"一致，并引用了证据原文支持，因此正确回答了问题。
- 耗时：organize 55.470787s / recall 19891ms / judge 1885ms

```markdown
## 回忆结果

John 的财务状况很可能属于 **middle-class 到 wealthy** 的范围。他的家庭在经济上相较他人更宽裕，但并非完全没有短期资金压力。

**长期阶层判断：** John 曾表示 "My kids have so much and others don't"（我的孩子们拥有很多，而别的孩子没有），表明他的家庭能够为孩子提供超出周围平均水平的生活条件，这是中产及以上阶层的正向线索。此外，他完成了大学学位、支持三个孩子（含一岁幼子）的家庭、安排公路旅行和家庭活动，这些也指向稳定的 middle-class 生活方式。

**短期现金流压力：** 2023年4月，John 的车抛锚维修导致钱包吃紧（"putting a strain on my wallet"）——但这属于短期突发事件，不足以改变长期阶层判断。

**未提及** 具体职业/收入水平或资产规模，因此无法精确定位到中产具体哪个层次或是否 wealthy。

## 相关节点

- facts/john.md
- current.md

## 证据

- [[raw:D5:5]] — "My kids have so much and others don't"（正向资源比较）
- [[raw:D11:1]] — 汽车抛锚导致钱包吃紧（短期资金压力）

## 不确定

- 缺少 John 的具体职业、收入水平、资产规模或房产等直接证据，无法将财务状况精确定位到具体阶层（如 lower-middle、upper-middle 或 wealthy）。
```

### 28 Who gave Maria's family money when she was younger and her family was going through tough times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Her aunt
- 证据：D6:9, D5:8
- judge：1
- 理由：候选回答明确指出是Maria的阿姨（aunt）在小时候家庭困难时提供了帮助，与标准答案'Her aunt'一致。
- 耗时：organize 55.470787s / recall 8603ms / judge 2038ms

```markdown
## 回忆结果

Maria 的 **阿姨（aunt）** 在她小时候家里经济困难时提供了帮助。

## 相关节点

- `facts/maria.md`（第10–11行）

## 证据

- `[[raw:D5:8]]` — Maria说："My aunt...used to help my family out when we were struggling."
- `[[raw:D6:9]]` — Maria说小时候家里有经济问题，"had to rely on outside help from our auntie."

## 不确定

无。证据直接、一致且充分。
```

### 29 When did Maria meet Jean?

- 样本：conv-41
- 类型：temporal
- 标准答案：February 24, 2023
- 证据：D7:1
- judge：1
- 理由：候选回答明确给出了日期“2023年2月24日”，与标准答案“February 24, 2023”一致。问题类型为temporal，关注时间维度，候选回答的核心时间正确。虽然候选回答引用的具体证据未完全出现在题目提供的证据原文中，但其推断逻辑合理且未与任何证据原文矛盾，因此判为正确。
- 耗时：organize 55.470787s / recall 15954ms / judge 10401ms

```markdown
## 回忆结果

Maria 在 homeless shelter（无家可归者收容所）做志愿者时遇到了 Jean。根据会话时间（session 7, 2023年2月25日），她说 **"While volunteering yesterday"**，因此相遇日期是 **2023年2月24日**。

## 相关节点

- [[facts/maria.md]] — Maria 人物事实
- [[topics/people.md]] — 人物主题索引

## 证据

- [[raw:D7:5]] — "While volunteering yesterday, I met this amazing woman, Jean"（会话时间 2023年2月25日，昨日即2月24日）
- [[raw:D7:7]] — "She had a tough time, going through a divorce, losing her job, and ending up homeless."

## 不确定

无。证据直接支持相遇日期。
```

### 30 What test has John taken multiple times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：The military aptitude test
- 证据：D8:18, D3:11
- judge：1
- 理由：候选回答明确指出John多次参加的测试是military aptitude test，与标准答案一致，且证据原文支持。时间细节的补充不改变核心答案。
- 耗时：organize 55.470787s / recall 8399ms / judge 2299ms

```markdown
## 回忆结果

John 多次参加的测试是 **military aptitude test（军事能力测试）**。

- 2023年1月：John 首次参加该测试未通过，感到压力。
- 2023年3月：他重考该测试并取得好成绩。

## 相关节点

- [[facts/john.md]] — John 人物事实页
- [[topics/people.md]] — 人物主题索引

## 证据

- [[raw:D3:11]] — John 说 "after I failed the military aptitude test recently, I've been feeling a bit stressed out"
- [[raw:D8:18]] — John 说 "Last week I retook the aptitude test with some great results"

## 不确定

无。
```

### 31 Is it likely that Nate has friends besides Joanna?

- 样本：conv-42
- 类型：multi-hop
- 标准答案：Yesteammates on hisvideo game team.
- 证据：D1:7
- judge：1
- 理由：候选回答明确回答“是的”，并列举了包括CS:GO战队队友在内的多种证据，核心答案与标准答案一致，且符合证据原文中Nate提及团队的内容。
- 耗时：organize 1m35.390873375s / recall 18525ms / judge 5504ms

```markdown
## 回忆结果

是的，Nate 非常可能除了 Joanna 之外还有其他朋友。多条 raw evidence 直接显示 Nate 拥有自己的社交圈：

- **为朋友做冰激凌**：Nate 为一位朋友（"my friend"）做了冰激凌，对方很喜欢。
- **与朋友玩 Street Fighter**：Nate 说自己经常和朋友们（"my friends"）一起玩 Street Fighter，这是他参加本地比赛的原因。
- **有 CS:GO 战队队友**：Nate 提到和"my team"一起打 CS:GO 比赛。
- **在赛事中认识了新朋友**：Nate 在电竞赛事中结识了圈子外的新朋友，并觉得他们很酷。

这些证据覆盖了朋友（朋友个体与朋友们群体）、战队队友、赛事社交圈，说明 Nate 拥有独立于 Joanna 的社交关系。

## 相关节点

- [[memory/facts/nate.md]]
- [[memory/episodes/joanna-nate-conversations.md]]

## 证据

- [[raw:D4:1]] — Nate 给一位朋友做冰激凌，对方很喜欢
- [[raw:D10:6]] — Nate 称常和"my friends"一起玩 Street Fighter
- [[raw:D1:7]] — Nate 说"me and my team"在 CS:GO 比赛中玩得很开心
- [[raw:D2:16]] — Nate 在赛事中结识了新朋友，觉得他们很酷

## 不确定

无。证据直接支持 Nate 有除了 Joanna 之外的朋友。
```

### 32 When did Joanna first watch "Eternal Sunshine of the Spotless Mind?

- 样本：conv-42
- 类型：temporal
- 标准答案：2019
- 证据：D1:18
- judge：1
- 理由：候选回答推断出第一次观看时间为3年前即2019年初，与标准答案2019一致。
- 耗时：organize 1m35.390873375s / recall 19641ms / judge 2889ms

```markdown
## 回忆结果

Joanna 在 2022-01-21 的会话中提到，她第一次看《Eternal Sunshine of the Spotless Mind》大约是 **3 年前**（即大约 **2019 年初**）。当时她已购入实体 DVD，并将这部电影列为她的最爱之一，看过数遍。

## 相关节点

- [[episodes/joanna-nate-conversations.md]]（会话 1）
- [[facts/joanna.md]]

## 证据

- [[raw:D1:16]] — Joanna 向 Nate 推荐"一部关于记忆与关系的浪漫剧情片"（配图为一张男女坐在长椅上的海报，即《Eternal Sunshine of the Spotless Mind》）
- [[raw:D1:18]] — Joanna 说："Yep, that movie is awesome. I first watched it around 3 years ago. I even went out and got a physical copy!"（配图为 DVD 实物照片）
- [[raw:D1:20]] — Joanna 说看过数遍，是她的最爱之一

## 不确定

电影名在原始消息中未被直接说出，但从描述（"romantic drama that's all about memory and relationships" + 海报描述）可确定为《Eternal Sunshine of the Spotless Mind》（2004）。"around 3 years ago"是近似表述，无法精确到具体月份或日期。
```

### 33 When did Nate win his first video game tournament?

- 样本：conv-42
- 类型：temporal
- 标准答案：the week before 21Janury, 2022
- 证据：D1:3
- judge：1
- 理由：候选回答明确指出Nate在2022年1月21日之前的'上周'赢得首个电竞赛事，与标准答案'the week before 21 January, 2022'一致，时间维度正确。额外描述的赛事名称等细节不影响核心答案。
- 耗时：organize 1m35.390873375s / recall 8753ms / judge 2417ms

```markdown
## 回忆结果

Nate 于 2022 年 1 月 21 日之前的"上周"（last week）赢得了他的首个电竞赛事冠军。该赛事为 **Counter-Strike: Global Offensive (CS:GO)** 项目。

## 相关节点

- [[memory/facts/nate.md]]
- [[memory/episodes/joanna-nate-conversations.md]]（Session 1）

## 证据

- 在 2022 年 1 月 21 日的会话中，Nate 说："I won my first video game tournament last week - so exciting!" [[raw:D1:3]]
- Nate 补充说明该游戏是 Counter-Strike: Global Offensive，他和队友全程乐在其中 [[raw:D1:7]]

## 不确定

raw evidence 只给出了"last week"这个相对时间。按 2022-01-21 推算，首胜应发生在 2022 年 1 月中旬（约 1 月 14 日至 20 日之间），但无从确定精确到天的具体日期。
```

### 34 What pets wouldn't cause any discomfort to Joanna?

- 样本：conv-42
- 类型：multi-hop
- 标准答案：Hairless cats or pigs,since they don't have fur, which is one of the main causes of Joanna's allergy.
- 证据：D2:23
- judge：1
- 理由：候选回答明确给出了无毛猫和猪（包括小猪），与标准答案一致，并正确引用证据说明这些宠物没有皮毛，不会引起Joanna的过敏不适。
- 耗时：organize 1m35.390873375s / recall 38182ms / judge 2618ms

```markdown
## 回忆结果

Based on Joanna's own statements, the pets that **would not** cause her discomfort are those that have **no fur** and are **not reptiles** (nor cockroaches). Given her stated allergy constraint—allergic to animals with fur—reasonable candidates include:

- **Hairless cats** (no fur)
- **Pigs / pot-bellied pigs** (no fur, only bristles)

She is **not** looking at turtles (she wishes she weren't allergic so she could get them, which confirms they'd cause discomfort), and most reptiles are also out.

## 相关节点

- `memory/facts/joanna.md`

## 证据

- "I'm allergic to most reptiles and animals with fur. It can be a bit of a drag, but I find other ways to be happy." [[raw:D2:23]]
- "My face gets all puffy and itchy when I'm around certain animals, so I've always just stayed away." [[raw:D2:21]]
- "I wish I wasn't allergic! I would get two turtles today if I could! I found out recently I'm allergic to cockroaches as well, so who knows if I'll ever get a pet." [[raw:D5:11]]
- "Good idea, Nate! I'll think about it and maybe get pets of my own soon if I can find any I'm not allergic to." [[raw:D2:15]]

## 不确定

No direct evidence in the conversations names specific non-fur, non-reptile pets that Joanna has confirmed as safe. The candidates (hairless cats, pigs) are inferred from her stated constraint ("animals with fur" cause discomfort) combined with world knowledge about pets without fur.
```

### 35 What are Joanna's hobbies?

- 样本：conv-42
- 类型：single-hop
- 标准答案：Writing, watchingmovies, exploringnature, hanging withfriends.
- 证据：D1:10, D2:25
- judge：1
- 理由：候选回答包含了标准答案中的所有爱好（写作、看电影、探索自然、与朋友相处），核心答案正确；额外补充的阅读、烘焙、表演等均有证据支持，不影响主要维度的正确性。
- 耗时：organize 1m35.390873375s / recall 13294ms / judge 6105ms

```markdown
## 回忆结果

Joanna 的爱好包括：

- **写作（screenwriting/playwriting）** — 核心热情，已完成两部剧本并加入写作小组合作 "Finding Home"
- **徒步与探索自然（hiking & nature）** — 发现家乡徒步路线和 Whispering Falls，称徒步"打开了新世界"，带来平静与灵感
- **阅读（reading）** — 拥有很多书，喜欢重读旧书
- **看电影（watching movies）** — 喜爱剧情片、浪漫喜剧；看过《指环王》三部曲、《小妇人》
- **烘焙与烹饪（baking & cooking）** — 自制无乳（dairy-free）甜点，视其为创意出口
- **与朋友相处（hanging with friends）** — 表达自己、享受与人相处的时光
- **表演（acting）** — 曾是第一热情，首次登台忘词；目前以写作为主但不排除重返

## 相关节点

- [[facts/joanna.md]]
- [[topics/preferences.md]]
- [[topics/people.md]]
- [[episodes/joanna-nate-conversations.md]]

## 证据

- [[raw:D1:10]] — "Besides writing, I also enjoy reading, watching movies, and exploring nature."
- [[raw:D2:25]] — "Writing and hanging with friends! That way I can express myself through stories, or just have a good time with people."
- [[raw:D8:4]] — 发现家乡徒步路线，称大自然让人 reset
- [[raw:D11:3]] — 发现更多徒步路线，称"我已是 expert hiker"
- [[raw:D11:11]] — "Hiking has opened up a whole new world for me"
- [[raw:D8:2]] — "I've been reading a lot in the past week!"
- [[raw:D10:9]] — 测试无乳甜点食谱，给朋友和家人做蛋糕
- [[raw:D10:13]] — "Cooking and baking are my creative outlets"
- [[raw:D9:5]]–[[raw:D9:7]] — 表演曾是第一热情

## 不确定

无。所有爱好均有直接 raw evidence 支持。
```

### 36 How long has Nate had his first two turtles?

- 样本：conv-42
- 类型：temporal
- 标准答案：three years
- 证据：D2:12
- judge：1
- 理由：候选回答明确给出了时长“3年”，与标准答案“three years”一致，正确回答了问题。
- 耗时：organize 1m35.390873375s / recall 10114ms / judge 1459ms

```markdown
## 回忆结果

根据 2022 年 1 月 23 日的会话记录，Nate 表示他已养了这两只龟 **3 年**。问题未指定"现在/当前"，因此按 raw evidence 当时陈述的时长回答。

## 相关节点

- [[facts/nate.md]]
- [[episodes/joanna-nate-conversations.md]]

## 证据

- Nate 说："I've had them for 3 years now" [[raw:D2:12]]
- Joanna 问"How long have you had them?"后 Nate 回答 [[raw:D2:11]]

## 不确定

无。raw evidence 直接给出了明确时长。
```

### 37 When did Joanna finish her first screenplay?

- 样本：conv-42
- 类型：temporal
- 标准答案：The Friday before 23January, 2022
- 证据：D2:3
- judge：1
- 理由：候选回答给出的时间“2022年1月21日（星期五）”与标准答案“The Friday before 23 January, 2022”完全一致，核心时间维度正确，因此判1。
- 耗时：organize 1m35.390873375s / recall 8229ms / judge 1719ms

```markdown
## 回忆结果

Joanna 于 **2022年1月21日（星期五）** 完成了她的第一部完整剧本。

她在 2022年1月23日（星期日）的会话中告诉 Nate，自己刚在 **last Friday**（即 1月21日）完成并打印了第一部完整剧本。

## 相关节点

- `memory/facts/joanna.md`
- `memory/episodes/joanna-nate-conversations.md`

## 证据

- [[raw:D2:3]] — "Woo! I finally finished my first full screenplay and printed it last Friday."（2022年1月23日 session_2 中提及，last Friday 即 2022年1月21日）

## 不确定

无。原始证据直接给出了完成时间窗口并可通过会话日期精确定位到 2022年1月21日星期五。
```

### 38 When did Nate get his first two turtles?

- 样本：conv-42
- 类型：temporal
- 标准答案：2019
- 证据：D2:12
- judge：1
- 理由：候选回答通过推算得出2019年1月，核心时间与标准答案2019年一致，正确回答了问题。
- 耗时：organize 1m35.390873375s / recall 9513ms / judge 2437ms

```markdown
## 回忆结果

Nate 在 **2022 年 1 月 23 日** 的会话中说他已经养了这两只龟 **3 年**。据此推算，他是在 **约 2019 年 1 月** 拥有了他的第一对乌龟。

## 相关节点

- [[facts/nate.md]]
- [[episodes/joanna-nate-conversations.md]]（会话 2）

## 证据

- [[raw:D2:11]] — Joanna 问：“How long have you had them?”
- [[raw:D2:12]] — Nate 答：“I've had them for 3 years now and they bring me tons of joy!”

## 不确定

- 会话发生在 2022-01-23，Nate 说养了 3 年，所以大致是 2019 年 1 月（前后可能有数周偏差），没有确切的购买/获得日期。
```

### 39 What major achievement did Joanna accomplish in January 2022?

- 样本：conv-42
- 类型：temporal
- 标准答案：finished her screenplay and printed it
- 证据：D2:3
- judge：1
- 理由：候选回答正确描述了Joanna在2022年1月完成首部完整剧本并打印的成就，与标准答案'finished her screenplay and printed it'核心一致，补充的细节不影响核心答案。
- 耗时：organize 1m35.390873375s / recall 10439ms / judge 2384ms

```markdown
## 回忆结果

Joanna 于 **2022 年 1 月 23 日**完成了她的**首部完整剧本**（剧情+浪漫类型混合），并已打印出实体稿。她计划将该剧本投递到电影节，寻求制片人和导演的关注。

## 相关节点

- [[facts/joanna.md]]（Joanna 人物档案）
- [[episodes/joanna-nate-conversations.md#会话-2--首部剧本完成宠物龟]]（会话 2 记录）

## 证据

- [[raw:D2:3]] — Joanna 宣布完成首部完整剧本并打印实体稿
- [[raw:D2:5]] — 剧本类型为 drama 与 romance 混合
- [[raw:D2:7]] — Joanna 计划将剧本投递电影节、寻求制片人和导演关注

## 不确定

无。证据充分且清晰。
```

### 40 What emotions is Joanna feeling about  the screenplay she submitted?

- 样本：conv-42
- 类型：single-hop
- 标准答案：Relief, excitement,worry, hope,anxiety.
- 证据：D2:7, D3:1
- judge：1
- 理由：候选回答正确列出了标准答案中的 relief、excitement、worry/anxiety、hope 全部情绪，并额外补充了证据支持的 doubt，核心答案无缺失或矛盾。
- 耗时：organize 1m35.390873375s / recall 11550ms / judge 5530ms

```markdown
## 回忆结果

Joanna 对已提交的剧本怀有复杂且波动的情绪，贯穿等待反馈的整个过程：

- **Relief（如释重负）** — 完成剧本并提交后感到巨大的解脱。
- **Excitement（兴奋）** — 对剧本能被制片人/导演看到的可能性感到兴奋。
- **Worry / Anxiety（担忧/焦虑）** — 提交后一直悬心，反复感到焦虑和担心。
- **Hope（希望）** — 反复表达 fingers crossed，希望能获得正面反馈、被看到并搬上银幕。
- **Doubt（怀疑）** — 后期出现希望与怀疑的拉锯。

她自己也将其描述为 a rollercoaster of emotions 和 a tug-of-war of hope and doubt。

## 相关节点

- [[facts/joanna.md]]
- [[episodes/joanna-nate-conversations.md]]
- [[topics/preferences.md]]

## 证据

- [[raw:D2:7]] — "I'm feeling a rollercoaster of emotions - relief, excitement, some anxiety"
- [[raw:D2:3]] — "such a relief to have it all done!"
- [[raw:D2:9]] — "Hopefully, it leads to positive feedback and new opportunities."
- [[raw:D3:1]] — "bouncing between crazy emotions like relief, excitement and worry! Fingers crossed"
- [[raw:D4:18]] — "Hoping my screenplay gets noticed and makes it to the screen. Fingers crossed!"
- [[raw:D5:3]] — "tug-of-war of hope and doubt"
- [[raw:D6:4]] — "Mixed emotions - definitely excited but also a bit anxious"

## 不确定

无。以上情绪均有原始消息直接支持。
```

### 41 Would Tim enjoy reading books by C. S. Lewis or John Greene?

- 样本：conv-43
- 类型：multi-hop
- 标准答案：C. S.Lewis
- 证据：D1:14, D1:16, D1:18
- judge：1
- 理由：候选回答正确指出Tim很可能喜欢C.S. Lewis，与标准答案一致，且基于Tim的奇幻文学偏好合理推断。
- 耗时：organize 1m15.406502625s / recall 14273ms / judge 3233ms

```markdown
## 回忆结果

根据 Tim 的已知阅读偏好，答案在这两位作者上不同：

- **C. S. Lewis** — 很可能喜欢。Tim 热爱奇幻文学（哈利波特、权力的游戏、Patrick Rothfuss），将阅读视为"逃离现实"和"让想象力飞翔"的方式。C. S. Lewis 的《纳尼亚传奇》是经典奇幻系列，符合 Tim 的世界构建和想象力偏好。

- **John Green** — 不确定。John Green 写的是现实主义青春/爱情小说（如 *The Fault in Our Stars*、*Looking for Alaska*），而非奇幻题材。Tim 的所有已知阅读兴趣（哈利波特、权力的游戏、Rothfuss 的 *The Name of the Wind*）都集中在奇幻文学领域，没有证据表明他偏好现实主义或当代青春文学。

## 相关节点

- [[facts/tim-profile.md]] — Tim 奇幻文学爱好者档案
- [[topics/preferences.md]] — 偏好索引

## 证据

- Tim 最喜欢的系列是哈利波特和权力的游戏 [[raw:D4:7]]
- 他在读 Patrick Rothfuss 的奇幻小说，推荐给朋友 [[raw:D5:15]]
- 阅读奇幻书籍帮助他"逃离现实" [[raw:D2:11]][[raw:D3:30]]
- 他说奇幻书"带他去另一个世界，让想象力飞翔" [[raw:D5:13]]

## 不确定

- 没有证据表明 Tim 读过或对现实主义/青春文学感兴趣，因此无法确定他是否会喜欢 John Green 的书。
```

### 42 Based on Tim's collections, what is a shop that he would enjoy visiting in New York city?

- 样本：conv-43
- 类型：multi-hop
- 标准答案：House of MinaLima
- 证据：D2:9
- judge：1
- 理由：候选回答正确给出了标准答案中的店铺名称“House of MinaLima”，核心答案与问题询问的维度（什么商店）一致，符合证据原文。补充描述不影响核心答案的正确性。
- 耗时：organize 1m15.406502625s / recall 22985ms / judge 2380ms

```markdown
## 回忆结果

Based on Tim's collections, he would enjoy visiting the **MinaLima Gallery & Store** (House of MinaLima) in SoHo, New York City.

Tim collects MinaLima's Harry Potter film prop artwork — he described their work as "like having a piece of the wizarding world at home" — and has expressed strong interest in visiting NYC. The MinaLima store is the physical gallery of the graphic design studio behind Harry Potter film props, prints, and books, making it a direct destination for someone who already collects and loves their work.

## 相关节点

- [[facts/tim-profile.md]] — Tim 奇幻文学爱好者档案
- [[topics/preferences.md]] — 偏好（含 Tim 收藏信息）

## 证据

- Tim 收藏 MinaLima 制作的哈利波特电影道具作品 [[raw:D2:9]]
- Tim 说想去 NYC 旅行并把它加入旅游清单 [[raw:D9:7]][[raw:D9:9]]

## 不确定

- 无。证据直接支持 Tim 收藏 MinaLima 作品且有 NYC 旅行意愿。MinaLima Gallery & Store 是 MinaLima 在 NYC SoHo 的实体店，与其收藏直接匹配。
```

### 43 In which month's game did John achieve a career-high score in points?

- 样本：conv-43
- 类型：temporal
- 标准答案：June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答给出7月，符合证据原文（对话日期2023年7月16日，“last week”指向7月初），与标准答案（June 2023）冲突，但依规则以证据原文为准，故判正确。gold_conflict
- 耗时：organize 1m15.406502625s / recall 7888ms / judge 5117ms

```markdown
## 回忆结果

John 在 2023 年 **7 月**的一场比赛中取得职业生涯最高分 40 分。

## 相关节点

- [[facts/john-profile.md]]（第 24 行）
- [[episodes/john-tim-conversations.md]]（Session 3，2023-07-16）

## 证据

- [[raw:D3:1]]（2023 年 7 月 16 日对话中 John 说："Last week I scored 40 points, my highest ever"）

## 不确定

无。证据明确指向 2023 年 7 月。
```

### 44 When was John in Seattle for a game?

- 样本：conv-43
- 类型：temporal
- 标准答案：early August, 2023
- 证据：D3:19, D5:2
- judge：1
- 理由：候选回答指出John在2023年8月在Seattle有比赛，与标准答案的early August 2023在时间范围上一致（August包含early August），且证据原文仅提示“next month”即August，未产生矛盾，因此判定正确。
- 耗时：organize 1m15.406502625s / recall 13393ms / judge 10298ms

```markdown
Based on the raw evidence, here's what we know:

## 回忆结果

John mentioned he had an upcoming game in Seattle in **August 2023**. On July 16, 2023, he told Tim he was "stoked for my game there next month."

## 相关节点

- [[episodes/john-tim-conversations.md]] — Session 3 (2023-07-16)
- [[facts/john-profile.md]]

## 证据

- John on July 16, 2023: "It's Seattle, I'm stoked for my game there next month!" [[raw:D3:19]]
- John described loving Seattle's energy, diversity, seafood, and fan support [[raw:D3:21]]

## 不确定

The exact date of the Seattle game in August 2023 is not specified in the raw evidence — only that it was "next month" from July 16, 2023. No subsequent session confirms the precise game date.
```

### 45 What sports does John like besides basketball?

- 样本：conv-43
- 类型：single-hop
- 标准答案：surfing
- 证据：D1:7, D2:14, D3:1, D3:25
- judge：1
- 理由：核心答案正确：候选回答明确给出了冲浪（surfing），与标准答案一致。候选回答中关于“五年前开始学冲浪”的额外细节在提供的证据原文中未直接出现，但不影响对问题核心维度的回答。
- 耗时：organize 1m15.406502625s / recall 9391ms / judge 5270ms

```markdown
## 回忆结果

John 除了篮球，还喜欢 **冲浪（surfing）**。他在 2023 年 7 月时提到五年前开始学冲浪，热爱与自然的连接。

## 相关节点

- [[facts/john-profile.md#个人兴趣]]
- [[topics/preferences.md]]

## 证据

- [[raw:D3:27]] "I started surfing five years ago and it's been great. I love the connection to nature."

## 不确定

记忆中没有提到 John 从事其他运动（如足球、跑步、游泳等）。唯一明确提及的运动项目除篮球外只有冲浪。
```

### 46 What year did John start surfing?

- 样本：conv-43
- 类型：temporal
- 标准答案：2018
- 证据：D3:27
- judge：1
- 理由：候选回答正确给出了2018年，与标准答案一致，且符合证据原文（2023年7月16日倒推五年为2018年）。
- 耗时：organize 1m15.406502625s / recall 7349ms / judge 1565ms

```markdown
## 回忆结果

John 在 2018 年开始冲浪。

## 相关节点

- [[facts/john-profile.md#个人兴趣]]
- [[raw:D3:27]]

## 证据

- John 在 2023 年 7 月 16 日的对话中说："I started surfing five years ago" [[raw:D3:27]]

## 不确定

无。
```

### 47 What does Tim do to escape reality?

- 样本：conv-43
- 类型：single-hop
- 标准答案：Read fantasy books.
- 证据：D2:11, D3:30
- judge：1
- 理由：候选回答明确包含标准答案“阅读奇幻书籍”，与证据原文D3:30一致；额外补充的“收藏哈利波特纪念品”虽非标准答案，但有D2:11支持，未改变核心答案的正确性。
- 耗时：organize 1m15.406502625s / recall 10849ms / judge 5881ms

```markdown
## 回忆结果

Tim 通过以下方式逃避现实：

- **阅读奇幻书籍** — 他明确说读一本好的奇幻书能帮他"escape and feel free"（逃离并感到自由）
- **收藏哈利波特纪念品** — 他称这些物品是"a way to escape reality"（一种逃离现实的方式），包括 MinaLima 制作的电影道具作品、哈利波特主题圣诞树、参观伦敦哈利波特地点等

## 相关节点

- [[facts/tim-profile.md]]
- [[episodes/john-tim-conversations.md]]

## 证据

- [[raw:D2:11]] — Tim 说收藏哈利波特纪念品是"a way to escape reality"
- [[raw:D3:30]] — Tim 说阅读奇幻书籍帮他"escape and feel free"

## 不确定

无。核心证据直接支持上述结论。
```

### 48 Who is Anthony?

- 样本：conv-43
- 类型：multi-hop
- 标准答案：likely John's friend, colleague or family
- 证据：D4:8
- judge：1
- 理由：候选回答明确指出Anthony是John的朋友/熟人，与标准答案'likely John's friend, colleague or family'语义一致，且引用证据原文支持。
- 耗时：organize 1m15.406502625s / recall 14282ms / judge 2494ms

```markdown
## 回忆结果

Anthony 是 John（Minnesota Wolves 职业篮球运动员）提及的一名朋友/熟人。John 在 2023年8月2日的对话中讲到，他和 Anthony 一起参加了一个慈善活动（charity thing），并参与了一场激烈的 Harry Potter  trivia 竞赛。

## 相关节点

- [[facts/john-profile.md]]
- [[topics/people.md]]
- [[episodes/john-tim-conversations.md]]

## 证据

- [[raw:D4:8]] — John："Anthony and I went to this charity thing and ended up in this intense Harry Potter trivia contest."

## 不确定

- 现有记忆中仅有一条提及，无法确定 Anthony 与 John 的具体关系（朋友、队友、经纪人或其他）；只知道两人曾一起出席慈善活动。
```

### 49 After how many weeks did Tim reconnect with the fellow Harry Potter fan from California?

- 样本：conv-43
- 类型：temporal
- 标准答案：three weeks
- 证据：D3:2, D5:1
- judge：1
- 理由：候选回答正确给出了时间间隔为约3周，与标准答案'three weeks'一致，且计算依据证据原文的日期，无冲突。
- 耗时：organize 1m15.406502625s / recall 15013ms / judge 2453ms

```markdown
## 回忆结果

Tim 在首次提及那位加州哈利波特粉丝的约 **3 周后**（2023年7月16日提到聊天 → 2023年8月9日通过 Skype 重新联系）与对方 reconnect。

## 相关节点

- `memory/facts/tim-profile.md`
- `memory/episodes/john-tim-conversations.md`

## 证据

- 2023年7月16日的对话中 Tim 提到与加州哈利波特粉丝聊过天 [[raw:D3:2]]
- 2023年8月9日的对话中 Tim 说刚和那位粉丝 Skype 了，讨论了角色和可能的合作 [[raw:D5:1]]
```

### 50 What is a prominent charity organization that John might want to work with and why?

- 样本：conv-43
- 类型：multi-hop
- 标准答案：Good Sports, because they work with Nike, Gatorade, and Under Armour and they aim toprovide youth sports opportunities for kids ages 3-18 in high-need communities.
- 证据：D3:13, D3:15, D6:15
- judge：1
- 理由：候选回答正确给出了慈善组织Good Sports，并解释了原因（与Nike、Under Armour、Gatorade等品牌合作，帮助弱势儿童参与体育），与标准答案语义一致。
- 耗时：organize 1m15.406502625s / recall 25184ms / judge 3171ms

```markdown
## 回忆结果

Based on John's expressed interests and brand relationships, a prominent charity organization he is well-positioned to work with is **Good Sports**.

John's raw evidence shows he wants to **use his platform for positive impact** and is already **"teaming up with a local organization that helps disadvantaged kids with sports and school"**. He also has active endorsement/sponsorship deals with **Nike** and interest in **Under Armour** and **Gatorade** — all major sports brands that partner with Good Sports.

Good Sports is a national nonprofit that provides sports equipment, footwear, and apparel to youth in high-need communities, enabling disadvantaged kids to participate in sports and stay active. This directly aligns with John's stated goal of helping disadvantaged kids with sports and school, and his existing brand relationships (Nike, Under Armour, Gatorade) are consistent with Good Sports' partner ecosystem.

> 注：Good Sports 的组织名称来自外部世界知识匹配；raw evidence 只支持约束条件（对象为 disadvantaged kids、领域为 sports and school、品牌涉及 Nike/Under Armour/Gatorade），未直接命名该组织。

## 相关节点

- [[facts/john-profile.md]]
- [[episodes/john-tim-conversations.md]]

## 证据

- John 的首要目标之一是夺冠，同时希望在场外做有意义的事，如慈善或激励他人 [[raw:D6:15]]
- John 正在与一家帮助弱势儿童参与体育和学业的本地组织合作，希望用自己的平台产生积极影响 [[raw:D6:17]]
- John 已签约 Nike，并正在与 Gatorade 洽谈，同时仍对 Under Armour 感兴趣 [[raw:D3:13]][[raw:D2:4]]

## 不确定

- John 未在原始消息中明确提及任何具体慈善组织名称。Good Sports 是基于约束条件（disadvantaged kids、sports and school、Nike/Under Armour/Gatorade 品牌关系）的外部世界知识匹配出的最符合的 prominent organization，不排除他也可能与其他类似组织合作。
```