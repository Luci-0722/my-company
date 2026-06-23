# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T22:50:26+08:00
- 结束时间：2026-06-23T23:00:40+08:00
- 模型：deepseek-v4-flash
- sample_limit：3
- qa_limit：10
- 总体准确率：28/30 93.33%
- multi-hop：1/2 50.00%
- open-domain：2/2 100.00%
- single-hop：9/10 90.00%
- temporal：16/16 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答正确推断出Caroline参加LGBTQ支持小组的日期为2023年5月7日，与标准答案一致，且依据证据原文合理推导。
- 耗时：organize 1m2.647346167s / recall 10220ms / judge 2505ms

```markdown
## 回忆结果

Caroline **在 2023年5月7日（Sunday）** 参加了 LGBTQ 支持小组。她是在 2023年5月8日的对话中告诉 Melanie 的，原话是 "I went to a LGBTQ support group yesterday"。

## 相关节点

- `memory/facts/caroline-profile.md` — 第32行记录了该事件
- `memory/episodes/caroline-melanie-sessions.md` — session_1

## 证据

- [[raw:D1:3]] — Caroline 在 2023年5月8日说："I went to a LGBTQ support group yesterday and it was so powerful."
- [[raw:D1:7]] — Caroline 在同一会话中说："The support group has made me feel accepted and given me courage to embrace myself."

## 不确定

无。raw evidence 直接给出了明确的日期。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答正确回答了问题的时间维度（2022年），与标准答案一致；虽然提及的‘日出’与证据原文中的‘日落’冲突，但问题询问的是时间，非核心描述不影响时间维度的正确性。
- 耗时：organize 1m2.647346167s / recall 8381ms / judge 9848ms

```markdown
## 回忆结果

Melanie 在 **2022 年**画了一幅湖上日出画。她在 2023 年 5 月 8 日的对话中向 Caroline 提到此事，说那是"去年"画的，并称这幅画对她有特殊意义。

## 相关节点

- `memory/facts/melanie-profile.md` — 绘画爱好条目
- `memory/episodes/caroline-melanie-sessions.md` — 会话 1 摘要

## 证据

- `[[raw:D1:14]]` — "[1:56 pm on 8 May, 2023 session_1] Melanie：Yeah, I painted that lake sunrise last year! It's special to me."

## 不确定

无。直接证据清晰：Melanie 在 2023 年 5 月 8 日的会话中说她 **去年（2022 年）**画了那幅湖上日出。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答正确指出了Caroline可能追求的教育领域包括心理学和咨询/心理健康，与标准答案‘Psychology, counseling certification’的核心内容一致。证据原文也支持她对心理咨询和心理健康的兴趣。候选回答中的补充描述未改变核心答案，因此判分1。
- 耗时：organize 1m2.647346167s / recall 16285ms / judge 2998ms

```markdown
## 回忆结果

Based on raw evidence from Caroline's conversations (May–July 2023), she would be likely to pursue education in **counseling (心理咨询) / mental health (心理健康)** — with **Psychology / mental health** as the overarching disciplinary field.

Specifically, Caroline explicitly stated:

- She is continuing her education ("continue my edu") and exploring career options.
- She is keen on **counseling** or working in **mental health**, wanting to support people with similar experiences.
- She attended an LGBTQ+ counseling workshop focused on therapeutic methods for working with trans individuals.
- Her motivation is rooted in her own transition journey: the support she received made a huge difference, and she now wants to create a safe, supportive space for others.
- She consistently described her career exploration target as "counseling and mental health career options."

Her target population is the **transgender / LGBTQ+ community**, and the educational field would logically be **Psychology / mental health** with a specialization track in **counseling / clinical mental health counseling**.

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/episodes/caroline-melanie-sessions.md`

## 证据

- [[raw:D1:9]] — "Gonna continue my edu and check out career options"
- [[raw:D1:11]] — "I'm keen on counseling or working in mental health - I'd love to support those with similar issues"
- [[raw:D4:13]] — Attended LGBTQ+ counseling workshop, wants to help trans people with self-acceptance and mental health
- [[raw:D4:15]] — "My own journey and the support I got made a huge difference. 

...（已截断）
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答明确列出了“收养机构（Adoption agencies）”，与标准答案“Adoption agencies”一致，且引用了证据原文D2:8。尽管还补充了其他研究事项，但核心答案正确，符合问题维度。
- 耗时：organize 1m2.647346167s / recall 12543ms / judge 3133ms

