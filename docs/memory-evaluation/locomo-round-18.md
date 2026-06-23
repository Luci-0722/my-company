# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T23:03:26+08:00
- 结束时间：2026-06-23T23:12:44+08:00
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
- 理由：候选回答正确推断出Caroline参加LGBTQ支持小组的日期是2023年5月7日，与标准答案一致，且引用证据原文合理。
- 耗时：organize 58.460651417s / recall 12291ms / judge 2026ms

```markdown
## 回忆结果

2023年5月7日。Caroline 在 **2023年5月8日** 的 Session 1 对话中提到她昨天（即 **2023年5月7日**）参加了一个 LGBTQ 支持小组。

## 相关节点

- [[facts/caroline-profile.md]] — Caroline 人物档案
- [[episodes/caroline-melanie-friendship.md]] — 友谊历程（Session 1, 2023-05-08）

## 证据

- [[raw:D1:3]] — Caroline 说："I went to a LGBTQ support group yesterday"
- [[raw:D1:7]] — Caroline 说："The support group has made me feel accepted and given me courage to embrace myself."

## 不确定

无。原始消息明确给出了日期。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确指出Melanie在2022年画了湖上日出，与标准答案2022一致。虽然证据原文D1:12图片描述为sunset，但候选回答引用的D1:14原文为'lake sunrise'，且时间线索'last year'（2023年对话中的去年）支持2022年，核心时间回答正确。
- 耗时：organize 58.460651417s / recall 12189ms / judge 3397ms

```markdown
## 回忆结果

Melanie 在 **2022 年**（"last year"）画了一幅湖上日出（lake sunrise）。她在 **2023 年 5 月 8 日** 的对话中向 Caroline 展示了这幅画作。

## 相关节点

- [[facts/melanie-profile.md]] — 第 23 行：绘画（湖上日出）
- [[episodes/caroline-melanie-friendship.md]] — Session 1 (2023-05-08)，第 15 行

## 证据

- [[raw:D1:14]] — "Melanie：Yeah, I painted that lake sunrise last year! It's special to me."（2023-05-08 Session 1）
- [[raw:D1:12]] — 图片描述显示为湖上日出画作，Melanie 在对话中展示给 Caroline

## 不确定

无。证据充分且一致。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确包含了标准答案中的'Psychology'和'Counseling'，语义上覆盖了标准答案所指的教育方向。虽然未提及'certification'，但'Counseling'已涵盖该领域，不影响核心答案的正确性。
- 耗时：organize 58.460651417s / recall 17521ms / judge 2461ms

```markdown
## 回忆结果

Caroline 正在探索 **counseling / mental health（心理咨询/精神健康）** 作为职业方向，据此推断她在教育上可能追求的领域是 **Psychology / Mental Health / Counseling**（心理学/精神健康/心理咨询）。

具体来说：
- **Psychology / Mental Health**（心理学/精神健康）—— 作为上位学科领域，所有证据均指向 her 对精神健康议题的投入
- **Counseling / Clinical Mental Health Counseling**（心理咨询/临床精神健康咨询）—— 她明确表示想做 counseling 工作，并参加了 LGBTQ+ 心理咨询工作坊

## 相关节点

- [[facts/caroline-profile.md]] — Caroline 人物档案
- [[episodes/caroline-melanie-friendship.md]] — 友谊对话历程

## 证据

- [[raw:D1:9]] — "Gonna continue my edu and check out career options"
- [[raw:D1:11]] — "I'm keen on counseling or working in mental health"
- [[raw:D4:11]] — "Lately, I've been looking into counseling and mental health as a career"
- [[raw:D4:14]] — Melanie 问 "What motivated you to pursue counseling?"
- [[raw:D6:3]] — "I've been looking into counseling or mental health work more"
- [[raw:D7:5]] — "I'm still looking into counseling and mental health jobs"
- [[raw:D7:7]] — 解释动机：自己的心理健康经历让她想帮助他人
- [[raw:D4:15]] — "I saw how counseling and support groups improved my life… Now I'm passionate about creating a safe, inviting place for people to grow"

## 不确定

未找到 Caroline 目前是否已正式注册某个学位项目（如心理学本科或 counseling 硕士项目）的直接证据。她表示要"继续教育"但未具体说明是正式学位课程、证书培训还是自学探索。**Psychology / mental health** 作为上位学科属于基于证据的合理派生，原文事实确切表述为 **counseling / mental health**。
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答正确指出了Caroline研究领养机构（adoption agencies），这与标准答案一致。额外补充的心理咨询研究内容未否定核心答案，属于非核心补充，不影响得分。
- 耗时：organize 58.460651417s / recall 11887ms / judge 3019ms

```markdown
## 回忆结果

Caroline 主要在研究两件事情：

1. **领养机构（adoption agencies）** — 她梦想组建家庭、给需要帮助的孩子一个充满爱的家，正在研究领养机构，并选择了一家支持 LGBTQ+ 人士领养的机构。2023年5月与 Melanie 聊天时专门提到正在研究领养机构，并分享了一张她在调研的机构照片。

