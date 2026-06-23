# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T23:14:55+08:00
- 结束时间：2026-06-23T23:25:38+08:00
- 模型：deepseek-v4-flash
- sample_limit：3
- qa_limit：10
- 总体准确率：29/30 96.67%
- multi-hop：1/2 50.00%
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
- 理由：候选回答正确推断出Caroline参加LGBTQ支持小组的时间为2023年5月7日，与标准答案一致，且证据原文支持这一推断。
- 耗时：organize 1m4.877011875s / recall 7426ms / judge 2125ms

```markdown
## 回忆结果

Caroline 在 **2023 年 5 月 7 日** 参加了 LGBTQ 支持小组。

## 相关节点

- `topics/caroline-lgbtq-journey.md`
- `facts/caroline-profile.md`

## 证据

- 2023 年 5 月 8 日的会话中，Caroline 说 "I went to a LGBTQ support group yesterday" [[raw:D1:3]]
- 支持小组中跨性别者的故事令她深受鼓舞 [[raw:D1:5]]
- 支持小组让她感到被接纳，获得勇气接纳自己 [[raw:D1:7]]

## 不确定

无。证据链完整，时间明确。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确指出画作是2022年画的，与标准答案一致。
- 耗时：organize 1m4.877011875s / recall 13423ms / judge 1732ms

```markdown
## 回忆结果

Melanie 画了一幅湖上日出（lake sunrise）画作。她在 2023 年 5 月 8 日的对话中提到，这幅画是 **去年（2022 年）** 画的。

## 相关节点

- [[memory/facts/melanie-profile.md]] — 创意表达部分提到"绘画（画过湖上日出）"
- [[memory/topics/caroline-melanie-friendship.md]]

## 证据

- [[raw:D1:12]] — 2023 年 5 月 8 日，Melanie 分享了一幅湖上日落的画作照片
- [[raw:D1:13]] — Caroline 询问这是否是 Melanie 自己的画
- [[raw:D1:14]] — Melanie 回答："Yeah, I painted that lake sunrise last year! It's special to me."

## 不确定

没有更精确的日期。只知道是 **2022 年**（相对 "last year"，以 2023 年 5 月 8 日为参照），具体月份和日期未知。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到Psychology/Mental Health和Counseling，与标准答案的Psychology和counseling certification语义一致，且证据原文支持，核心答案正确。
- 耗时：organize 1m4.877011875s / recall 20761ms / judge 2094ms

```markdown
## 回忆结果

Caroline 会倾向于在 **Psychology / Mental Health** 以及 **Counseling** 领域继续深造。具体方向是面向跨性别群体的心理健康咨询。

- 她明确表示要 "continue my edu"（继续学业），并探索职业方向 [[raw:D1:9]]
- 她多次表达对 counseling 和 mental health 工作的热情，希望帮助有类似经历的人 [[raw:D1:11]][[raw:D7:5]]
- 具体方向是帮助跨性别者自我接纳和支持心理健康，为此已参加 LGBTQ+ 咨询研讨会，学习治疗方法 [[raw:D4:13]]
- 她将自己的经历与心理健康意识联系起来，希望为他人创造安全空间 [[raw:D4:15]]

因此合理推断她会攻读 **Psychology / Mental Health** 作为上位学科，并进一步获取 **counseling certification / counseling training**（心理咨询认证或培训），专业方向为 **LGBTQ+ / transgender mental health**。

## 相关节点

- [[topics/caroline-career-and-family.md]]
- [[facts/caroline-profile.md]]

## 证据

- [[raw:D1:9]] — "Gonna continue my edu and check out career options"
- [[raw:D1:11]] — "I'm keen on counseling or working in mental health - I'd love to support those with similar issues"
- [[raw:D4:13]] — "thinking of working with trans people... went to an LGBTQ+ counseling workshop... talked about different therapeutic methods"
- [[raw:D4:15]] — "my own journey... made me care more about mental health... passionate about creating a safe place"
- [[raw:D7:5]] — "still looking into counseling and mental health jobs... want to help make that happen"

## 不确定

没有找到她已入读具体学校、学位项目或认证机构的 raw evidence。她的教育规划（continue edu）在对话中是一个方向性声明，尚未明确具体是大学学位（如 Psychology 本科/硕士）还是职业认证（如 licensed counselor program）。
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答正确包含了标准答案中的核心内容“收养机构（adoption agencies）”，虽然额外补充了心理咨询相关内容，但并未改变被问维度且核心答案正确。
- 耗时：organize 1m4.877011875s / recall 12257ms / judge 4062ms

```markdown
## 回忆结果

Caroline 在 2023 年 5 月至 8 月期间主要研究了两方面内容：

**1. 收养机构（adoption agencies）**
她正在研究收养机构，目标是给需要家的孩子一个充满爱的家。她专门选择了帮助 LGBTQ+ 群体收养的机构，并参加了一场收养理事会会议（council meeting for adoption）。

**2. 心理咨询/心理健康工作（counseling / mental health work）**
她持续了解和探索心理咨询或心理健康领域的工作方向。6 月下旬她参加了一次 LGBTQ+ 心理咨询研讨会（LGBTQ+ counseling workshop），学习针对跨性别者的治疗方法与最佳实践；此后她仍在持续深入调研咨询和心理健康相关工作。