```markdown
## 回忆结果

Caroline 在 2023 年 5 月至 7 月期间主要调研了以下几件事：

1. **收养机构（Adoption agencies）** — 她在调研收养机构，选择了一家帮助 LGBTQ+ 群体的机构，计划作为单亲家长收养孩子。
2. **咨询/心理健康职业（Counseling / mental health career）** — 她持续研究咨询和心理健康方向的工作，希望帮助有类似经历的人，特别是跨性别群体。
3. **LGBTQ+ 咨询工作坊（LGBTQ+ counseling workshop）** — 她参加了一个 LGBTQ+ 咨询工作坊，学习了不同的治疗方法以及如何最好地与跨性别群体合作。

## 相关节点

- [[facts/caroline-profile.md]]
- [[episodes/caroline-melanie-sessions.md]]

## 证据

- 调研收养机构：[[raw:D2:8]] — "Researching adoption agencies — it's been a dream to have a family and give a loving home to kids who need it."
- 选择帮助 LGBTQ+ 的收养机构：[[raw:D2:12]] — "I chose them 'cause they help LGBTQ+ folks with adoption."
- 对咨询/心理健康方向感兴趣：[[raw:D1:11]] — "I'm keen on counseling or working in mental health"
- 持续研究咨询/心理健康职业：[[raw:D4:11]] — "Lately, I've been looking into counseling and mental health as a career."
- 参加 LGBTQ+ 咨询工作坊：[[raw:D4:13]] — "Last Friday, I went to an LGBTQ+ counseling workshop and it was really enlightening. They talked about different therapeutic methods and how to best work with trans people."
- 继续探索咨询/心理健康工作：[[raw:D6:3]] — "I've been looking into counseling or mental health work more."
- 仍在研究咨询/心理健康岗位：[[raw:D7:5]] — "I'm still looking into counseling and mental health jobs."

## 不确定

无。证据已覆盖 Caroline 调研的主要方向。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确包含标准答案'跨性别女性（transgender woman）'，核心信息正确，符合问题询问的identity维度。
- 耗时：organize 1m2.647346167s / recall 8233ms / judge 2856ms

```markdown
## 回忆结果

Caroline 是一名来自瑞典的 **跨性别女性（transgender woman）**，约 28 岁（截至 2023 年）。约 3 年前（截至 2023 年 6 月）开始跨性别转变，从母国移居现居地已 4 年以上。她正在继续教育，职业方向聚焦 **心理咨询（counseling）与心理健康（mental health）**，希望服务 LGBTQ+ 群体。她计划作为单亲家长收养孩子，并已开始相关准备。她活跃于 LGBTQ+ 社区，参加互助小组、学校演讲、骄傲游行、青年导师计划，并加入活动家团体 "Connected LGBTQ Activists"。

## 相关节点

- [[memory/facts/caroline-profile.md]] — Caroline 个人档案
- [[memory/episodes/caroline-melanie-sessions.md]] — Caroline 与 Melanie 11 轮对话记录
- [[memory/current.md]]

## 证据

- 跨性别女性，来自瑞典 [[raw:D4:3]]
- 约 3 年前开始跨性别转变 [[raw:D3:1]]
- 28 岁（推算） [[raw:D4:5]]
- 对 counseling 和心理健康工作有浓厚兴趣 [[raw:D1:11]]
- 计划作为单亲家长收养 [[raw:D2:14]]
- 参加 LGBTQ+ 互助小组、学校演讲、骄傲游行等 [[raw:D1:3]], [[raw:D5:1]], [[raw:D3:1]], [[raw:D9:2]]

## 不确定

- Caroline 的具体职业/学历背景（如是否已获得学位）未明确记录；profile 中标注其年龄为推算值（28 岁），非原文直接陈述。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答正确识别了Melanie参加慈善跑的日期为2023年5月20日（周六），符合证据原文（'last Saturday'，对话日期2023-05-25）。标准答案写为'Sunday before 25 May 2023'，与证据原文冲突（gold_conflict），按指令以证据原文为准，故候选回答语义正确。
- 耗时：organize 1m2.647346167s / recall 8730ms / judge 3547ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（周六）** 参加了一场心理健康慈善跑（a charity race for mental health）。她在 2023年5月25日的对话中提到，这场赛跑是"上周六"参加的，让她深受触动。

## 相关节点

- [[facts/melanie-profile.md]] — Melanie 个人档案
- [[episodes/caroline-melanie-sessions.md]] — 会话记录

## 证据

- [[raw:D2:1]]：Melanie 说："I ran a charity race for mental health last Saturday – it was really rewarding. Really made me think about taking care of our minds."（对话日期 2023-05-25，故"last Saturday"为 2023-05-20）

## 不确定

无。证据清晰，可直接确定日期。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出了计划露营的时间为2023年6月，与标准答案“June 2023”一致，正确回答了问题中的时间维度。
- 耗时：organize 1m2.647346167s / recall 18537ms / judge 2321ms

```markdown
## 回忆结果

在 2023 年 5 月 25 日的对话中，Melanie 提到孩子们对暑假很兴奋，**计划下个月（即 2023 年 6 月）带家人去露营**。后续对话证实了这个计划：2023 年 6 月 27 日她说"上周刚带家人去山里露营了"，说明计划已执行。

## 相关节点

- `memory/facts/melanie-profile.md` — Melanie 个人档案（家庭露营为夏季重头戏）
- `memory/episodes/caroline-melanie-sessions.md` — 对话记录

## 证据

- 计划下个月露营：[[raw:D2:7]]（2023-05-25 Session 2：Melanie 说"We're thinking about going camping next month"）
- 已执行露营：[[raw:D4:6]]（2023-06-27 Session 4：说"just took my fam camping in the mountains last week"）

## 不确定

未发现 Melanie 在已有对话记录中提及 2023 年 6 月之后的**未来**露营计划。Session 10（2023-07-20）提到家庭露营是"summer highlight"，属于一般性描述，未指定后续具体出行日期。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确指出Caroline是单身，并引用证据支持，正确回答了问题。
- 耗时：organize 1m2.647346167s / recall 10293ms / judge 2338ms

```markdown
## 回忆结果