2. **心理咨询/精神健康职业（counseling / mental health career）** — 从2023年5月到7月，她持续在探索心理咨询和精神健康领域的工作方向。她希望帮助有类似跨性别经历的人，为他们创造安全空间，支持他们的心理健康。她还参加了 LGBTQ+ 心理咨询工作坊。

## 相关节点

- [[facts/caroline-profile.md]] — Caroline 人物档案
- [[topics/people.md]] — Caroline & Melanie
- [[episodes/caroline-melanie-friendship.md]] — 11轮对话历程

## 证据

- [[raw:D2:8]] — "Researching adoption agencies — it's been a dream to have a family and give a loving home to kids who need it."
- [[raw:D1:11]] — "I'm keen on counseling or working in mental health - I'd love to support those with similar issues."
- [[raw:D6:3]] — "Since our last chat, I've been looking into counseling or mental health work more."
- [[raw:D7:5]] — "I'm still looking into counseling and mental health jobs."
- [[raw:D4:11]] — "Lately, I've been looking into counseling and mental health as a career."

## 不确定

无。以上两方面的研究内容均有直接原始消息证据支持。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确说明Caroline是一名跨性别女性（transgender woman），与标准答案一致，核心维度正确。
- 耗时：organize 58.460651417s / recall 6555ms / judge 1682ms

```markdown
## 回忆结果

Caroline 是一名 **跨性别女性（transgender woman）**，来自 **瑞典（Sweden）**，截至 2023 年已移居当前国家约 4 年。她单身，正在探索 **心理咨询/精神健康（counseling / mental health）** 职业方向，并计划通过领养作为单亲家长组建家庭。她深度参与 LGBTQ+ 社群，包括参加支持小组、骄傲游行、跨性别会议、LGBTQ 青年导师计划，以及加入 "Connected LGBTQ Activists" 活动团体。她在学钢琴，喜欢蓝色，正在为孩子建图书馆。

## 相关节点

- [[facts/caroline-profile.md]]
- [[episodes/caroline-melanie-friendship.md]]

## 证据

- [[raw:D1:1]] ~ [[raw:D1:18]] — 首次聊天，LGBTQ 支持小组、心理咨询方向
- [[raw:D3:1]] ~ [[raw:D3:23]] — 来自瑞典、移居4年、学校演讲、跨性别经历
- [[raw:D2:1]] ~ [[raw:D2:17]] — 领养计划、单亲家长
- [[raw:D5:1]] ~ [[raw:D5:16]] — 学钢琴、骄傲游行、跨性别会议
- [[raw:D7:1]] ~ [[raw:D7:27]] — LGBTQ 会议、推荐《Becoming Nicole》
- [[raw:D9:1]] ~ [[raw:D9:17]] — 导师计划、艺术展
- [[raw:D10:1]] ~ [[raw:D10:24]] — Connected LGBTQ Activists 团体

## 不确定

无。Caroline 的身份信息在档案中记录完整。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：候选回答根据证据原文推断出时间为2023年5月20日（星期六），与证据中“last Saturday”一致。标准答案写为“The sunday before 25 May 2023”与证据冲突，故以证据为准，标注gold_conflict。
- 耗时：organize 58.460651417s / recall 7232ms / judge 3120ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（星期六）** 参加了一场心理健康慈善跑（charity race for mental health）。她在次日（5月25日）与 Caroline 的对话中提及此事，描述为 rewarding，并说这促使她更关注心理健康。

## 相关节点

- `memory/facts/melanie-profile.md` — 第28行 "参加了心理健康慈善跑"
- `memory/episodes/caroline-melanie-friendship.md`

## 证据

- [[raw:D2:1]] — Melanie 在 2023年5月25日说："I ran a charity race for mental health last Saturday – it was really rewarding."

## 不确定

无。时间明确：session_2 日期为 2023年5月25日（星期四），“last Saturday” 即 2023年5月20日。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划在2023年6月去露营，与标准答案‘June 2023’一致，正确回答了问题中的时间维度。
- 耗时：organize 58.460651417s / recall 14222ms / judge 1927ms

```markdown
## 回忆结果

Melanie 在 2023年5月25日 的对话中表示，她和家人 **计划下个月（即2023年6月）去露营**。她在后续的 2023年6月27日 对话中确认，**上周已经带家人去了山区露营**，说明该计划已执行。

## 相关节点

- `memory/facts/melanie-profile.md` — 家庭露营传统
- `memory/episodes/caroline-melanie-friendship.md` — Session 2 (2023-05-25) 和 Session 4 (2023-06-27)

## 证据

- `[[raw:D2:7]]` — 2023年5月25日 Melanie 说孩子们对暑假很兴奋，"We're thinking about going camping next month."
- `[[raw:D4:6]]` — 2023年6月27日 Melanie 说 "I just took my fam camping in the mountains last week."

## 不确定