此外，她在 5 月初的一次对话中也提到要去"做一些研究"（do some research），但未具体说明内容。

## 相关节点
- [[topics/caroline-career-and-family.md]]
- [[facts/caroline-profile.md]]
- [[topics/caroline-melanie-friendship.md]]

## 证据
- 收养机构研究：[[raw:D2:8]]、[[raw:D2:10]]、[[raw:D2:12]]
- 收养理事会会议：[[raw:D8:9]]
- LGBTQ+ 心理咨询研讨会：[[raw:D4:13]]
- 持续调研心理咨询/心理健康工作：[[raw:D6:3]]、[[raw:D7:5]]

## 不确定

D1:17 中 Caroline 提到要去做"一些研究"，但未明确说明具体议题，无法确认与上述哪个研究方向直接相关。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确指出了Caroline的性别身份为跨性别女性，与标准答案一致。
- 耗时：organize 1m4.877011875s / recall 14262ms / judge 2288ms

```markdown
## 回忆结果

Caroline 是记忆图中记录的一位跨性别女性，具体身份如下：

- **性别身份**：跨性别女性，来自瑞典，约 2020 年开始 transition（截至 2023 年 6 月已过渡三年）。[[raw:D3:1]] [[raw:D4:3]]
- **职业方向**：正在探索心理咨询/心理健康领域，尤其是帮助跨性别者，曾参加 LGBTQ+ 咨询研讨会。[[raw:D4:13]] [[raw:D1:11]]
- **家庭规划**：单身，计划以单亲家长身份收养孩子，选用 LGBTQ+ 友好的收养机构。[[raw:D2:8]] [[raw:D2:12]] [[raw:D2:14]]
- **社会角色**：LGBTQ+ 倡导者，加入 LGBTQ 青年导师项目（辅导跨性别青少年），参与 "Connected LGBTQ Activists" 团体，计划举办 LGBTQ 艺术展。[[raw:D9:2]] [[raw:D10:3]] [[raw:D9:12]]
- **人际关系**：与 Melanie 是亲密朋友，2023 年 5 月至 8 月有 11 段友谊对话记录，两人互相支持，探讨生活、职业和家庭梦想。
- **性格与爱好**：重视自我接纳、真实表达、家庭；热爱阅读、绘画、学习弹钢琴；喜欢蓝色和向日葵。

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/topics/caroline-career-and-family.md`
- `memory/topics/caroline-lgbtq-journey.md`
- `memory/topics/caroline-melanie-friendship.md`
- `memory/topics/people.md`
- `memory/topics/relationships.md`

## 证据

- [[raw:D4:3]] — 跨性别女性，从瑞典移居
- [[raw:D3:1]] — 2020 年开始 transition，约 3 年
- [[raw:D2:14]] — 单身，计划单亲收养
- [[raw:D2:8]] [[raw:D2:12]] — 研究收养机构，选 LGBTQ+ 友好机构
- [[raw:D1:11]] — 对咨询/心理健康工作感兴趣
- [[raw:D4:13]] — 参加 LGBTQ+ 咨询研讨会，想帮助跨性别者
- [[raw:D9:2]] [[raw:D9:6]] — 加入 LGBTQ 青年导师项目
- [[raw:D10:3]] [[raw:D10:5]] — 加入 "Connected LGBTQ Activists" 团体

## 不确定

无。上述身份信息均有足够的原始消息证据支持。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答正确推断出‘last Saturday’相对于2023年5月25日为2023年5月20日（星期六），与证据原文一致。标准答案声称是‘星期日’，与证据原文冲突，已标记 gold_conflict。
- 耗时：organize 1m4.877011875s / recall 8446ms / judge 4669ms

```markdown
## 回忆结果

Melanie 在 **2023 年 5 月 20 日（星期六）** 参加了一场心理健康慈善跑（charity race for mental health）。

## 相关节点

- `memory/facts/melanie-profile.md`
- `memory/topics/caroline-melanie-friendship.md`

## 证据

- [[raw:D2:1]]：在 2023 年 5 月 25 日的对话中，Melanie 告诉 Caroline："I ran a charity race for mental health last Saturday"——"last Saturday"即 **2023 年 5 月 20 日**。

## 不确定

无。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划在2023年6月（下个月）去露营，与标准答案June 2023一致；虽然提到了后续执行情况，但不影响核心时间维度的正确性。
- 耗时：organize 1m4.877011875s / recall 9437ms / judge 2600ms

```markdown
## 回忆结果

Melanie 在 2023 年 5 月 25 日的对话中表示，她和家人正在考虑 **下个月（即 2023 年 6 月）去露营**。后来在 6 月 27 日的对话中她确认上周已经带家人去山里露营了，说明计划已执行。

## 相关节点

- topics/caroline-melanie-friendship.md
- facts/melanie-profile.md

## 证据

- 2023 年 5 月 25 日（session_2），Melanie 说孩子们对暑假很兴奋，**"We're thinking about going camping next month."** [[raw:D2:7]]

## 不确定

无。原始消息明确记录了计划时间和后续执行情况。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确说Caroline是单身，与标准答案一致，且证据原文支持此结论。
- 耗时：organize 1m4.877011875s / recall 9718ms / judge 1901ms