Caroline 目前是单身（single）。她在 2023 年 6 月的对话中提到经历了一次艰难的分手（tough breakup），并且计划以单亲家长（single parent）的身份收养孩子。在全部 11 轮对话中，没有提到任何现任伴侣或恋爱关系。

## 相关节点

- `memory/facts/caroline-profile.md` — Caroline 个人档案
- `memory/episodes/caroline-melanie-sessions.md` — 完整 11 轮对话记录

## 证据

- `[[raw:D3:13]]` — Caroline 提到朋友们在她经历"tough breakup"后一直支持她（2023年6月）
- `[[raw:D2:14]]` — Caroline 说作为 single parent 收养孩子会很不容易，但她愿意迎接挑战（2023年5月）

## 不确定

- 分手发生在多久之前、是否已经完全走出，没有进一步细节。
- 截至对话日期（2023年5月—8月）后是否有新的感情关系，记忆中没有记录。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答明确指出演讲发生在2023年6月初（约5月29日—6月4日那周），即2023年6月9日之前的一周，与标准答案“the week before 9 June 2023”语义一致，时间维度正确。
- 耗时：organize 1m2.647346167s / recall 12671ms / judge 2620ms

```markdown
## 回忆结果

Caroline 在 **2023 年 6 月初**（约 2023 年 5 月 29 日—6 月 4 日那周）在一所学校发表演讲，分享她的跨性别旅程，并鼓励学生参与 LGBTQ+ 社区。她在 2023 年 6 月 9 日（Session 3）与 Melanie 的对话中讲述了这个演讲，称其为 "my school event last week"。

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/episodes/caroline-melanie-sessions.md`

## 证据

- `[[raw:D3:1]]`：「Hey Melanie! How's it going? I wanted to tell you about my school event last week. It was awesome! I talked about my transgender journey and encouraged students to get involved in the LGBTQ community.」—— 2023-06-09 对话中 Caroline 所述。

## 不确定

- 演讲的具体日期（哪一天）未在原始消息中精确记录，仅能根据 "last week"（相对于 2023-06-09）推断为 2023 年 6 月初。演讲的学校名称也未提及。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答正确给出了2023年6月2日至8日（即6月9日前一周）的时间，与标准答案'The week before 9 June 2023'一致。虽然还额外提到了另一个时间点，但不改变核心答案的正确性。
- 耗时：organize 1m2.647346167s / recall 11574ms / judge 7518ms

```markdown
## 回忆结果

Caroline 在以下时间与朋友、家人和导师聚会：

1. **2023 年 6 月初**（约 6 月 2 日—8 日）——在 2023 年 6 月 9 日的对话中，Caroline 提到 "上周"和朋友、家人、导师们聚会，并分享了一张 yard 里的家庭合照。
2. **2023 年 6 月底/7 月初**（约 6 月 29 日—7 月 5 日）——在 2023 年 7 月 6 日的对话中，Caroline 说 "上周"和朋友们、家人在公园 picnic 野餐。

## 相关节点

- `memory/facts/caroline-profile.md`（支持系统一节）
- `memory/episodes/caroline-melanie-sessions.md`（会话 3、会话 6）

## 证据

- 2023-06-09 会话中 Caroline 说 "my friends, family and mentors are my rocks… Here's a pic from when we met up last week!" [[raw:D3:11]]
- 2023-07-06 会话中 Caroline 说 "We even had a picnic last week!" 并附公园野餐照 [[raw:D6:11]]

## 不确定

没有其他时间点的聚会记录。Caroline 可能在其他时间也与朋友、家人和导师见面，但现有记忆和原始消息中未提及具体日期。
```

### 11 When Jon has lost his job as a banker?

- 样本：conv-30
- 类型：temporal
- 标准答案：19 January, 2023
- 证据：D1:2
- judge：1
- 理由：候选回答正确给出了失业日期2023年1月19日，与标准答案一致。
- 耗时：organize 50.524887166s / recall 6459ms / judge 2490ms

```markdown
## 回忆结果

Jon 于 **2023 年 1 月 19 日** 失去 banker 的工作。

## 相关节点

- `memory/facts/jon-persona.md`
- `memory/episodes/jon-gina-entrepreneurship-journey.md`

## 证据

- `memory/facts/jon-persona.md` 第 7 行明确记载：前银行家，2023 年 1 月 19 日被解雇 [[raw:D1:2]]
- raw 消息 D1:2 中 Jon 在 **2023 年 1 月 20 日** 的会话中说："Lost my job as a banker yesterday"，即前一天（1 月 19 日）被解雇。

## 不确定

无。
```

### 12 When Gina has lost her job at Door Dash?

- 样本：conv-30
- 类型：temporal
- 标准答案：January, 2023
- 证据：D1:3
- judge：1
- 理由：候选回答正确给出了Gina在Door Dash失业的时间是2023年1月，与标准答案一致。
- 耗时：organize 50.524887166s / recall 8081ms / judge 2353ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月** 失去了 Door Dash 的工作。2023 年 1 月 20 日的对话中，她提到"this month"刚被 Door Dash 解雇。

## 相关节点