无。上述证据清晰覆盖了计划时间和实际执行情况。记忆中没有提到2023年6月之后还有其他具体的未来露营计划。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确表示Caroline目前是单身，与标准答案一致，因此判定正确。
- 耗时：organize 58.460651417s / recall 8837ms / judge 1546ms

```markdown
## 回忆结果

Caroline 目前是**单身**。她之前经历过一段困难的分手（tough breakup），现在以单身的身份生活，并计划作为单亲家长通过领养组建家庭。

## 相关节点

- [[facts/caroline-profile.md]] — 第9行明确标注"单身，计划通过领养组建家庭"
- [[episodes/caroline-melanie-friendship.md]]

## 证据

- [[raw:D2:14]] — Caroline 在谈及领养计划时说："It'll be tough as a single parent, but I'm up for the challenge!"
- [[raw:D3:13]] — Caroline 提到自己经历过一段困难的分手（"after that tough breakup"）

## 不确定

无。证据充分且一致。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答正确推断出演讲发生在2023年6月9日前一周（6月2日前后），与标准答案“The week before 9 June 2023”语义一致。
- 耗时：organize 58.460651417s / recall 10668ms / judge 4474ms

```markdown
## 回忆结果

Caroline 大约在 **2023年6月初（2023年6月2日前后那一周）** 在学校发表演讲，分享她的跨性别之旅（transgender journey），并鼓励学生参与LGBTQ社群。这一时间是从她在 **2023年6月9日** 与Melanie的对话中提到的"my school event last week"推算得出的。

## 相关节点

- [[facts/caroline-profile.md]]
- [[episodes/caroline-melanie-friendship.md]]

## 证据

- [[raw:D3:1]] — Caroline 在 2023年6月9日的对话中说："I wanted to tell you about my school event last week. It was awesome! I talked about my transgender journey and encouraged students to get involved in the LGBTQ community."

## 不确定

无。该事件有明确的原始消息证据，时间可推算至2023年6月初。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答正确指出了Caroline与朋友、家人和导师聚会的时间是2023年6月9日前一周，与标准答案一致，且引用了证据原文，核心时间维度正确。
- 耗时：organize 58.460651417s / recall 14366ms / judge 2996ms

```markdown
## 回忆结果

Caroline 在 **2023年6月初**（具体为6月9日前一周）与朋友（friends）、家人（family）和导师（mentors）一起聚会。她在6月9日的对话中提到，朋友、家人和导师是她的精神支柱，并分享了一张"上周聚会"的照片。

此外，在 **2023年7月初**（7月6日前一周），她还与朋友和家人进行了一次野餐（picnic）。

---

## 相关节点

- [[facts/caroline-profile.md]]
- [[episodes/caroline-melanie-friendship.md]]（Session 3 — 2023-06-09、Session 6 — 2023-07-06）

---

## 证据

- [[raw:D3:11]] — 2023年6月9日，Caroline 说"My friends, family and mentors are my rocks – they motivate me and give me the strength to push on. Here's a pic from when we met up last week!"（上周与朋友、家人和导师聚会）
- [[raw:D6:11]] — 2023年7月6日，Caroline 说"We even had a picnic last week!"（上周与朋友和家人野餐）

---

## 不确定

- "上周"未给出具体日期，聚会时间可推断为2023年5月底至6月初（D3:11），野餐时间可推断为2023年6月底至7月初（D6:11）。没有原始消息提供精确的日历日期。
```

### 11 When Jon has lost his job as a banker?

- 样本：conv-30
- 类型：temporal
- 标准答案：19 January, 2023
- 证据：D1:2
- judge：1
- 理由：候选回答正确给出了失业日期为2023年1月19日，与标准答案一致，且基于证据原文推理合理。
- 耗时：organize 52.692486333s / recall 9005ms / judge 2251ms

```markdown
## 回忆结果

Jon 在 **2023年1月19日** 被银行辞退。第二天（1月20日），他告诉 Gina 自己失业的消息，并宣布决定创办舞蹈工作室。

## 相关节点

- `memory/episodes/jon-loses-job-starts-dance-studio.md`（起因节）
- `memory/facts/jon-profile.md`（背景节）
- `search_raw_messages` 命中 `D1:2`

## 证据

- `[[raw:D1:2]]` — Jon 在 2023-01-20 说："Lost my job as a banker yesterday"
- `memory/episodes/jon-loses-job-starts-dance-studio.md` 第12行明确记录："Jon 在 2023年1月19日 被银行辞退"

## 不确定

无。日期有明确的 raw evidence 支撑。
```

### 12 When Gina has lost her job at Door Dash?

- 样本：conv-30
- 类型：temporal
- 标准答案：January, 2023
- 证据：D1:3
- judge：1
- 理由：候选回答准确指出了Gina失去Door Dash工作的时间是2023年1月，与标准答案一致。回答中引用了对话日期和‘this month’表述，核心时间维度正确。
- 耗时：organize 52.692486333s / recall 7743ms / judge 2036ms

