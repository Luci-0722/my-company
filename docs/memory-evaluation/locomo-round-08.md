# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:35:39+08:00
- 结束时间：2026-06-23T21:39:58+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：10
- 总体准确率：9/10 90.00%
- multi-hop：1/1 100.00%
- single-hop：3/3 100.00%
- temporal：5/6 83.33%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确指出Caroline在2023年5月7日参加了LGBTQ+支持小组，与标准答案一致，且引用了证据原文中的对话（5月8日说昨天去了），正确回答了问题。
- 耗时：organize 1m14.711756541s / recall 10223ms / judge 2019ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日** 参加了 LGBTQ+ 支持小组。她在 2023 年 5 月 8 日与 Melanie 的对话中分享了这次经历，表示感到被接纳并获得做自己的勇气。

## 相关节点

- `memory/facts/caroline-lgbtq-advocacy.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`

## 证据

- [[raw:D1:3]]：Caroline 在 2023 年 5 月 8 日的对话中说："I went to a LGBTQ support group yesterday and it was so powerful."（昨天去了 LGBTQ 支持小组，非常震撼。）
- [[raw:D1:7]]："The support group has made me feel accepted and given me courage to embrace myself."（支持小组让我感到被接纳，给了我拥抱自己的勇气。）

## 不确定

无。事件时间和原始消息均明确可核验。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确给出绘画时间为2022年，与标准答案一致，且证据原文支持“last year”即2022年的解释。
- 耗时：organize 1m14.711756541s / recall 9801ms / judge 1885ms

```markdown
## 回忆结果

Melanie 在 **2023 年 5 月 8 日**（Session 1）与 Caroline 的对话中提到，她 **去年（即 2022 年）画了一幅湖上日出油画**（a lake sunrise oil painting），对她有特殊意义。

## 相关节点

- `topics/melanie.md`（兴趣爱好 → 绘画）
- `episodes/caroline-melanie-conversations-2023.md`（Session 1）

## 证据

- Melanie 说：*"Yeah, I painted that lake sunrise last year! It's special to me."* [[raw:D1:14]]
- Caroline 回应称赞画作，Melanie 的绘画爱好在这一会话中被分享。[[raw:D1:14]]–[[raw:D1:15]]

## 不确定

无。证据明确显示画作完成于对话所述 "last year"（2022 年），并于 2023-05-08 在对话中提及。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到了'Psychology / Mental Health Counseling'，并多次强调counseling和mental health，语义上包含了标准答案中的Psychology和counseling certification（咨询认证可视为咨询领域的一部分）。候选回答与证据原文一致，未发现明显冲突。
- 耗时：organize 1m14.711756541s / recall 26775ms / judge 8015ms

```markdown
## 回忆结果

Caroline 在教育上最可能追求的领域是 **Psychology / Mental Health Counseling（心理学/心理健康咨询）**，特别是面向 LGBTQ+ 群体、跨性别者的 affirmitive counseling。

从现有证据来看，她正处于主动探索阶段——反复表达对 "counseling" 和 "mental health" 职业方向的兴趣，并已采取实际行动（参加 LGBTQ+ 咨询研讨会、加入 LGBTQ+ 青少年导师计划），但尚未明确具体的学位项目或学校。合理推断她的教育路径会围绕以下方向：

- **Psychology / Mental Health Counseling** — 上位学科，是她所有职业表达的根基
- **Clinical Mental Health Counseling** — 符合她 "帮助有类似经历的人" 的具体目标
- **LGBTQ+ Affirmative Counseling / Therapy** — 她在研讨会中明确提到的方向（学习治疗跨性别者的方法）

## 相关节点

- `facts/caroline-counseling-goal.md`
- `topics/caroline.md`
- `episodes/caroline-melanie-conversations-2023.md`

## 证据

- `[[raw:D1:11]]` — "I'm keen on counseling or working in mental health — I'd love to support those with similar issues."
- `[[raw:D4:11]]` — "Lately, I've been looking into counseling and mental health as a career. I want to help people who have gone through the same things as me."
- `[[raw:D4:13]]` — "I'm thinking of working with trans people… Last Friday, I went to an LGBTQ+ counseling workshop… They talked about different therapeutic methods and how to best work with trans people."
- `[[raw:D5:3]]` — "I'm still thinking that counseling and mental health is the way to go. I'm super excited to give back."
- `[[raw:D6:3]]` — "I've been looking into counseling or mental health work more. I'm passionate about helping people and making a positive impact."
- `[[raw:D7:5]]` — "I'm still looking into counseling and mental health jobs. It's important to me that people have someone to talk to."
- `[[raw:D7:7]]` — "I struggled with mental health, and the support I got was really hel

...（已截断）
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答第一点明确提到'收养机构研究（adoption agencies）'，与标准答案'Adoption agencies'一致，语义上包含标准答案。
- 耗时：organize 1m14.711756541s / recall 15330ms / judge 2059ms