- `memory/facts/gina-persona.md` — "前 DoorDash 员工，2023 年 1 月被解雇"
- `memory/episodes/jon-gina-entrepreneurship-journey.md` — "Gina 也在当月失去了 DoorDash 的工作"

## 证据

- 2023 年 1 月 20 日，Gina 说："I also lost my job at Door Dash this month." [[raw:D1:3]]

## 不确定

Gina 提到的是"this month"（当月），未给出更具体的日期（如几月几日），所以只能确定到 2023 年 1 月，无法精确到具体哪一天。
```

### 13 How do Jon and Gina both like to destress?

- 样本：conv-30
- 类型：open-domain
- 标准答案：by dancing
- 证据：D1:7, D1:6
- judge：1
- 理由：候选回答明确指出两人都通过舞蹈（dancing）来减压，与标准答案'by dancing'一致。虽然补充了'当代舞'细节，但核心回答正确，未改变问题询问的维度。
- 耗时：organize 50.524887166s / recall 9749ms / judge 3110ms

```markdown
## 回忆结果

Jon 和 Gina 都通过舞蹈来减压。Gina 称舞蹈为她的"go-to for stress relief"（首选减压方式）；Jon 从小就把舞蹈当作"escape"（逃避出口）和"stress-buster"（减压方式）。两人最喜欢的都是当代舞（contemporary）。

## 相关节点

- `facts/jon-persona.md` — 舞蹈是 Jon 的激情和逃避方式，从小就是减压方式
- `facts/gina-persona.md` — 舞蹈是 Gina 的主要减压方式
- `episodes/jon-gina-entrepreneurship-journey.md` — 共享舞蹈热情，把舞蹈当作情感出口和减压方式

## 证据

- Gina 说："Dance is pretty much my go-to for stress relief." [[raw:D1:7]]
- Jon 说舞蹈是 "my passion and escape" [[raw:D1:6]]
- Jon 说舞蹈 "has been my stress-buster since childhood" [[raw:D11:5]]

## 不确定

无。两人关于舞蹈作为减压方式的表述清晰、直接，且相互印证。
```

### 14 What do Jon and Gina both have in common?

- 样本：conv-30
- 类型：single-hop
- 标准答案：They lost their jobs and decided to start their own businesses.
- 证据：D1:2, D1:3, D1:4, D2:1
- judge：1
- 理由：候选回答明确指出Jon和Gina都失业并创业，核心答案与标准答案一致。
- 耗时：organize 50.524887166s / recall 12789ms / judge 2319ms

```markdown
## 回忆结果

Jon 和 Gina 有以下共同点：

1. **2023 年 1 月双双失业** — Jon 于 1 月 19 日被银行解雇，Gina 也在同月被 DoorDash 解雇。
2. **都热爱当代舞（contemporary dance）** — 两人最喜欢的舞种都是 contemporary，认为它富有表现力。
3. **舞蹈都是情感出口/减压方式** — Jon 视舞蹈为 "passion and escape"，Gina 把舞蹈当作 "go-to for stress relief"。
4. **失业后选择创业** — Jon 创办舞蹈工作室，Gina 创办服装店（线上线下结合）。
5. **都认同"冒险是成长的关键"** — 两人在对话中一致认为 taking risks 是通往成功的必经之路。
6. **创业路上互相支持、彼此鼓励** — 两人持续为对方加油打气，是彼此的精神支柱。

## 相关节点

- `memory/facts/jon-persona.md`
- `memory/facts/gina-persona.md`
- `memory/episodes/jon-gina-entrepreneurship-journey.md`

## 证据

- 双双失业：[[raw:D1:2]]（Jon 被银行解雇）、[[raw:D1:3]]（Gina 被 DoorDash 解雇）
- 共同热爱当代舞：[[raw:D1:8]]（Jon 说 contemporary 是他的最爱）、[[raw:D1:9]]（Gina 也说 contemporary dance 最打动她）
- 舞蹈作为情感出口：[[raw:D1:6]]（Jon：舞蹈是他的 passion and escape）、[[raw:D1:7]]（Gina：舞蹈是她 stress relief 的方式）
- 选择创业：[[raw:D1:4]]（Jon 创办舞蹈工作室）、[[raw:D2:1]]（Gina 创办服装店）
- 认同冒险精神：[[raw:D5:9]]（Gina："taking risks is scary but it's the only way to grow"）、[[raw:D5:10]]（Jon："taking risks is key for success"）
- 互相支持：[[raw:D2:11]]（Gina 鼓励 Jon）、[[raw:D2:15]]（Gina 说"nothing but good stuff coming"）

## 不确定

无。以上各点均有原始消息证据直接支持。
```

### 15 Why did Jon decide to start his dance studio?

- 样本：conv-30
- 类型：open-domain
- 标准答案：He lost his job and decided to start his own business to share his passion.
- 证据：D1:2, D1:4
- judge：1
- 理由：候选回答正确涵盖了‘失业催化’和‘分享舞蹈热情’两个核心原因，与标准答案一致，且符合证据原文。
- 耗时：organize 50.524887166s / recall 13627ms / judge 2529ms

```markdown
## 回忆结果

Jon 决定创办舞蹈工作室的原因是多方面的，核心是 **被解雇触发了他将毕生热爱的舞蹈转化为事业的决心**：