```markdown
## 回忆结果

Caroline 是**单身**。她正在计划作为单亲家长收养孩子，组建家庭。

## 相关节点

- memory/facts/caroline-profile.md
- memory/topics/caroline-career-and-family.md

## 证据

- 「单身，正在计划作为单亲家长收养孩子」 [[raw:D2:14]] — Caroline 本人说："It'll be tough as a single parent, but I'm up for the challenge!"

## 不确定

无。证据清晰一致。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答明确指出演讲发生在2023年6月9日的前一周，与标准答案'2023年6月9日前一周'语义一致，时间维度正确。
- 耗时：organize 1m4.877011875s / recall 16513ms / judge 1949ms

```markdown
## 回忆结果

Caroline 在学校做了一次演讲，分享自己的跨性别历程（transgender journey），鼓励学生参与 LGBTQ 社群。根据原始消息，她在 **2023 年 6 月 9 日** 的对话中向 Melanie 提到这件事，并说明演讲发生在"上周"（last week）。因此演讲时间大约是 **2023 年 5 月底至 6 月初**（June 9, 2023 的前一周）。

## 相关节点

- `facts/caroline-profile.md` — 关键事件时间线
- `topics/caroline-lgbtq-journey.md`

## 证据

- [[raw:D3:1]] — Caroline 在 2023 年 6 月 9 日告诉 Melanie："I wanted to tell you about my school event last week. It was awesome! I talked about my transgender journey and encouraged students to get involved in the LGBTQ community."

## 不确定

- 原始消息未给出学校活动的具体日期，只说是"last week"（相对于 2023 年 6 月 9 日），因此无法确定演讲的确切日/月。可以确认的时间范围是 2023 年 5 月底至 6 月初。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答正确指出了Caroline与friends, family, mentors聚会的时间为2023年6月2日至8日（即6月9日前一周），符合标准答案。候选回答中额外的第二次聚会信息不影响核心答案的正确性。
- 耗时：organize 1m4.877011875s / recall 18341ms / judge 5562ms

```markdown
## 回忆结果

Caroline 在 2023 年 5 月至 8 月期间至少有两次与 friends、family、mentors 的聚会：

1. **约 2023 年 6 月 2 日至 6 月 8 日（early June）**—— Caroline 与 friends、family 和 mentors 一起聚会。她在 6 月 9 日的对话中说："Here's a pic from when we met up last week!"，照片显示家人在院子里的合影。

2. **约 2023 年 6 月 29 日至 7 月 5 日（late June / early July）**—— Caroline 与 friends 和 family 一起野餐。她在 7 月 6 日的对话中说："We even had a picnic last week!"，照片显示一群女性坐在公园毯子上。

## 相关节点

- [[facts/caroline-profile.md]]
- [[topics/caroline-career-and-family.md]]
- [[topics/caroline-melanie-friendship.md]]
- [[topics/people.md]]

## 证据

- [[raw:D3:11]] — 6 月 9 日，Caroline 提到 friends、family、mentors "met up last week"（约 6 月初）
- [[raw:D6:11]] — 7 月 6 日，Caroline 提到和 friends、family "had a picnic last week"（约 6 月底/7 月初）

## 不确定

- 无法确定两次聚会的 exact 具体日期，raw evidence 只提供了相对时间 "last week"。
- 没有明确证据显示 Caroline 单独与 family（她在瑞典的家人）见面——她提到的 family 可能指她在现居住地的支持网络和家人般的朋友。
```

### 11 When Jon has lost his job as a banker?

- 样本：conv-30
- 类型：temporal
- 标准答案：19 January, 2023
- 证据：D1:2
- judge：1
- 理由：候选回答准确给出了日期2023年1月19日，与标准答案一致，且正确引用证据原文。
- 耗时：organize 55.181378625s / recall 7023ms / judge 1530ms

```markdown
## 回忆结果

Jon 在 **2023 年 1 月 19 日** 失去了银行工作。他在 2023 年 1 月 20 日的对话中说 "Lost my job as a banker yesterday"。

## 相关节点

- `memory/facts/jon-profile.md` — Jon 个人档案
- `memory/episodes/gina-jon-2023-conversations.md` — Gina 与 Jon 的对话历程

## 证据

- [[raw:D1:2]] — "[4:04 pm on 20 January, 2023 session_1] Jon：Hey Gina! Good to see you too. Lost my job as a banker yesterday, so I'm gonna take a shot at starting my own business."

## 不确定

无。证据清晰直接。
```

### 12 When Gina has lost her job at Door Dash?

- 样本：conv-30
- 类型：temporal
- 标准答案：January, 2023
- 证据：D1:3
- judge：1
- 理由：候选回答正确指出Gina在2023年1月失去Door Dash的工作，与标准答案一致。
- 耗时：organize 55.181378625s / recall 6369ms / judge 2452ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月**（2023 年 1 月 20 日的对话中确认当月失业）失去了 Door Dash 的工作。

## 相关节点

- `memory/facts/gina-profile.md`
- `memory/episodes/gina-jon-2023-conversations.md`

## 证据

- Gina 在 2023 年 1 月 20 日的对话中亲口说："I also lost my job at Door Dash this month." [[raw:D1:3]]

## 不确定