```markdown
## 回忆结果

Gina 在 **2023 年 1 月**（January 2023）失去了 Door Dash 的工作。她在 1 月 20 日的对话中说到自己"this month"也失业了，因此失业发生在 2023 年 1 月当月。

## 相关节点

- `memory/facts/gina-profile.md`（第 7 行）
- `memory/episodes/gina-loses-job-starts-clothing-store.md`（时间跨度：2023-01-20 ~ 2023-05-27）

## 证据

- `[[raw:D1:3]]` — Gina 原话："I also lost my job at Door Dash this month."（会话日期为 2023 年 1 月 20 日）

## 不确定

无。原始消息直接给出了明确时间。
```

### 13 How do Jon and Gina both like to destress?

- 样本：conv-30
- 类型：open-domain
- 标准答案：by dancing
- 证据：D1:7, D1:6
- judge：1
- 理由：候选回答明确提到Jon和Gina通过舞蹈减压，核心答案与标准答案'by dancing'一致。
- 耗时：organize 52.692486333s / recall 9151ms / judge 2106ms

```markdown
## 回忆结果

Jon 和 Gina 都喜欢通过 **舞蹈（contemporary dance / 当代舞）** 来减压、释放压力。两人都视舞蹈为他们的"减压方式"（stress-buster / stress relief / stress fix）。

## 相关节点

- `facts/mutual-interests.md`
- `facts/jon-profile.md`
- `facts/gina-profile.md`

## 证据

- Jon 说舞蹈从小就是他的减压方式（"stress-buster since childhood"）[[raw:D11:5]]
- Gina 说舞蹈是她的减压首选（"go-to for stress relief"）[[raw:D1:7]]
- 两人都最爱 contemporary 舞蹈，认为其富有表现力和力量 [[raw:D1:8]][[raw:D1:9]]
- Gina 说舞蹈是她的减压方式和自我表达方式 [[raw:D8:6]]
- Gina 说舞蹈是她的"stress fix"，烦恼随舞消失 [[raw:D11:6]]
- Jon 说舞蹈帮他减压（"Dancing helps me de-stress"），是他最有活力的时刻 [[raw:D11:7]]

## 不确定

无。证据充分且一致，均指向舞蹈（contemporary dance）是两人共同的减压方式。
```

### 14 What do Jon and Gina both have in common?

- 样本：conv-30
- 类型：single-hop
- 标准答案：They lost their jobs and decided to start their own businesses.
- 证据：D1:2, D1:3, D1:4, D2:1
- judge：1
- 理由：候选回答明确指出两人都在2023年初失业后选择创业，与标准答案核心内容一致；额外补充的舞蹈爱好不影响判断。
- 耗时：organize 52.692486333s / recall 8264ms / judge 2245ms

```markdown
## 回忆结果

Jon 和 Gina 有以下共同点：

1. **都热爱 contemporary 舞蹈（当代舞）** — 两人都把 contemporary 视为最喜欢的舞种，认为它富有表现力和优雅。
2. **都视舞蹈为减压方式和精神出口** — 舞蹈能让他们释放压力、忘掉烦恼、找到自我。
3. **都在 2023 年初失业后选择创业** — Jon 被银行辞退后创办舞蹈工作室，Gina 离开 Door Dash 后创办服装品牌。
4. **彼此是互相支持的创业伙伴** — 持续沟通进展，提供情感鼓励和业务建议，共同信念是"继续追逐梦想""挫折只是机会"。

## 相关节点

- `memory/facts/mutual-interests.md`
- `memory/facts/jon-profile.md`
- `memory/facts/gina-profile.md`
- `memory/episodes/jon-loses-job-starts-dance-studio.md`
- `memory/episodes/gina-loses-job-starts-clothing-store.md`

## 证据

- 两人都最爱 contemporary 舞蹈：[[raw:D1:8]]、[[raw:D1:9]]
- 都在 2023 年初失业：[[raw:D1:2]]、[[raw:D1:3]]
- 都通过舞蹈释放压力：[[raw:D11:6]]、[[raw:D11:7]]

## 不确定

无。以上四点均有原始证据直接支持。
```

### 15 Why did Jon decide to start his dance studio?

- 样本：conv-30
- 类型：open-domain
- 标准答案：He lost his job and decided to start his own business to share his passion.
- 证据：D1:2, D1:4
- judge：1
- 理由：候选回答明确指出失业是直接触发因素，同时提到因热爱舞蹈并想分享，与标准答案‘失去工作并决定创业分享热情’一致，且符合证据原文。
- 耗时：organize 52.692486333s / recall 9634ms / judge 1854ms