1. **失业催化**：2023 年 1 月 19 日被银行解雇，他选择将此视为契机而非打击，决定创业。[[raw:D1:2]]
2. **自幼热爱舞蹈**：从儿时起跳舞就是他的"激情和逃避"（passion and escape），也是从小到大的减压方式（stress-buster）。[[raw:D1:6]][[raw:D11:5]]
3. **渴望分享舞蹈的喜悦**：他想通过工作室传授舞蹈带给他的快乐，把舞台上的 intensity 传递给更多人。[[raw:D1:6]][[raw:D1:16]]
4. **成长信念**：他认为冒险是成功的关键，离开安稳的 9-5 银行工作是成长的体现，决心把舞蹈激情做成生意。[[raw:D5:10]]

## 相关节点

- [[episodes/jon-gina-entrepreneurship-journey.md]]
- [[facts/jon-persona.md]]
- [[topics/conversation-jon-gina.md]]

## 证据

- [[raw:D1:2]] — Jon 被银行解雇，决定创业
- [[raw:D1:4]] — "I'm starting a dance studio 'cause I'm passionate about dancing and it'd be great to share it with others."
- [[raw:D1:6]] — "I've been into dancing since I was a kid and it's been my passion and escape. I wanna start a dance studio so I can teach others the joy that dancing brings me."
- [[raw:D1:16]] — "I'm super keen to spread that intensity with other peeps."
- [[raw:D5:10]] — "taking risks is key for success... got me out of my secure 9-5 as a banker. Now, I'm aiming to turn my dancing passion into a business."
- [[raw:D11:5]] — "dance... been my stress-buster since childhood!"

## 不确定

无。原始证据充分覆盖了 Jon 创办舞蹈工作室的直接动机。
```

### 16 What Jon thinks the ideal dance studio should look like?

- 样本：conv-30
- 类型：single-hop
- 标准答案：By the water, with natural light and Marley flooring
- 证据：D1:20, D2:4, D2:8
- judge：0
- 理由：候选回答错误地将理想舞蹈工作室的位置描述为“Downtown”，而标准答案和证据原文均指出是“by the water”，两者矛盾，因此核心答案不正确。
- 耗时：organize 50.524887166s / recall 9817ms / judge 3910ms

```markdown
## 回忆结果

Jon 理想中的舞蹈工作室应具备以下要素：

- **Downtown 位置** — 交通便利、容易到达
- **充足自然光（natural light）** — 他在寻找场地时特别提到"great natural light"
- **Marley 地板** — 专业舞房地板的标配，有抓力又允许滑动，耐用且易清洁，弹性足够保障舞者安全
- **足够大的空间** — 能让学生和他安全跳舞

## 相关节点

- `memory/facts/jon-persona.md`
- `memory/episodes/jon-gina-entrepreneurship-journey.md`

## 证据

- Jon 说找到了一个 downtown 位置，有 great natural light，需要检查大小和地板质量 [[raw:D2:4]]~[[raw:D2:6]]
- Jon 明确表示想要 Marley 地板，认为它抓地好、可滑动、耐用且易清洁 [[raw:D2:8]]

## 不确定

无。上述证据直接来自 Jon 在 2023 年 1 月 29 日与 Gina 的对话，对理想舞蹈工作室的描述清晰明确。
```

### 17 When is Jon's group performing at a festival?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D1:24
- judge：1
- 理由：候选回答正确指出表演时间为2023年2月上旬（2月8日之前），与标准答案“February, 2023”一致，且符合证据原文。
- 耗时：organize 50.524887166s / recall 20037ms / judge 2317ms

```markdown
## 回忆结果

Jon 的舞团（a small group of dancers）于 **2023 年 2 月上旬**（2 月 8 日之前）在附近的一个音乐节（a nearby festival）进行了表演。

2023 年 1 月 20 日，Jon 提到舞团正在完成编舞，计划"下个月"在附近音乐节演出；2023 年 2 月 8 日他确认该演出已完成并大获好评。

## 相关节点

- memory/facts/jon-persona.md
- memory/episodes/jon-gina-entrepreneurship-journey.md

## 证据

- 2023 年 1 月 20 日，Jon 说舞团正在完成编舞："Finishing up choreography to perform at a nearby festival next month." [[raw:D1:24]]
- 同日，Jon 确认照片中的舞者就是将在音乐节表演的团体："Yeah, they're the ones performing at the festival!" [[raw:D1:26]]
- 2023 年 2 月 8 日，Jon 确认该音乐节演出已完成并获得好评："Remember the festival I told you about? Had that performance and it was awesome." [[raw:D5:2]]

## 不确定