无。时间点和事件均已由原始消息明确证实。
```

### 13 How do Jon and Gina both like to destress?

- 样本：conv-30
- 类型：open-domain
- 标准答案：by dancing
- 证据：D1:7, D1:6
- judge：1
- 理由：候选回答明确指出Jon和Gina都主要通过跳舞（dance）来减压，与标准答案'by dancing'一致；虽然额外提到Jon也去健身房，但核心维度正确，不应扣分。
- 耗时：organize 55.181378625s / recall 16386ms / judge 2023ms

```markdown
## 回忆结果

Jon 和 Gina 都主要通过**跳舞（dance）**来减压。对他们两人而言，舞蹈是长期的核心减压方式——Jon 称之为从小到大的"stress-buster"，Gina 则称舞蹈是她的"stress fix"和"go-to for stress relief"。此外，Jon 也开始去健身房（gym）来保持身心状态。

**Jon：** 跳舞是他的减压方式，从小就是；在舞蹈中他感到最有活力、最真实。同时也开始去健身房。

**Gina：** 舞蹈是她释放压力的首选方式，一跳舞所有烦恼就消失，并认为舞蹈是心理健康的重要工具。

## 相关节点

- [[memory/facts/jon-profile.md]]
- [[memory/facts/gina-profile.md]]
- [[memory/episodes/gina-jon-2023-conversations.md]]

## 证据

- [[raw:D11:5]] — Jon："It's been my stress-buster since childhood!"
- [[raw:D11:7]] — Jon："Dancing helps me de-stress. It's where I'm most alive."
- [[raw:D9:7]] — Jon：跳舞是他的"happy place"和自我表达方式
- [[raw:D6:1]] — Jon：开始去健身房以保持状态
- [[raw:D1:7]] — Gina："Dance is pretty much my go-to for stress relief."
- [[raw:D2:11]] — Gina："dance it out when you need to destress"
- [[raw:D8:6]] — Gina："Dance is my stress relief"
- [[raw:D11:6]] — Gina："Dance is my stress fix too... all my worries vanish"

## 不确定

无需额外证据，问题已由多条原始消息直接回答。
```

### 14 What do Jon and Gina both have in common?

- 样本：conv-30
- 类型：single-hop
- 标准答案：They lost their jobs and decided to start their own businesses.
- 证据：D1:2, D1:3, D1:4, D2:1
- judge：1
- 理由：候选回答明确包含了‘双双失业’和‘失业后都创办了自己的生意’，与标准答案‘失去工作并决定创业’核心一致。额外补充内容不改变核心答案，且未与证据原文矛盾。
- 耗时：organize 55.181378625s / recall 12502ms / judge 5658ms

```markdown
## 回忆结果

Jon 和 Gina 有以下共同点：

1. **2023 年 1 月双双失业** — Jon 失去银行工作，Gina 失去 Door Dash 工作，之后都选择创业。
2. **都热爱当代舞（contemporary dance）** — 两人都明确说当代舞是自己最喜欢的舞种。
3. **都有舞蹈比赛经历** — Jon 的舞团曾在本地比赛获第一名；Gina 15 岁时团队以当代舞作品"Finding Freedom"赢得地区赛第一名。
4. **都用舞蹈作为减压和保持心理健康的方式** — 两人在 Session 11 中确认舞蹈是各自的"stress-buster"和"stress fix"。
5. **失业后都创办了自己的生意** — Jon 开办舞蹈工作室，Gina 创办服装店（后获时尚实习）。
6. **在整个创业过程中相互支持鼓励** — 12 次对话充满鼓励、建议和情感支持。

## 相关节点

- `memory/facts/gina-profile.md`
- `memory/facts/jon-profile.md`
- `memory/episodes/gina-jon-2023-conversations.md`

## 证据

- 两人都在 2023 年 1 月失业且都热爱当代舞：[[raw:D1:2]], [[raw:D1:3]], [[raw:D1:8]], [[raw:D1:9]]
- 两人都有舞蹈比赛获奖经历：[[raw:D1:16]], [[raw:D1:17]], [[raw:D1:19]]
- 两人都视舞蹈为减压和心理健康工具：[[raw:D11:5]], [[raw:D11:6]], [[raw:D11:7]], [[raw:D11:8]]

## 不确定

无。以上共同点均有原始证据直接支持。
```

### 15 Why did Jon decide to start his dance studio?

- 样本：conv-30
- 类型：open-domain
- 标准答案：He lost his job and decided to start his own business to share his passion.
- 证据：D1:2, D1:4
- judge：1
- 理由：候选回答正确回答了Jon开办舞蹈工作室的原因：失去银行工作后，决定将自己的舞蹈热情转化为事业并与他人分享，与标准答案吻合。
- 耗时：organize 55.181378625s / recall 15087ms / judge 2552ms

```markdown
## 回忆结果

Jon 决定开办舞蹈工作室的核心原因是：**失去银行工作后，决心将自幼热爱的舞蹈从"激情与出口"转化为事业，并与更多人分享舞蹈带来的快乐。**

具体来说：