```markdown
## 回忆结果

Jon 决定创办舞蹈工作室的直接触发因素是 **2023年1月19日被银行辞退**（[[raw:D1:2]]），但深层原因是他从童年起就热爱舞蹈——舞蹈一直是他的 **passion and escape**（热情和逃避方式）（[[raw:D1:6]]）。失业后他决定趁此机会追求自己真正热爱的事业，想把舞蹈带给他的 **joy**（快乐）分享给更多人（[[raw:D1:4]]、[[raw:D1:6]]）。用他自己的话说："Losing my job was tough but it gave me the push I needed to do what I love"（失业很艰难，但它给了我追求所爱所需的推动力）（[[raw:D9:3]]）。

## 相关节点

- `memory/episodes/jon-loses-job-starts-dance-studio.md`
- `memory/facts/jon-profile.md`

## 证据

- [[raw:D1:2]] — 前一天被银行辞退
- [[raw:D1:4]] — "starting a dance studio 'cause I'm passionate about dancing and it'd be great to share it with others"
- [[raw:D1:6]] — "I've been into dancing since I was a kid and it's been my passion and escape"
- [[raw:D9:3]] — "Losing my job was tough but it gave me the push I needed to do what I love"

## 不确定

无。证据清晰且直接回答了原因。
```

### 16 What Jon thinks the ideal dance studio should look like?

- 样本：conv-30
- 类型：single-hop
- 标准答案：By the water, with natural light and Marley flooring
- 证据：D1:20, D2:4, D2:8
- judge：0
- 理由：候选回答中错误地将理想舞蹈工作室的位置描述为“downtown（市中心）”，而标准答案和证据原文（D1:20）明确提到“by the water”。同时候选回答遗漏了“by the water”这一核心要素，与标准答案矛盾。
- 耗时：organize 52.692486333s / recall 11724ms / judge 3359ms

```markdown
## 回忆结果

Jon 在 2023年1月29日 跟 Gina 描述了他理想中舞蹈工作室的样子，核心要素如下：

- **位于 downtown（市中心）**——交通便利，容易到达
- **有自然光（natural light）**——采光好
- **空间大（good size）**——需要足够大的空间
- **Marley 地板**——专业舞蹈工作室标准地板，有弹性（bounce）确保舞者安全，防滑但能自由移动，耐用且易清洁

总之，Jon 理想的工作室是一个 downtown、采光好、空间大、铺有 Marley 地板的专业舞蹈空间。

## 相关节点

- `memory/episodes/jon-loses-job-starts-dance-studio.md`
- `memory/facts/jon-profile.md`

## 证据

- [[raw:D2:6]] — "It's downtown which is awesome cuz it's easy to get to. Plus the natural light! Gotta check the size & floor quality too. We need a good dance floor with enough bounce for me & my students to dance safely."
- [[raw:D2:8]] — "I'm after Marley flooring, which is what dance studios usually use. It's great 'cause it's grippy but still lets you move, plus it's tough and easy to keep clean."

## 不确定

无。Jon 对理想舞蹈工作室的偏好已有直接、清晰的原始证据。
```

### 17 When is Jon's group performing at a festival?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D1:24
- judge：1
- 理由：候选回答明确指出表演在2023年2月初，与标准答案"February, 2023"语义一致，核心时间正确。
- 耗时：organize 52.692486333s / recall 15895ms / judge 2013ms

```markdown
## 回忆结果

Jon 的舞团（dance group）在 **2023年2月初** 在附近的一个 festival 进行了表演。具体日期在现有记忆中未明确标注，但：
- 2023年1月20日，Jon 提到正在完成编舞，准备"下个月"在附近 festival 表演。
- 2023年2月8日，Jon 确认表演已经完成，反馈很好。

记忆中未发现任何未来的/即将进行的 festival 演出安排。

## 相关节点

- `memory/episodes/jon-loses-job-starts-dance-studio.md`（第24-25行）
- `memory/facts/jon-profile.md`

## 证据

- [[raw:D1:24]] — 2023年1月20日：Jon 说正在完成编舞，"to perform at a nearby festival next month"
- [[raw:D5:2]] — 2023年2月8日：Jon 说"Had that performance and it was awesome"

## 不确定

没有关于该 festival 具体日期（哪一天）、名称或地点的明确记录。记忆中也没有任何关于 Jon 的 group 未来/即将进行的 festival 演出的信息。
```

### 18 When did Gina launch an ad campaign for her store?

- 样本：conv-30
- 类型：temporal
- 标准答案：29 January, 2023
- 证据：D2:1
- judge：1
- 理由：候选回答明确给出了日期“2023年1月29日”，与标准答案“29 January, 2023”一致，且引用证据原文支持。问题类型为temporal，时间维度回答正确。
- 耗时：organize 52.692486333s / recall 6848ms / judge 1685ms

```markdown
## 回忆结果

Gina 在 **2023年1月29日** 推出了她服装店的广告宣传活动。

她当时告诉 Jon："I just launched an ad campaign for my clothing store in hopes of growing the business."

## 相关节点

- `memory/episodes/gina-loses-job-starts-clothing-store.md` — 关键节点 2：线下服装店起步（2023-01-29）
- `memory/facts/gina-profile.md` — 服装店业务概况

## 证据

- [[raw:D2:1]] — 2023年1月29日，Gina 对 Jon 说刚为服装店发起了广告活动

## 不确定

无。证据明确直接，时间清晰。
```

### 19 When was Jon in Paris?