- 音乐节的具体名称和确切日期（几月几号）未被提及，只知道发生在 2023 年 2 月上旬、2 月 8 日之前。
- 记忆库中未发现关于 Jon 的团体未来（2026 年或之后）音乐节演出的信息。
```

### 18 When did Gina launch an ad campaign for her store?

- 样本：conv-30
- 类型：temporal
- 标准答案：29 January, 2023
- 证据：D2:1
- judge：1
- 理由：候选回答明确给出了2023年1月29日，与标准答案和证据原文一致，正确回答了问题中的时间维度。
- 耗时：organize 50.524887166s / recall 9226ms / judge 2383ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月 29 日**（session_2）为自己的服装店推出了广告活动（ad campaign）。

## 相关节点

- `memory/facts/gina-persona.md` — 第 22 行："2023 年 1 月底推出服装店广告活动"
- `memory/episodes/jon-gina-entrepreneurship-journey.md` — 第 17 行："1 月 29 日，Gina 已为自己的服装店推出广告活动"

## 证据

- `[[raw:D2:1]]` — Gina 在 2023 年 1 月 29 日说："I just launched an ad campaign for my clothing store in hopes of growing the business."

## 不确定

无。原始消息明确记录了具体日期和内容。
```

### 19 When was Jon in Paris?

- 样本：conv-30
- 类型：temporal
- 标准答案：28 January 2023
- 证据：D2:4
- judge：1
- 理由：候选回答正确指出Jon在2023年1月28日（巴黎当地时间）去了巴黎，与标准答案一致，且依据证据原文合理推断。
- 耗时：organize 50.524887166s / recall 10171ms / judge 2338ms

```markdown
## 回忆结果

Jon 在 **2023 年 1 月 28 日**（巴黎当地时间）去了巴黎。他在 1 月 29 日的对话中对 Gina 说："Oh, I've been to Paris yesterday! It was sooo cool." 当时他正在为舞蹈工作室物色场地，分享了一张带有蓝色地板和粉色墙壁的浴室照片。

## 相关节点

- [[episodes/jon-gina-entrepreneurship-journey.md]]（Session 2）
- [[facts/jon-persona.md]]

## 证据

- `[[raw:D2:4]]`：Jon 在 2023 年 1 月 29 日说 "I've been to Paris yesterday! It was sooo cool."

## 不确定

无。消息原文直接给出了时间线索（"yesterday" 相对 1 月 29 日），可以确认是 1 月 28 日。未提及具体原因或行程细节。
```

### 20 When did Gina team up with a local artist for some cool designs?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D5:5
- judge：1
- 理由：候选回答正确给出了具体日期2023年2月8日，属于2023年2月，与标准答案'February, 2023'一致，且与证据原文吻合。
- 耗时：organize 50.524887166s / recall 7925ms / judge 2978ms

```markdown
## 回忆结果

Gina 在 **2023 年 2 月 8 日**（Session 5）告诉 Jon，她与一位本地艺术家（local artist）合作，为自己的在线服装店推出了独家设计。她谈到灵感来自一本时尚杂志，想要给顾客与众不同的东西。

## 相关节点

- [[memory/facts/gina-persona.md]]
- [[memory/episodes/jon-gina-entrepreneurship-journey.md]]

## 证据

- [[raw:D5:5]] — "I've been working hard on my online store and just teamed up with a local artist for some cool designs."
- [[raw:D5:7]] — "I got the idea from a fashion mag … I worked with the artist to make it happen."

## 不确定

无。原始消息明确记录了日期和内容。
```

### 21 When did Maria donate her car?

- 样本：conv-41
- 类型：temporal
- 标准答案：21 December 2022
- 证据：D2:1
- judge：1
- 理由：候选回答正确指出捐赠日期为2022年12月21日，与标准答案一致，且基于证据原文中‘yesterday’（2022年12月22日对话）的推断合理。
- 耗时：organize 47.127440042s / recall 13392ms / judge 2135ms

```markdown
## 回忆结果

Maria 在 **2022年12月21日** 捐赠了她的旧车。

根据原始消息记录，2022年12月22日的对话中，Maria 告诉 John 她前一天（即12月21日）把旧车捐给了她做志愿者的收容所。

## 相关节点

- `memory/facts/maria-profile.md`
- `memory/episodes/john-maria-conversations.md`

## 证据

- Maria 在对话中说："In the meantime, I donated my old car to a homeless shelter I volunteer at yesterday." [[raw:D2:1]]

## 不确定

无。证据清晰，捐赠时间是对话日期（2022年12月22日）的前一天，即 **2022年12月21日**。
```

### 22 What martial arts has John done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Kickboxing, Taekwondo
- 证据：D2:28, D1:4
- judge：1
- 理由：候选回答正确列出了Kickboxing和Taekwondo，与标准答案一致，且引用了证据原文。
- 耗时：organize 47.127440042s / recall 12222ms / judge 1823ms

```markdown
## 回忆结果

John 练过两种武术：

1. **Kickboxing**（踢拳）—— 2022年12月对话中他说 "I'm doing kickboxing and it's giving me so much energy."
2. **Taekwondo**（跆拳道）—— 2022年12月对话中他说 "I'm off to do some taekwondo!"

## 相关节点

- `memory/facts/john-profile.md`（第33行：健身与运动）
- `memory/episodes/john-maria-conversations.md`

## 证据

- `[[raw:D1:4]]` — "I'm doing kickboxing and it's giving me so much energy."
- `[[raw:D2:28]]` — "I'm off to do some taekwondo!"

## 不确定

无。两条 raw evidence 分别明确提及 kickboxing 和 taekwondo，无歧义。
```

### 23 What type of volunteering have John and Maria both done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Volunteering at a homeless shelter
- 证据：D3:5, D2:1
- judge：1
- 理由：候选回答明确指出John和Maria都参与过收容所志愿服务（homeless shelter volunteering），与标准答案一致。
- 耗时：organize 47.127440042s / recall 19757ms / judge 2545ms