1. **失业触发转型** — 2023 年 1 月 Jon 失去了银行工作，这成为他下决心创业的直接契机。[[raw:D1:2]]
2. **自幼热爱舞蹈** — 他从童年就开始跳舞，舞蹈一直是他的激情和"出口"（escape）。他认为当代舞（contemporary）"极富表现力和力量"（expressive and powerful）。[[raw:D1:4]][[raw:D1:6]][[raw:D1:8]]
3. **渴望分享快乐** — 他不仅自己热爱舞蹈，还"想教给别人舞蹈带给我的那种快乐"。[[raw:D1:4]][[raw:D1:6]]
4. **想让更多人体验到舞台的感染力** — 他的舞团曾在本地比赛中拿过第一名，他渴望把那种体验传递给更多人。[[raw:D1:16]]
5. **将激情变成职业** — 他明确说"现在我要把对舞蹈的热情变成生意"，并决心"无论多难都要做成"。[[raw:D5:10]]
6. **自我表达与快乐** — 跳舞是他做回自己、找到内心快乐的方式，他学会了把"自己的快乐放在第一位"。[[raw:D9:7]]

## 相关节点

- [[facts/jon-profile.md]]
- [[episodes/gina-jon-2023-conversations.md]]

## 证据

- [[raw:D1:2]] — Jon 告知 Gina 自己失去了银行工作，决定创业。
- [[raw:D1:4]] — Jon 说因为热爱舞蹈，想通过开工作室与他人分享。
- [[raw:D1:6]] — 舞蹈从小就是他的激情和出口，他想教给别人舞蹈带来的快乐。
- [[raw:D1:8]] — 当代舞是他最爱的舞种，表达力强且有力。
- [[raw:D1:16]] — 舞团曾获第一名，他想传播那种舞台感染力。
- [[raw:D5:10]] — 离开安稳的银行工作，决心将舞蹈激情转化为事业。
- [[raw:D9:7]] — 跳舞是他的"happy place"和自我表达方式，把快乐放在第一位。

## 不确定

无 — 多个原始证据一致覆盖 Jon 开办舞蹈工作室的动机，不存在缺失或矛盾。
```

### 16 What Jon thinks the ideal dance studio should look like?

- 样本：conv-30
- 类型：single-hop
- 标准答案：By the water, with natural light and Marley flooring
- 证据：D1:20, D2:4, D2:8
- judge：1
- 理由：候选回答正确包含了标准答案中的三个核心要素：水边、自然光和Marley地板。额外提到的downtown位置和空间大小属于非核心补充描述，未改变问题所询问的核心内容，因此语义上正确回答了问题。
- 耗时：organize 55.181378625s / recall 12642ms / judge 4695ms

```markdown
## 回忆结果

Jon 对理想舞蹈工作室的设想包含以下要素：

1. **水边／海景** — 他在 Session 1 里分享了一张理想舞蹈工作室的照片，是一个能看到海景的房间（"ideal dance studio by the water" / "a room with a view of the ocean"）[[raw:D1:20]]
2. **自然光充足** — 他在找场地时特别看重"great natural light" [[raw:D2:4]]
3. **Downtown 位置** — 交通便利、易于到达 [[raw:D2:6]]
4. **Marley 舞蹈地板** — 防滑（grippy）又灵活，耐用且易清洁，有足够弹性能安全跳舞 [[raw:D2:8]]
5. **空间足够大、地板质量好** — 让他和学生可以安全跳舞 [[raw:D2:6]]

## 相关节点

- [[facts/jon-profile.md]]
- [[episodes/gina-jon-2023-conversations.md]]

## 证据

- [[raw:D1:20]] — Jon："Check my ideal dance studio by the water." 图片描述为 a room with a view of the ocean
- [[raw:D2:4]] — Jon："I even found a place with great natural light!"
- [[raw:D2:6]] — Jon："It's downtown which is awesome cuz it's easy to get to. Plus the natural light! Gotta check the size & floor quality too. We need a good dance floor with enough bounce for me & my students to dance safely."
- [[raw:D2:8]] — Jon："I'm after Marley flooring... It's great 'cause it's grippy but still lets you move, plus it's tough and easy to keep clean."

## 不确定

无。原始消息提供了明确且一致的一手描述。
```

### 17 When is Jon's group performing at a festival?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D1:24
- judge：1
- 理由：候选回答明确指出表演时间为2023年2月，与标准答案一致，且引用了证据原文中的‘下个月’和后续确认，核心时间维度正确。
- 耗时：organize 55.181378625s / recall 18849ms / judge 2317ms

```markdown
## 回忆结果

Jon 的舞团在 **2023 年 2 月** 在一个附近音乐节上进行了表演。

- 2023 年 1 月 20 日（第 1 次会话）：Jon 提到正在与一个小型舞团排练当代舞和 hip-hop 编舞，准备 **下个月** 在附近音乐节演出。
- 2023 年 2 月 8 日（第 5 次会话）：Jon 确认音乐节表演已结束，反响很好。

## 相关节点

- `memory/facts/jon-profile.md`（第 21-22 行）
- `memory/episodes/gina-jon-2023-conversations.md`

## 证据

- Jon 在 2023 年 1 月 20 日说正在完成编舞，"to perform at a nearby festival **next month**" [[raw:D1:24]]
- 在同一对话中，Jon 确认照片中的舞者就是"the ones performing at the festival" [[raw:D1:26]]
- 2023 年 2 月 8 日，Jon 说"Remember the festival I told you about? Had that performance and it was awesome" [[raw:D5:2]]

## 不确定