```markdown
## 回忆结果

Caroline 进行过以下研究：

1. **收养机构研究** — 2023-05-25，Caroline 开始研究收养机构（adoption agencies），并最终选择了一家支持 LGBTQ+ 群体的机构，计划作为单亲家长收养孩子。

2. **LGBTQ+ 心理咨询研讨会** — 2023-06-27，她参加了一场 LGBTQ+ 咨询研讨会（counseling workshop），学习了针对跨性别者的不同治疗方法（therapeutic methods），作为她探索心理咨询/心理健康职业方向的一部分。

## 相关节点

- [[facts/caroline-adoption-plan.md]]
- [[facts/caroline-counseling-goal.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]

## 证据

- 收养机构研究：[[raw:D2:8]]（"Researching adoption agencies…"），[[raw:D2:12]]（"I chose them 'cause they help LGBTQ+ folks with adoption."）
- 心理咨询研讨会：[[raw:D4:13]]（"…went to an LGBTQ+ counseling workshop and it was really enlightening. They talked about different therapeutic methods…"）

## 不确定

- Session 1 末尾（2023-05-08）Caroline 提到"go do some research"（[[raw:D1:17]]），但具体研究什么内容未明确说明，无法确认主题。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确提到‘Caroline 是一名跨性别女性（transgender woman）’，与标准答案一致，且证据原文支持该身份。
- 耗时：organize 1m14.711756541s / recall 11070ms / judge 2220ms

```markdown
## 回忆结果

Caroline 是一名 **跨性别女性**（transgender woman），来自瑞典，约 2019 年移居现居国，约 2020 年 6 月开始过渡。她的身份涵盖以下关键维度：

- **职业方向**：致力于 **counseling / mental health（心理咨询/心理健康）** 领域，特别为跨性别者提供支持
- **LGBTQ+ 倡导者**：在学校分享跨性别经历、参加骄傲游行、加入 LGBTQ+ 青少年导师计划、加入 "Connected LGBTQ Activists" 行动团体、筹备 LGBTQ+ 艺术展
- **收养计划**：计划通过收养成为单亲家长，为有需要的孩子建立家庭
- **个人特征**：最爱蓝色，学习钢琴，热爱阅读

## 相关节点

- `memory/topics/caroline.md`
- `memory/facts/caroline-counseling-goal.md`
- `memory/facts/caroline-lgbtq-advocacy.md`
- `memory/facts/caroline-adoption-plan.md`

## 证据

- 跨性别女性，已过渡三年 [[raw:D3:1]]
- 从瑞典移居现居国四年 [[raw:D3:13]]
- 职业方向为 counseling / mental health [[raw:D1:11]]，持续确认 [[raw:D6:3]], [[raw:D7:5]], [[raw:D7:7]]
- 参加 LGBTQ+ 咨询研讨会，专注于帮助跨性别者 [[raw:D4:13]]
- 骄傲游行后坚定咨询方向 [[raw:D5:3]]
- 加入 LGBTQ+ 青少年导师计划 [[raw:D9:2]]
- 加入 LGBTQ+ 行动团体 [[raw:D10:3]]
- 研究收养机构，计划收养 [[raw:D2:8]]，作为单亲家长收养 [[raw:D2:14]]
- 参加收养委员会会议，坚定决心 [[raw:D8:9]]

## 不确定

无。Caroline 的核心身份信息已在记忆中有明确的原始证据支撑。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：1
- 理由：标准答案（星期日）与证据原文（last Saturday，即5月20日星期六）冲突，候选回答正确引用证据原文中的星期六日期，因此符合证据，判score=1，并注明gold_conflict。
- 耗时：organize 1m14.711756541s / recall 14204ms / judge 4332ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（星期六）** 参加了一场心理健康慈善跑（charity race for mental health）。她在 2023-05-25 的 Session 2 对话中向 Caroline 提及此事，称这次跑步体验非常充实（"really rewarding"），并让她开始思考关注心理健康。

## 相关节点

- `topics/melanie.md`（第 19 行）
- `episodes/caroline-melanie-conversations-2023.md`（Session 2，第 19 行）

## 证据

- [[raw:D2:1]] — Melanie 在 2023-05-25 说 "I ran a charity race for mental health last Saturday"

## 不确定

无。证据直接给出了时间和事件描述。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie计划在2023年6月（下个月）去露营，与标准答案'June 2023'一致，且证据原文支持该结论。
- 耗时：organize 1m14.711756541s / recall 12195ms / judge 3042ms