```markdown
## 回忆结果

John 和 Maria 都参与过**收容所志愿服务（homeless shelter volunteering）**。两人都在无家可归者收容所做志愿者，分发食物和物资。

Maria 长期在收容所服务，还专门为收容所儿童举办过活动、组织过餐食活动；John 也去收容所分发过食物和物资、组织过玩具捐赠活动。两人还曾**一起做志愿者（volunteered together）**，在一场食物相关的活动中并肩服务。

## 相关节点

- `facts/john-profile.md`（第 37-41 行：社区服务）
- `facts/maria-profile.md`（第 16-23 行：志愿者与慈善活动）
- `topics/john-maria-friendship.md`（第 9 行：共同价值观 — 社区服务）

## 证据

- Maria 说："Been busy volunteering at the homeless shelter..." [[raw:D1:3]]
- John 说："We went to a homeless shelter to give out food and supplies..." [[raw:D3:5]]
- Maria 说："Last week I volunteered at a shelter during an event for kids..." [[raw:D5:6]]
- Maria 说："I've been volunteering at a homeless shelter and it's really rewarding." [[raw:D7:3]]
- Maria 对 John 说："Remember when we volunteered together last year? It was such a fulfilling experience."（配图：两人在食物托盘前握手） [[raw:D9:17]]

## 不确定

无。两人都参与收容所志愿服务的证据充分。
```

### 24 When did John join the online support group?

- 样本：conv-41
- 类型：temporal
- 标准答案：The week before 1 January 2023
- 证据：D3:1
- judge：1
- 理由：候选回答正确推断出加入时间为2022年12月最后一周（即2023年1月1日前一周），与标准答案“The week before 1 January 2023”一致。尽管候选回答对“support group”与“service-focused group”的措辞差异进行了讨论，但核心时间维度回答正确，且语义上包含标准答案。
- 耗时：organize 47.127440042s / recall 18286ms / judge 4168ms

```markdown
## 回忆结果

John 在 **2023年1月1日** 的对话中提到，他于 **上周**（即约 **2022年12月最后一周**）加入了一个服务型在线社群。

## 相关节点

- `episodes/john-maria-conversations.md` — Session 3 (2023-01-01)
- `facts/john-profile.md` — 社区服务部分

## 证据

- [[raw:D3:1]] — John 在 2023年1月1日说："I joined a service-focused online group last week..."
- [[raw:D3:3]] — John 补充说这个群体里大家分享故事、建议和鼓励，有共同的服务热情。

## 不确定

用户问的是 "online support group"。Raw evidence 中的表述是 **"service-focused online group"**（服务型网上社群），其性质偏向社区服务/志愿者活动，而非典型的心理/健康互助支持小组。没有找到其他明确标注为 "support group" 的加入记录。如果用户指的就是这个 service-focused online group，加入时间为 **2022年12月最后一周（约12月25日前后）**；如果特指另一种类型的 support group，则当前记忆图中无相关证据。
```

### 25 When did Maria go to the beach?

- 样本：conv-41
- 类型：temporal
- 标准答案：December 2022
- 证据：D3:15
- judge：1
- 理由：候选回答明确指出Maria在2022年12月去海滩，与标准答案December 2022一致，且引用了证据中的相对时间推断，未与证据原文冲突。
- 耗时：organize 47.127440042s / recall 9791ms / judge 2744ms

```markdown
## 回忆结果

Maria 在 **2022年12月**（上个月，相对于 2023年1月1日会话）去海滩看日落。

## 相关节点

- `memory/episodes/john-maria-conversations.md` — Session 3 (2023-01-01)
- `memory/facts/maria-profile.md`

## 证据

- Session 3 (2023-01-01) 中，Maria 分享了一张海边日落照片，并说："I took it at the beach last month." [[raw:D3:14]]
- 图片描述为 "a photo of a sunset over the ocean with a wave coming in" [[raw:D3:12]]

## 不确定

无。证据明确显示 Maria 在 2022年12月去海滩拍摄了日落照片。
```

### 26 What items des John mention having as a child?

- 样本：conv-41
- 类型：single-hop
- 标准答案：A doll, a film camera
- 证据：D5:13, D3:15
- judge：1
- 理由：候选回答正确列出了John提到的童年物品：小娃娃和胶片相机，与标准答案一致。
- 耗时：organize 47.127440042s / recall 7964ms / judge 2185ms

```markdown
## 回忆结果

John 提到小时候拥有过两样物品：

1. **一个小娃娃 (little doll)** —— 让他感觉更好，提醒他要关照他人。
2. **一台胶片相机 (film camera)** —— 用来拍了很多海滩照片。

## 相关节点

- `memory/facts/john-profile.md`（第21-22行）
- `memory/episodes/john-maria-conversations.md`

## 证据

- 童年娃娃：`[[raw:D5:13]]`
- 童年胶片相机：`[[raw:D3:15]]`

## 不确定

无。两条证据均已被原始消息核实。
```

### 27 What might John's financial status be?