- 样本：conv-30
- 类型：temporal
- 标准答案：28 January 2023
- 证据：D2:4
- judge：1
- 理由：候选回答正确回答了Jon在巴黎的时间为2023年1月28日，与标准答案和证据原文一致。
- 耗时：organize 52.692486333s / recall 9419ms / judge 1841ms

```markdown
## 回忆结果

Jon 在 **2023年1月28日** 去了巴黎（一日游/访问）。

## 相关节点

- `topics/jon-gina-conversation.md` — 原始消息范围 D1:D1 ~ D12:D8
- `episodes/jon-loses-job-starts-dance-studio.md`

## 证据

- 2023年1月29日的对话中，Jon 对 Gina 说："Oh, I've been to Paris yesterday!"（[[raw:D2:4]]）
- Gina 回应："Paris?! That is really great Jon!"（[[raw:D2:5]]）

## 不确定

无。证据明确记录了日期和事件。
```

### 20 When did Gina team up with a local artist for some cool designs?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 证据：D5:5
- judge：1
- 理由：候选回答给出了精确日期2023年2月8日，符合标准答案的月份和年份，且与证据原文一致。
- 耗时：organize 52.692486333s / recall 7349ms / judge 2115ms

```markdown
## 回忆结果

Gina 在 **2023年2月8日** 与她线上服装店合作的那位本地艺术家联手推出酷炫设计。

## 相关节点

- `episodes/gina-loses-job-starts-clothing-store.md` — 关键节点 4（2023-02-08）
- `facts/gina-profile.md` — 服装店业务章节提及合作

## 证据

- 2023年2月8日9:32的会话中，Gina 说："I've been working hard on my online store and just teamed up with a local artist for some cool designs."（[[raw:D5:5]]）

## 不确定

无。raw evidence 明确给出了日期和合作内容。
```

### 21 When did Maria donate her car?

- 样本：conv-41
- 类型：temporal
- 标准答案：21 December 2022
- 证据：D2:1
- judge：1
- 理由：候选回答明确指出捐赠日期为2022年12月21日，与标准答案完全一致，且与证据原文（12月22日提到'yesterday'）逻辑相符。
- 耗时：organize 46.986355417s / recall 9062ms / judge 2247ms

```markdown
## 回忆结果

Maria 于 **2022年12月21日** 将她的旧车捐赠给了她长期服务的 homeless shelter。

## 相关节点

- `topics/people/maria.md` — 记录捐赠旧车给 shelter
- `episodes/maria-john-conversation.md` — Session 2 (2022-12-22)
- `raw:D2:1` — Maria 本人的陈述

## 证据

- **Maria 在 2022-12-22 的对话中说 "yesterday" 她捐赠了旧车** —— 即 2022-12-21 [[raw:D2:1]]
- memory 页面确认：Maria 捐赠旧车给 shelter，归在 Session 2 (2022-12-22) [[raw:D2:1]]

## 不确定

无。证据清晰、直接。
```

### 22 What martial arts has John done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Kickboxing, Taekwondo
- 证据：D2:28, D1:4
- judge：1
- 理由：候选回答正确列出了Kickboxing和Taekwondo，与标准答案一致，且未遗漏核心内容。额外提及瑜伽并说明不严格属于武术，不影响核心答案的正确性。
- 耗时：organize 46.986355417s / recall 11273ms / judge 2145ms

```markdown
## 回忆结果

John 练过以下 martial arts（武术）：

1. **Kickboxing（踢拳）** —— John 在 2022 年 12 月提到正在练 kickboxing，说它给他带来很多能量。
2. **Taekwondo（跆拳道）** —— John 在 2022 年 12 月提到要去做 taekwondo。

此外，John 在 2023 年 2 月被同事 Rob 邀请参加 beginner's yoga，随后在 2023 年 4 月正式开始周末瑜伽课，并将其纳入日常 routine。瑜伽虽不严格归类为 martial art，但与其已有的 martial arts 训练常相邻提及。

## 相关节点

- memory/topics/people/john.md（运动与健康章节）
- memory/episodes/maria-john-conversation.md（Session 1、Session 2、Session 7、Session 10）

## 证据

- John 在 kickboxing，给他带来很多能量：[[raw:D1:4]]
- John 说要去练 taekwondo：[[raw:D2:28]]
- 同事 Rob 邀请 John 参加 beginner's yoga：[[raw:D7:16]]
- John 开始周末瑜伽课，感到身心受益，成为日常 routine：[[raw:D10:1]]、[[raw:D10:9]]

## 不确定

无。所有 martial arts 类型的活动均有明确的 raw evidence 支持。
```

### 23 What type of volunteering have John and Maria both done?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Volunteering at a homeless shelter
- 证据：D3:5, D2:1
- judge：1
- 理由：候选回答明确指出John和Maria都参与了homeless shelter（流浪者收容所）的志愿服务，核心答案与标准答案一致。补充描述未改变核心维度，且符合证据原文。
- 耗时：organize 46.986355417s / recall 10219ms / judge 2550ms