无。两条原始证据交叉确认了音乐节发生在 2023 年 2 月。没有后续音乐节表演的记录。
```

### 18 When did Gina launch an ad campaign for her store?

- 样本：conv-30
- 类型：temporal
- 标准答案：29 January, 2023
- 证据：D2:1
- judge：1
- 理由：候选回答明确给出了2023年1月29日，与标准答案一致，且引用了证据原文中的时间信息。
- 耗时：organize 55.181378625s / recall 9933ms / judge 2170ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月 29 日**（Session 2）为她的服装店启动了广告活动（ad campaign），旨在扩大业务。

## 相关节点

- [[facts/gina-profile.md]] — Gina 个人档案
- [[episodes/gina-jon-2023-conversations.md]] — Session 2: 2023-01-29

## 证据

- [[raw:D2:1]] — Gina 在 2023 年 1 月 29 日说："I just launched an ad campaign for my clothing store in hopes of growing the business."

## 不确定

无。证据明确记录了启动时间和事件。
```

### 19 When was Jon in Paris?

- 样本：conv-30
- 类型：temporal
- 标准答案：28 January 2023
- 证据：D2:4
- judge：1
- 理由：候选回答正确推断出Jon在巴黎的时间为2023年1月28日，与标准答案一致，且与证据原文的'昨日'逻辑相符。
- 耗时：organize 55.181378625s / recall 6679ms / judge 2254ms

```markdown
## 回忆结果

Jon 于 **2023 年 1 月 28 日**（会话日期为 2023 年 1 月 29 日，他说 "I've been to Paris yesterday"）在巴黎旅游。

## 相关节点

- `memory/facts/jon-profile.md` — Jon 个人档案，记录 "2023 年 1 月下旬去过巴黎旅游"
- `memory/episodes/gina-jon-2023-conversations.md` — 2023 年 1 月–5 月对话记录，包含 session_2

## 证据

- [[raw:D2:4]] — Jon 在 2023 年 1 月 29 日说："Oh, I've been to Paris yesterday!"
- [[raw:D2:5]] — Gina 回应确认巴黎话题

## 不确定

无。证据充分，时间明确。
```

### 20 When did Gina team up with a local artist for some cool designs?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D5:5
- judge：1
- 理由：候选回答给出了2023年2月8日，语义上包含了标准答案February, 2023，时间维度正确，无矛盾。
- 耗时：organize 55.181378625s / recall 6510ms / judge 1921ms

```markdown
## 回忆结果

Gina 在 **2023 年 2 月 8 日**（session_5）告诉 Jon，她刚和一位本地艺术家合作，为她的线上服装店设计了一批很酷的款式。

## 相关节点

- `episodes/gina-jon-2023-conversations.md` — session 5
- `facts/gina-profile.md`

## 证据

- [[raw:D5:5]] — Gina 说："I've been working hard on my online store and just teamed up with a local artist for some cool designs."
- [[raw:D5:7]] — Gina 说灵感来自一本时尚杂志，并和艺术家一起把设计做出来。

## 不确定

无。直接证据充分，时间和事件清晰。
```

### 21 When did Maria donate her car?

- 样本：conv-41
- 类型：temporal
- 标准答案：21 December 2022
- 证据：D2:1
- judge：1
- 理由：候选回答明确给出捐赠日期为2022年12月21日，与标准答案一致，正确回答了时间问题。
- 耗时：organize 58.06070675s / recall 7065ms / judge 2065ms

```markdown
## 回忆结果

Maria 于 **2022 年 12 月 21 日**（2022 年 12 月 22 日会话中提到"昨天"）将她的旧车捐赠给她做志愿者的 homeless shelter。

## 相关节点

- `memory/facts/maria-profile.md`
- `memory/episodes/maria-john-conversation-series.md`

## 证据

- `[[raw:D2:1]]` — "[6:10 pm on 22 December, 2022 session_2] Maria：…I donated my old car to a homeless shelter I volunteer at yesterday."

## 不确定

无。原始消息明确记录了日期和"yesterday"关系，可准确推断捐赠日为 2022 年 12 月 21 日。
```

### 22 What martial arts has John done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Kickboxing, Taekwondo
- 证据：D2:28, D1:4
- judge：1
- 理由：候选回答正确列出了John练习过的两种武术：Kickboxing和Taekwondo，与标准答案一致，且引用了证据原文。
- 耗时：organize 58.06070675s / recall 10238ms / judge 1417ms

```markdown
## 回忆结果

John 练习过两种 martial arts：
- **Kickboxing** — 2022 年 12 月他在和 Maria 的对话中提到自己在做 kickboxing，并说这让他充满能量。
- **Taekwondo** — 2022 年 12 月他在和 Maria 道别时说自己要去练 taekwondo。

## 相关节点

- `memory/facts/john-profile.md`（健身与健康章节）
- `memory/episodes/maria-john-conversation-series.md`

## 证据

- `[[raw:D1:4]]` — John: "I'm doing kickboxing and it's giving me so much energy."
- `[[raw:D2:28]]` — John: "I'm off to do some taekwondo!"

## 不确定

无。两种 martial arts 均有明确的 raw evidence 支持。
```

### 23 What type of volunteering have John and Maria both done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Volunteering at a homeless shelter
- 证据：D3:5, D2:1
- judge：1
- 理由：候选回答明确指出John和Maria都参与了homeless shelter（流浪者庇护所）的志愿服务，核心内容与标准答案一致。虽然补充了食物相关的细节，但未改变答案本质，符合评分规则。
- 耗时：organize 58.06070675s / recall 27186ms / judge 3516ms