- 样本：conv-41
- 类型：multi-hop
- 标准答案：Middle-class or wealthy
- 证据：D5:5
- judge：0
- 理由：候选回答认为John处于财务紧张状态，与标准答案‘中产或富裕’相矛盾；且未引用或符合证据原文D5:5（暗示富裕），核心答案错误。
- 耗时：organize 47.127440042s / recall 22421ms / judge 6649ms

```markdown
## 回忆结果

Based on the recorded conversations (December 2022 – April 2023), John was under **financial strain / experiencing money problems** at that time. Key indicators:

- **Car breakdown causing financial pressure**: In April 2023, John's car broke down on his way to work. He described it as "putting a strain on my wallet" and said he was dealing with "money problems" while staying positive. [[raw:D11:1]] [[raw:D11:3]]
- **Family to support**: John is married with multiple children, including a 1-year-old son (Kyle). [[raw:D8:2]] [[raw:D8:4]]
- **Recent graduate**: He graduated from university in April 2023, around the same period. [[raw:D9:2]] [[raw:D9:4]]
- **Has a job**: He was on his way to work when the car broke down, and he has a colleague (Rob). [[raw:D11:1]] [[raw:D7:16]]

The overall picture is someone who **works, has a family, recently completed university, but was actively feeling the pinch of tight finances** — a car repair was enough to create noticeable hardship. He remained optimistic and was pursuing community leadership (local politics, military service) as longer-term paths.

## 相关节点

- [[facts/john-profile.md]]
- [[episodes/john-maria-conversations.md]] (Session 11)
- [[topics/john-maria-friendship.md]]

## 证据

- 2023年4月10日：John 告诉 Maria 他的车坏了，"putting a strain on my wallet" [[raw:D11:1]]
- 同一对话中：John 说 "it's been tough with car trouble and money problems" [[raw:D11:3]]
- John 已婚，有多个子女，包括一岁儿子 Kyle [[raw:D8:2]] [[raw:D8:4]]
- John 2023年4月大学毕业 [[raw:D9:2]] [[raw:D9:4]]

## 不确定

- **具体职业/收入水平**：记忆中没有明确记录 John 的职位、行业或具体收入数字。只知道他有工作（有同事 Rob，车坏时正在去上班路上），但无

...（已截断）
```

### 28 Who gave Maria's family money when she was younger and her family was going through tough times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Her aunt
- 证据：D6:9, D5:8
- judge：1
- 理由：候选回答正确指出是Maria的阿姨（aunt）在她家困难时提供了帮助，与标准答案“Her aunt”语义一致，且引用了证据原文中的相关内容。
- 耗时：organize 47.127440042s / recall 8484ms / judge 2998ms

```markdown
## 回忆结果

Maria 的阿姨（aunt）在她家经济困难时帮助他们渡过难关。Maria 提到，她的阿姨相信志愿服务，在她家 struggling 时曾伸出援手，这激励了 Maria 投身志愿工作。

## 相关节点

- `memory/facts/maria-profile.md`（第41行）
- `memory/topics/john-maria-friendship.md`

## 证据

- Maria 在 2023年1月28日的对话中说：*"My aunt believed in volunteering, and used to help my family out when we were struggling, so I'm inspired by her."* [[raw:D5:8]]

## 不确定

无。证据直接回答了问题。
```

### 29 When did Maria meet Jean?

- 样本：conv-41
- 类型：temporal
- 标准答案：February 24, 2023
- 证据：D7:1
- judge：1
- 理由：候选回答明确给出Maria与Jean相遇的时间为2023年2月24日，与标准答案一致，且引用证据支持。证据原文中'While volunteering yesterday'结合对话日期2023年2月25日，可推出昨天为2月24日，符合时间维度。无矛盾。
- 耗时：organize 47.127440042s / recall 9394ms / judge 2996ms

```markdown
## 回忆结果

Maria 在收容所做志愿者时遇到了 Jean。根据 Maria 本人的描述，她在 **2023年2月24日**（Session 7 的前一天）做志愿者时认识了 Jean——一位经历离婚、失业、无家可归但仍保持乐观的女性。

## 相关节点

- `memory/episodes/john-maria-conversations.md` — Session 7 (2023-02-25)
- `memory/facts/maria-profile.md` — 深刻经历

## 证据

- `[[raw:D7:5]]` — Maria 在 2023年2月25日的对话中说："While volunteering yesterday, I met this amazing woman, Jean..."

## 不确定

无。证据清晰，时间精确到日。
```

### 30 What test has John taken multiple times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：The military aptitude test
- 证据：D8:18, D3:11
- judge：1
- 理由：候选回答明确指出John多次参加的测试是military aptitude test，与标准答案一致，且证据原文支持。
- 耗时：organize 47.127440042s / recall 9134ms / judge 2506ms

```markdown
## 回忆结果

John 多次参加的测试是 **military aptitude test（军事能力倾向测试）**。他最初未能通过，后来重新参加并取得了好成绩。

## 相关节点

- [[memory/facts/john-profile.md]]（第28-30行）
- [[memory/topics/john-maria-friendship.md]]（第15行）

## 证据

- 最初未通过军事能力倾向测试：[[raw:D3:11]]
- 重新参加测试并取得好成绩：[[raw:D8:18]]

## 不确定

无。John 多次参加的测试已明确为 military aptitude test。
```