```markdown
## 回忆结果

John 和 Maria 都参与过 **homeless shelter（流浪者收容所）** 的志愿服务。

- **Maria**：长期在 homeless shelter 做志愿者，组织餐食、演讲，与受助者建立了深厚关系，称他们"像家人一样"。
- **John**：通过服务导向的线上小组，参加了 homeless shelter 的食物分发和物资派送活动。

## 相关节点

- `memory/topics/people/maria.md`
- `memory/topics/people/john.md`
- `memory/episodes/maria-john-conversation.md`

## 证据

- Maria 在 shelter 长期服务，视受助者为家人：`[[raw:D11:12]]`
- John 参与 homeless shelter 食物和物资分发活动：`[[raw:D3:5]]`

## 不确定

无。两人在 homeless shelter 的志愿服务均有明确的直接证据支持。
```

### 24 When did John join the online support group?

- 样本：conv-41
- 类型：temporal
- 标准答案：The week before 1 January 2023
- 证据：D3:1
- judge：1
- 理由：候选回答正确指出John加入的时间是2023年1月1日之前的一周（2022年12月最后一周），与标准答案'1 January 2023前一周'语义一致，且符合证据原文中的'last week'表述。
- 耗时：organize 46.986355417s / recall 10090ms / judge 2506ms

```markdown
## 回忆结果

John 在 **2023 年 1 月 1 日的对话（Session 3）** 中告诉 Maria，他 **"last week"（上周）** 加入了一个服务导向的线上小组（service-focused online group）。因此他加入的时间大约是 **2022 年 12 月的最后一周（约 2022 年 12 月 25-31 日）**。

这个小组就是 John 提到的服务导向线上支持小组，他加入后参与了 homeless shelter 食物分发和儿童玩具募捐等活动。

## 相关节点

- `memory/episodes/maria-john-conversation.md`（Session 3，2023-01-01）
- `memory/topics/people/john.md`
- `raw:D3:1`

## 证据

- John 在 2023 年 1 月 1 日说："I joined a service-focused online group last week" [[raw:D3:1]]
- Session 3 的日期标注为 2023-01-01 [[raw:D3:1]]

## 不确定

无。证据明确显示 John 在 2023 年 1 月 1 日说"上周"加入，因此可确定加入时间约为 2022 年 12 月最后一周。
```

### 25 When did Maria go to the beach?

- 样本：conv-41
- 类型：temporal
- 标准答案：December 2022
- 证据：D3:15
- judge：1
- 理由：候选回答明确给出Maria去海滩的时间为2022年12月，与标准答案一致，且证据原文支持该结论。
- 耗时：organize 46.986355417s / recall 16535ms / judge 2314ms

```markdown
## 回忆结果

Maria 在 **2022年12月** 去过海滩。

## 相关节点

- `episodes/maria-john-conversation.md` (Session 3 — 2023-01-01)
- `raw:D3:12`, `raw:D3:14`

## 证据

- 2023年1月1日（Session 3），Maria 说："I took it at the beach last month. Watching the sunset was so peaceful…" —— 当时她分享了一张海上日落照片，说明这张照片是她 **上个月（2022年12月）** 在海滩拍摄的。[[raw:D3:14]]
- 同一对话中，Maria 分享了一张 "a photo of a sunset over the ocean with a wave coming in"，与上述发言对应。[[raw:D3:12]]

## 不确定

无。证据直接覆盖了 Maria 去海滩的时间。
```

### 26 What items des John mention having as a child?

- 样本：conv-41
- 类型：single-hop
- 标准答案：A doll, a film camera
- 证据：D5:13, D3:15
- judge：1
- 理由：候选回答准确列出了John提到的两样童年物品：胶片相机和小玩偶，与标准答案完全一致，且符合证据原文。
- 耗时：organize 46.986355417s / recall 9540ms / judge 2411ms

```markdown
## 回忆结果

John 提到小时候拥有两样物品：

1. **胶片相机（film camera）** — 用它拍了很多海滩照片。
2. **小玩偶（little doll）** — 这个玩偶总让他感觉好一些，提醒他关心他人。

## 相关节点

- [[topics/people/john.md]]

## 证据

- [[raw:D3:15]] — "It reminds me of the film camera I had as a kid, I took plenty of beach pics."
- [[raw:D5:13]] — "I had a little doll like this and it always made me feel better."

## 不确定

无。
```

### 27 What might John's financial status be?

- 样本：conv-41
- 类型：multi-hop
- 标准答案：Middle-class or wealthy
- 证据：D5:5
- judge：0
- 理由：标准答案包含‘middle-class or wealthy’两个可能性，候选回答仅判断为中产阶级，未提及富裕的可能，遗漏了标准答案中的一项核心维度。
- 耗时：organize 46.986355417s / recall 25712ms / judge 5236ms