```markdown
## 回忆结果

John 和 Maria 都参与过 **homeless shelter（流浪者庇护所）相关的食物/餐食志愿服务**。两人都曾在流浪者庇护所从事食物分发或餐食供应类志愿活动。

- **Maria**：在 homeless shelter 做志愿者（[[raw:D1:3]]），组织 charity event 为 homeless 提供餐食（[[raw:D6:1]]）
- **John**：去 homeless shelter 分发食物和物资（[[raw:D3:5]]），为失业者组织 food drive（[[raw:D6:10]]、[[raw:D6:12]]）
- 两人曾 **一起做志愿者（volunteered together）**，照片显示他们在 food tray 前握手（[[raw:D9:17]]），进一步印证共同参与的是食物相关的志愿服务。

## 相关节点

- [[memory/facts/maria-profile.md]]
- [[memory/facts/john-profile.md]]
- [[memory/episodes/maria-john-conversation-series.md]]
- [[memory/topics/relationships.md]]

## 证据

- [[raw:D1:3]] — Maria 在 homeless shelter 做志愿者
- [[raw:D3:5]] — John 去 homeless shelter 分发食物和物资
- [[raw:D6:1]] — Maria 组织 charity event 为 homeless 提供餐食
- [[raw:D6:10]] — John 为失业者组织 food drive
- [[raw:D6:12]] — John 说明组织 food drive 的动机
- [[raw:D9:17]] — Maria 回忆两人去年一起做志愿者，配图显示在 food tray 前

## 不确定

已找到足够的正向证据，无需额外核验。
```

### 24 When did John join the online support group?

- 样本：conv-41
- 类型：temporal
- 标准答案：The week before 1 January 2023
- 证据：D3:1
- judge：1
- 理由：候选回答正确将加入时间表述为‘2022年12月最后一周（约2022年12月25-31日）’，与标准答案‘the week before 1 January 2023’语义一致，且引用证据正确。
- 耗时：organize 58.06070675s / recall 10423ms / judge 2552ms

```markdown
## 回忆结果

John 在 **2022 年 12 月最后一周**（约 2022 年 12 月 25-31 日）加入了这个以服务为导向的在线互助组（service-focused online support group）。

## 相关节点

- `memory/facts/john-profile.md` — "加入 service-focused 在线小组"
- `memory/episodes/maria-john-conversation-series.md` — Session 3 (2023-01-01)

## 证据

2023 年 1 月 1 日的对话中，John 说："I joined a service-focused online group **last week**" [[raw:D3:1]]

## 不确定

无。加入时间有直接 raw evidence 支持。
```

### 25 When did Maria go to the beach?

- 样本：conv-41
- 类型：temporal
- 标准答案：December 2022
- 证据：D3:15
- judge：1
- 理由：候选回答明确指出Maria在2022年12月去了海滩，与标准答案一致，正确回答了问题的时间维度。
- 耗时：organize 58.06070675s / recall 13679ms / judge 2194ms

```markdown
## 回忆结果

Maria 在 **2022 年 12 月**（去年那个月）去了海滩。她在 2023 年 1 月 1 日的对话中分享了在海滩拍的日落照片，并说照片是上个月（即 2022 年 12 月）在海滩拍的。

## 相关节点

- `episodes/maria-john-conversation-series.md` — Session 3 (2023-01-01)
- `facts/maria-profile.md`

## 证据

- [[raw:D3:14]] — Maria 在 2023 年 1 月 1 日说："I took it at the beach last month."
- [[raw:D3:12]] — Maria 分享了日落海景照片。

## 不确定

无。证据明确显示 Maria 于 2022 年 12 月去了海滩。
```

### 26 What items des John mention having as a child?

- 样本：conv-41
- 类型：single-hop
- 标准答案：A doll, a film camera
- 证据：D5:13, D3:15
- judge：1
- 理由：候选回答正确列出了John提到的童年物品：一个小娃娃和一台胶卷相机，与标准答案语义一致。
- 耗时：organize 58.06070675s / recall 12274ms / judge 1867ms

```markdown
## 回忆结果

John 提到小时候拥有以下物品：

- **film camera（胶卷相机）** — 小时候用胶卷相机拍了很多海滩照片
- **a little doll（小娃娃）** — 小时候有个类似的小娃娃，总能让他感觉好一些

## 相关节点

- `memory/facts/john-profile.md`
- `memory/episodes/maria-john-conversation-series.md`

## 证据

- [[raw:D3:15]] — "It reminds me of the film camera I had as a kid, I took plenty of beach pics."
- [[raw:D5:13]] — "I had a little doll like this and it always made me feel better."

## 不确定

无。两项记忆均有 raw evidence 直接证实。
```

### 27 What might John's financial status be?

- 样本：conv-41
- 类型：multi-hop
- 标准答案：Middle-class or wealthy
- 证据：D5:5
- judge：0
- 理由：候选回答仅推断John为中产阶级，明确排除了wealthy的可能性，而标准答案包含Middle-class or wealthy，因此候选回答遗漏了‘wealthy’这一维度，与标准答案不符。
- 耗时：organize 58.06070675s / recall 30326ms / judge 4075ms