```markdown
## 回忆结果

Melanie 在 2023 年 5 月 25 日的对话中表示，计划 **"下个月"（即 2023 年 6 月）** 带家人去露营。后续对话证实她确实在 6 月和 7 月完成了多次家庭露营（山区、海滩）。

## 相关节点

- [[topics/melanie.md]]
- [[episodes/caroline-melanie-conversations-2023.md]]

## 证据

- **最初计划**：2023-05-25，Melanie 说孩子们很期待暑假，他们 **打算下个月去露营** [[raw:D2:7]]
- **实际出行**：2023-06-27，她说 **上周带家人去山区露营** [[raw:D4:6]]
- **后续出行**：2023-07-06 分享海滩露营照片 [[raw:D6:16]]；2023-07-17 提及 **两周前** 又去露营 [[raw:D9:1]]

## 不确定

无。原始计划和实际出行时间均有明确证据。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确表示Caroline是单身，与标准答案'Single'一致，且引用了证据原文中关于'单亲家长'和'艰难分手'的内容，语义上正确回答了问题。
- 耗时：organize 1m14.711756541s / recall 14918ms / judge 1766ms

```markdown
## 回忆结果

Caroline 是单身（single）。她从瑞典移居到现居国后经历过一次艰难分手（tough breakup），此后没有提及处于任何恋爱关系中。她的收养计划也明确以单亲家长（single parent）身份进行，进一步佐证其当前为单身状态。

## 相关节点

- `memory/topics/caroline.md` — 提及"经历过一次艰难分手"
- `memory/facts/caroline-adoption-plan.md` — 计划作为单亲家长收养孩子

## 证据

- 她提到朋友们在"that tough breakup"后给了她重要支持 [[raw:D3:13]]
- 她表示作为单亲家长收养孩子有挑战但愿意面对 [[raw:D2:14]]

## 不确定

现有记忆记录了她在 2023 年 5 月至 8 月间为单身状态（经历过分手 + 单亲收养计划），但没有更近期（2023 年 8 月之后）的原始消息来确认她至今的感情状态是否发生变化。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答明确指出演讲发生在2023年6月初（约6月2日那一周），这与标准答案“the week before 9 June 2023”（即6月2日前后的一周）语义一致，且证据原文支持“last week”的时间关系。
- 耗时：organize 1m14.711756541s / recall 10491ms / judge 3712ms

```markdown
## 回忆结果

Caroline 在 2023 年 6 月初（约 6 月 2 日那一周）在一所学校发表演讲，分享她的跨性别经历，并鼓励学生参与 LGBTQ+ 社群。她于 2023 年 6 月 9 日向 Melanie 讲述了这次活动，称 "my school event last week"。

## 相关节点

- `facts/caroline-lgbtq-advocacy.md`（第 2 项活动轨迹）

## 证据

- [[raw:D3:1]] — Caroline 说："I wanted to tell you about my school event last week. I talked about my transgender journey and encouraged students to get involved in the LGBTQ community."
- [[raw:D3:3]] — Caroline 补充说分享了自己的历程、挣扎和成长，观众反响良好，激发了大家成为更好的盟友。

## 不确定

无。原始消息和记忆页中的条目一致，日期明确。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：0
- 理由：候选回答给出的时间（2023年6月底）与标准答案（2023年6月9日前一周）冲突，且错误地认为没有与导师会面的记录，而证据原文表明所有人在同一周内见面。候选回答未正确回答问题。
- 耗时：organize 1m14.711756541s / recall 25626ms / judge 4330ms

```markdown
## 回忆结果

Caroline 和朋友们及家人在 **2023 年 6 月底（约 6 月最后一周/7 月 6 日前一周）** 在公园野餐聚会。证据出自 2023-07-06 的会话，Caroline 提到 "We even had a picnic last week!" 并附上了一张一群女性坐在公园毯子上的照片。

关于 **mentors（导师）**：现有记忆中未发现 Caroline 与自己的导师会面的记录。她提及的 guidance 来自支持网络（friends & family），而非单独的 mentor 关系。她本人在 2023 年 7 月中旬加入了 LGBTQ+ 青少年导师计划（作为 mentor），但没有与她自己的 mentor 见面的记录。

## 相关节点

- `episodes/caroline-melanie-conversations-2023.md`（Session 6 — 2023-07-06）
- `topics/caroline.md`

## 证据

- `[[raw:D6:11]]` — Caroline 说 "We even had a picnic last week!" 并附公园野餐照片，表明与朋友家人聚会。（截至 2023-07-06 会话时的 "last week" 即约 2023 年 6 月底）
- `[[raw:D6:12]]` — Melanie 回应野餐照片，询问朋友和家人如何帮助 Caroline 的过渡。

## 不确定

- 没有直接证据证明 Caroline 与自己的 mentor(s)（导师）有过会面。她对 "guidance" 的提及是指朋友和家人组成的支持网络（D6:13），而非明确的导师关系。如果存在与 mentor 会面的记录，目前记忆书中尚未收录。
```