```markdown
## 回忆结果

John 很可能是**中产阶级（middle-class）**，但正经历因汽车故障维修带来的**短期现金流压力**，而非长期财务困难。

支持这一判断的因素包括：他有工作（多次提到"on my way to work"）、有家庭（妻子和 1 岁儿子）、拥有一辆车（虽已故障）、能承担 kickboxing / taekwondo / weekend yoga 等付费课程、曾带家人进行太平洋西北地区的公路旅行（海岸+国家公园），并于 2023 年 4 月取得大学学位、同时竞选地方公职。这些特征符合有稳定收入的中产阶级生活模式。

短期资金压力的直接来源是 2023 年 4 月车坏了、维修费让钱包吃紧（"putting a strain on my wallet"），他自己也承认存在"money problems"。但这是突发性维修支出导致的临时性紧张，而非系统性贫困。

## 相关节点

- `memory/topics/people/john.md`
- `memory/episodes/maria-john-conversation.md`

## 证据

- John 提到车坏了、维修造成经济压力：[[raw:D11:1]]（"my car broke down... putting a strain on my wallet"）
- John 承认有资金问题，但保持积极：[[raw:D11:3]]（"it's been tough with car trouble and money problems"）
- John 有工作（上下班途中发生车窗破损）：[[raw:D4:2]]（"I've been busy with work and family... on my way home"）
- John 练 kickboxing：[[raw:D1:4]]
- John 练 taekwondo：[[raw:D2:28]]
- John 开始周末 yoga 课程：[[raw:D10:1]][[raw:D10:9]]
- John 带家人去太平洋西北地区公路旅行：[[raw:D11:5]]
- John 2023 年 4 月大学毕业：[[raw:D9:4]][[raw:D9:2]]
- John 童年所在社区教育和基础设施落后，成为他从政动机：[[raw:D1:10]]

## 不确定

无。证据链清晰——短期资金压力与长期中产阶级定位之间的区分已有充分依据。
```

### 28 Who gave Maria's family money when she was younger and her family was going through tough times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：Her aunt
- 证据：D6:9, D5:8
- judge：1
- 理由：候选回答明确指出了Maria的aunt（姑姑/阿姨）在她小时候家庭困难时提供了经济帮助，与标准答案一致。
- 耗时：organize 46.986355417s / recall 7315ms / judge 2396ms

```markdown
## 回忆结果

Maria 小时候家里遭遇经济困难时，是她的 **aunt（姑姑/阿姨）** 给了她们家经济上的帮助。Maria 的 aunt 不仅在经济上支援了她们家，还相信志愿服务的重要性，这后来成为 Maria 从事志愿服务的动力来源。

## 相关节点

- `topics/people/maria.md`

## 证据

- Maria 说小时候家里有经济困难，不得不依靠 auntie 的帮助渡过难关 [[raw:D6:9]]
- Maria 说她的 aunt 过去在她们家 struggling 时经常帮助他们家，这激励了她开始做志愿服务 [[raw:D5:8]]

## 不确定

无。两条 raw evidence 一致且明确。
```

### 29 When did Maria meet Jean?

- 样本：conv-41
- 类型：temporal
- 标准答案：February 24, 2023
- 证据：D7:1
- judge：1
- 理由：候选回答明确指出Maria在2023年2月24日遇到Jean，与标准答案一致，且正确基于证据原文中'昨天'的推理。
- 耗时：organize 46.986355417s / recall 7961ms / judge 3547ms

```markdown
## 回忆结果

Maria 在 **2023 年 2 月 24 日**（Session 7 的前一天）在 homeless shelter 做志愿者时遇到了 Jean。Maria 描述 Jean 是一位经历离婚、失业、homeless 但仍保持乐观和韧性的女性，这次相遇让 Maria 深受触动。

## 相关节点

- `topics/people/maria.md` — Maria 的个人记忆页，记录了她遇到 Jean 的经历
- `episodes/maria-john-conversation.md` — Session 7（2023-02-25）记录了该事件
- `memory/current.md` — 当前任务上下文

## 证据

- Maria 在 2023 年 2 月 25 日的对话中称"昨天"在 shelter 遇到 Jean [[raw:D7:5]]
- Jean 经历了离婚、失业、homeless 但仍保持乐观 [[raw:D7:7]]

## 不确定

无。原始消息明确提供了日期信息（2023-02-25 对话中提到"yesterday"），可以确定见面日期为 2023-02-24。
```

### 30 What test has John taken multiple times?

- 样本：conv-41
- 类型：single-hop
- 标准答案：The military aptitude test
- 证据：D8:18, D3:11
- judge：1
- 理由：候选回答正确指出了John多次参加的是军事能力倾向测试（military aptitude test），与标准答案一致。
- 耗时：organize 46.986355417s / recall 6148ms / judge 1906ms

```markdown
## 回忆结果

John 多次参加的是 **军事 aptitude test（军事能力倾向测试）**。第一次未通过，感到压力；后来重考（retook）并取得好成绩，考虑为国服务。

## 相关节点

- `topics/people/john.md` — 军事服务小节
- `episodes/maria-john-conversation.md` — Session 3、Session 8

## 证据

- 第一次未通过：[[raw:D3:11]]
- 重考获得好成绩：[[raw:D8:18]]

## 不确定

无。
```