```markdown
## 回忆结果

John 的长期财务阶层推测为 **中产阶级（middle-class）**，同时截至 2023 年 4 月经历短期现金流压力。

**中产阶级线索**：有工作（上班途中车坏了，有同事 Rob）、有家庭（妻子和 1 岁儿子）、拥有并维修车辆、定期参加 kickboxing / taekwondo / 瑜伽课程、完成大学学位、带家人去太平洋西北海岸公路旅行（国家公园）、带家人听小提琴音乐会、组织社区 food drive 和玩具捐赠、参选 local politics。

**短期资金压力**：2023 年 4 月车坏了，他自己描述 "putting a strain on my wallet" 和 "money problems"，但仍在积极寻找解决方案保持乐观。这是突发性维修开支导致的临时现金流紧张，不足以改变其中产阶级的长期阶层判断。

没有证据表明他是富豪（wealthy）或贫困（poor）。

## 相关节点

- [[memory/facts/john-profile.md]]
- [[memory/episodes/maria-john-conversation-series.md]]

## 证据

- John 提到车坏了，经济压力大：[[raw:D11:1]]、[[raw:D11:3]]
- John 有工作、和同事 Rob 一起参加瑜伽课：[[raw:D7:16]]、[[raw:D10:1]]
- John 完成大学学位：[[raw:D9:2]]、[[raw:D9:4]]
- John 和家人去公路旅行、去国家公园：[[raw:D11:5]]
- John 做 kickboxing 和 taekwondo：[[raw:D1:4]]、[[raw:D2:28]]
- John 组织社区 food drive：[[raw:D6:10]]、[[raw:D6:12]]

## 不确定

- 没有直接证据说明 John 的具体年收入、职业名称、是否有储蓄或房产。
- 无法确认 car trouble 产生的实际维修金额，因此无法定量评估该压力对他财务的影响程度。
```

### 28 Who gave Maria's family money when she was younger and her family was going through tough times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Her aunt
- 证据：D6:9, D5:8
- judge：1
- 理由：候选回答明确指出了Maria的aunt（姑姑/姨妈）在她小时候家庭困难时提供了帮助，与标准答案“Her aunt”一致，且引用了证据原文，正确回答了问题。
- 耗时：organize 58.06070675s / recall 8794ms / judge 2130ms

```markdown
## 回忆结果

Maria 的 aunt（姑姑/姨妈）在她小时候家里遇到经济困难时提供了帮助。Maria 在对话中亲口说：“When I was younger, we had some money problems and had to rely on outside help from out auntie.” 这也成为了后来 Maria 投身 homeless shelter 志愿服务的重要动机——她受 aunt 影响，理解帮助他人的重要性。

## 相关节点

- **facts/maria-profile.md** — Maria 人物档案

## 证据

- [[raw:D6:9]] — Maria 说小时候家里有经济困难，不得不依靠 aunt 的外部帮助
- [[raw:D5:8]] — 受 aunt 影响，成为志愿服务动机

## 不确定

无。证据清晰直接。
```

### 29 When did Maria meet Jean?

- 样本：conv-41
- 类型：temporal
- 标准答案：February 24, 2023
- 证据：D7:1
- judge：1
- 理由：候选回答正确指出了Maria与Jean见面的日期为2023年2月24日，与标准答案一致，且基于证据中的'yesterday'推理合理。
- 耗时：organize 58.06070675s / recall 9524ms / judge 2807ms

```markdown
## 回忆结果

Maria met Jean at the homeless shelter on **February 24, 2023** — the day before Session 7 (February 25, 2023). Maria said "While volunteering yesterday, I met this amazing woman, Jean."

## 相关节点

- `memory/episodes/maria-john-conversation-series.md` (Session 7, 2023-02-25)
- `memory/facts/maria-profile.md`

## 证据

- Maria 在 Session 7（2023 年 2 月 25 日晚 8:55）中说："While volunteering yesterday, I met this amazing woman, Jean" [[raw:D7:5]]
- 同一 session 补充了 Jean 的背景：离婚、失业、流浪但仍乐观 [[raw:D7:7]]

## 不确定

无。原始证据明确给出了 meeting 的时间参照——"yesterday" 相对于 2023-02-25，因此 meeting 日期为 2023-02-24。
```

### 30 What test has John taken multiple times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：The military aptitude test
- 证据：D8:18, D3:11
- judge：1
- 理由：候选回答明确指出了John多次参加的测试是military aptitude test，与标准答案一致。
- 耗时：organize 58.06070675s / recall 11376ms / judge 2226ms

```markdown
## 回忆结果

John 先后两次参加 **military aptitude test**（军事能力测试）。第一次在 2023 年 1 月初（或之前）失败，第二次在 2023 年 3 月初（3 月 6 日那周）重考，成绩很好，并开始考虑 serving country。

## 相关节点

- `memory/facts/john-profile.md`
- `memory/episodes/maria-john-conversation-series.md`

## 证据

- [[raw:D3:11]] — John 在 2023 年 1 月 1 日的对话中透露自己 failed the military aptitude test，感到压力。
- [[raw:D8:18]] — John 在 2023 年 3 月 6 日的对话中说上周 retook the aptitude test，成绩很好，考虑 serving my country。

## 不确定

无。原始证据清晰，两次参加且第一次失败、第二次成功的结论已充分核验。
```