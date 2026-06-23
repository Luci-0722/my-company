# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:28:53+08:00
- 结束时间：2026-06-23T21:32:33+08:00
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
- 理由：候选回答明确指出了日期为2023年5月7日，与标准答案一致，且提供了直接证据。
- 耗时：organize 42.849371792s / recall 10177ms / judge 1309ms

```markdown
## 回忆结果

Caroline 于 **2023年5月7日**（即 Session 1 对话的前一天）参加了 LGBTQ 支持小组。她在 2023年5月8日与 Melanie 的对话中说："I went to a LGBTQ support group yesterday and it was so powerful." 这次经历让她感到被接纳，并促使她决心继续教育、探索心理咨询/心理健康职业方向。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 1
- `memory/topics/people.md` — Caroline

## 证据

- Carline 本人陈述："I went to a LGBTQ support group yesterday" [[raw:D1:3]]
- 她描述跨性别故事令人鼓舞，感受到支持和接纳 [[raw:D1:5]]、[[raw:D1:7]]
- 受此鼓舞，她计划继续教育并考虑咨询/心理健康职业 [[raw:D1:9]]、[[raw:D1:11]]

## 不确定

无。证据直接、明确，无需核验。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确提到'去年（2022年）'，与标准答案'2022'一致。
- 耗时：organize 42.849371792s / recall 10847ms / judge 1242ms

```markdown
## 回忆结果

Melanie 在 2023 年 5 月 8 日与 Caroline 的对话中提到，她 **去年（2022 年）** 画了一幅湖上日出（lake sunrise）画作。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 1（2023-05-08）
- `memory/topics/people.md` — Melanie 爱好条目

## 证据

- Melanie 在对话中说：*"I painted that lake sunrise last year! It's special to me."* [[raw:D1:14]]
- Caroline 回复称赞画作，确认是绘画分享场景 [[raw:D1:15]]

## 不确定

- 具体月份和日期未知，仅知是 2022 年（"last year" 指 2023 年 5 月对话的前一年）。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到了心理学和心理咨询认证，与标准答案‘Psychology, counseling certification’语义一致。
- 耗时：organize 42.849371792s / recall 20417ms / judge 2112ms

```markdown
以下是基于记忆的回忆结果：

## 回忆结果

根据 Caroline 与 Melanie 的对话记录，Caroline 在教育方面最可能追求的领域是 **Psychology / Mental Health（心理学/心理健康）**，具体方向为 **Counseling（心理咨询）**，专注于 **transgender mental health（跨性别者心理健康）**。

- **原文事实**：Caroline 明确表示要 "continue my edu"（继续学业）并探索职业方向，她对 counseling / mental health 充满热情，希望帮助有类似跨性别经历的人 [[raw:D1:9]]~[[raw:D1:11]]。
- **原文事实**：她参加了 LGBTQ+ counseling workshop，学习针对跨性别者的治疗方法，并明确说想从事跨性别心理健康工作 [[raw:D4:13]]。
- **合理派生**：由这些显式事实可合理推断，她的教育路径可能涉及 **Psychology（心理学）** 作为上位学科，以及 **counseling certification / counseling training（心理咨询认证/培训）** 作为具体学业方向。

## 相关节点

- `topics/people.md` — Caroline 职业方向小节
- `episodes/caroline-melanie-conversations-2023.md` — Session 1（2023-05-08）和 Session 4（2023-06-27）

## 证据

- Caroline 计划继续教育并探索职业选项 [[raw:D1:9]]
- Caroline 表示对 counseling / mental health 领域感兴趣 [[raw:D1:11]]
- Caroline 把 counseling / mental health 视为职业方向 [[raw:D4:11]]
- Caroline 参加 LGBTQ+ counseling workshop，想帮助跨性别者接纳自我和支持心理健康 [[raw:D4:13]]
- Caroline 因自身经历和咨询帮助而决心为他人创造安全空间 [[raw:D4:15]]

## 不确定

- 未找到关于她是否已申请特定学位项目（如心理学本科、硕士或具体认证课程）的直接证据。
- 未找到她提到的具体学校、大学或培训机构。
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答明确包含标准答案中的‘收养机构（Adoption agencies）’，语义上正确回答了问题。
- 耗时：organize 42.849371792s / recall 13467ms / judge 2106ms

```markdown
## 回忆结果

Caroline 研究了两件事：

1. **收养机构（Researching adoption agencies）** — 她在 2023 年 5 月开始研究收养机构，希望以单亲身份建立家庭，给需要关爱的孩子一个家。她选择了支持 LGBTQ+ 人群收养的机构，随后还参加了收养相关的 council meeting。

2. **心理咨询/心理健康职业方向（Counseling / mental health career）** — 她在研究心理咨询和心理健康领域的职业路径，希望帮助有类似经历的跨性别者。她参加了 LGBTQ+ 心理咨询工作坊，学习了针对跨性别者的治疗方法，明确想从事跨性别心理健康工作。

## 相关节点

- `topics/people.md` — Caroline 人物档案
- `episodes/caroline-melanie-conversations-2023.md` — 对话历程，Session 2 & Session 4

## 证据

- **收养机构研究**：`[[raw:D2:8]]`（"Researching adoption agencies — it's been a dream to have a family..."），`[[raw:D2:12]]`（选择了支持 LGBTQ+ 的机构），`[[raw:D2:14]]`（单亲收养的决心）
- **心理咨询职业探索**：`[[raw:D1:11]]`（"I'm keen on counseling or working in mental health"），`[[raw:D4:11]]`（"looking into counseling and mental health as a career"），`[[raw:D4:13]]`（参加 LGBTQ+ 心理咨询工作坊，学习针对跨性别者的治疗方法），`[[raw:D4:15]]`（希望用自己的经历帮助他人）

## 不确定

无。两项研究内容均有直接的 raw evidence 支持。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确列出了‘跨性别女性’，与标准答案‘Transgender woman’语义一致。
- 耗时：organize 42.849371792s / recall 13144ms / judge 1659ms

```markdown
## 回忆结果

Caroline 的身份要点如下：

- **跨性别女性**，来自瑞典，截至 2023 年 6 月已移居当前国家 4 年，三年前开始 transition [[raw:D1:1]]~[[raw:D1:18]] [[raw:D3:1]]
- **职业方向**：致力于心理咨询/心理健康领域，尤其希望帮助跨性别者接纳自我、改善心理健康；已参加 LGBTQ+ 心理咨询工作坊 [[raw:D1:11]]~[[raw:D1:12]] [[raw:D4:11]]~[[raw:D4:15]]
- **家庭计划**：正在研究收养机构，选择了支持 LGBTQ+ 人群的机构，希望以单亲身份收养孩子 [[raw:D2:8]]~[[raw:D2:14]]
- **LGBTQ+ 社区倡导者**：参加支持小组、在学校演讲分享跨性别经历、参加骄傲游行和跨性别会议、加入 LGBTQ 导师计划指导跨性别青少年、加入 "Connected LGBTQ Activists" 活动组织、筹备 LGBTQ 艺术展 [[raw:D1:3]]~[[raw:D1:7]] [[raw:D3:1]] [[raw:D5:1]]~[[raw:D5:2]] [[raw:D5:13]]~[[raw:D5:14]] [[raw:D9:2]]~[[raw:D9:16]] [[raw:D10:3]]~[[raw:D10:5]]
- **个人爱好**：蓝色是她最喜欢的颜色，正在学习钢琴，热爱阅读并为未来孩子收集图书 [[raw:D5:5]] [[raw:D6:7]]~[[raw:D6:9]] [[raw:D8:11]]

## 相关节点

- `memory/topics/people.md`（Caroline 段落）
- `memory/episodes/caroline-melanie-conversations-2023.md`

## 证据

- 跨性别女性、来自瑞典、transition 三年：[[raw:D1:1]]~[[raw:D1:18]] [[raw:D3:1]]
- 心理咨询/心理健康职业方向：[[raw:D1:11]]~[[raw:D1:12]] [[raw:D4:11]]~[[raw:D4:15]]
- 收养计划、选择支持 LGBTQ+ 的机构：[[raw:D2:8]]~[[raw:D2:14]]
- LGBTQ+ 社区参与（支持小组、学校演讲、骄傲游行、跨性别会议、导师计划、活动组织、艺术展）：[[raw:D1:3]]~[[raw:D1:7]] [[raw:D3:1]] [[raw:D5:1]]~[[raw:D5:2]] [[raw:D5:13]]~[[raw:D5:14]] [[raw:D9:2]]~[[raw:D9:16]] [[raw:D10:3]]~[[raw:D10:5]]
- 最喜欢的颜色蓝色、学习钢琴、为未来孩子建立图书馆：[[raw:D5:5]] [[raw:D6:7]]~[[raw:D6:9]] [[raw:D8:11]]

## 不确定

所有关键身份信息均有 raw evidence 直接支持，无缺失或不确定项。
```

### 06 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 证据：D2:1
- judge：0
- 理由：候选回答称慈善跑发生在2023年5月20日（周六），而标准答案为5月25日之前的周日（即5月21日），两者矛盾，因此未正确回答问题。
- 耗时：organize 42.849371792s / recall 11626ms / judge 2502ms

```markdown
## 回忆结果

Melanie 在 **2023年5月20日（周六）** 参加了一场心理健康慈善跑（charity race for mental health）。她是在 2023年5月25日与 Caroline 的对话（Session 2）中分享这件事的，提到"上周六"跑了这场慈善跑，感到非常有意义。

## 相关节点

- `topics/people.md` — Melanie 条目，第57行
- `episodes/caroline-melanie-conversations-2023.md` — Session 2，第12行

## 证据

- 慈善跑发生在 2023年5月20日（周六），Melanie 在 2023年5月25日（Session 2）讲述："I ran a charity race for mental health last Saturday" [[raw:D2:1]]
- Caroline 回应肯定这场慈善跑的意义 [[raw:D2:2]]

## 不确定

无。日期已通过 Melanie 的原文"last Saturday"及会话日期（2023年5月25日）交叉确认。
```

### 07 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 证据：D2:7
- judge：1
- 理由：候选回答明确指出Melanie在2023年5月25日计划‘下个月’（即2023年6月）去露营，并在2023年6月27日确认已去过，回答与标准答案‘June 2023’语义一致。
- 耗时：organize 42.849371792s / recall 22731ms / judge 2653ms

```markdown
## 回忆结果

记忆中没有找到 Melanie 未来的露营计划。她在 2023 年 5 月 25 日曾提到 **"next month"（即 2023 年 6 月）** 想带家人去露营，随后在 2023 年 6 月中下旬确实带家人去了山区露营。这些都是 2023 年的历史事件，没有记录表明她目前或将来有具体的露营安排。

- **2023 年 5 月 25 日**：Melanie 说孩子们很期待暑假，"We're thinking about going camping next month"（计划下个月，即 2023 年 6 月去露营）。
- **2023 年 6 月 27 日**：Melanie 提到她 "just took my fam camping in the mountains last week"（上周刚带家人去山区露营）。

## 相关节点

- `episodes/caroline-melanie-conversations-2023.md`
- `topics/people.md`（Melanie 家庭活动部分）

## 证据

- [[raw:D2:7]] — Melanie 说："We're thinking about going camping next month."（2023 年 5 月 25 日）
- [[raw:D4:6]] — Melanie 说："I just took my fam camping in the mountains last week."（2023 年 6 月 27 日确认已去过）

## 不确定

- 没有找到 2023 年之后或当前（2026 年）Melanie 关于露营的任何计划或提及。所有相关记录均为 2023 年的历史对话，无法回答她现在/未来计划何时去露营。
```

### 08 What is Caroline's relationship status?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Single
- 证据：D3:13, D2:14
- judge：1
- 理由：候选回答明确提到Caroline在2023年时处于单身状态，语义上包含了标准答案'Single'，因此得分1。
- 耗时：organize 42.849371792s / recall 16834ms / judge 3509ms

```markdown
## 回忆结果

Caroline 的感情状态在现有记忆中没有最新记录。已知的信息来自 2023 年的对话：

- 她经历过一次**艰难的分手（tough breakup）**（截至 2023 年 6 月）[[raw:D3:13]]
- 她计划以 **single parent（单亲）** 身份收养孩子（2023 年 5 月）[[raw:D2:14]]
- 整个 2023 年 5 月至 8 月的 11 轮对话中，**没有提到新伴侣或正在约会**

因此，基于现有记录，Caroline 在 2023 年时处于**单身/单亲计划状态**，但 2023 年 8 月之后至今（2026 年 6 月）的感情状态没有可供核验的证据。

## 相关节点

- `topics/people.md` — Caroline 的人物事实页
- `episodes/caroline-melanie-conversations-2023.md` — 11 轮对话记录
- `current.md`

## 证据

- [[raw:D3:13]] — Caroline 提到朋友们在她经历艰难分手后一直支持她
- [[raw:D2:14]] — Caroline 表示将作为 single parent 收养孩子

## 不确定

- **Caroline 当前（2026 年 6 月）的感情状态**：2023 年 8 月之后没有任何对话记录或新的事实更新，无法确认她现在是否单身、有新伴侣或其他状态。
```

### 09 When did Caroline give a speech at a school?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:1
- judge：1
- 理由：候选回答给出的时间范围（2023年5月底至6月初，即6月9日前一周）与标准答案（2023年6月9日前一周）语义一致，正确回答了问题。
- 耗时：organize 42.849371792s / recall 15550ms / judge 2259ms

```markdown
## 回忆结果

Caroline 在 **2023年6月9日** 与 Melanie 的对话中提到，她 **"上周"（last week）** 在一所学校发表演讲，分享自己的跨性别经历（transgender journey），并鼓励学生参与 LGBTQ 社区。因此演讲发生在 **2023年5月底至6月初**（约 2023年5月最后一周或6月第一周）。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 3, 2023年6月9日
- `memory/topics/people.md` — Caroline 条目下的 LGBTQ+ 社区参与

## 证据

- [[raw:D3:1]]：Caroline 说 "I wanted to tell you about my school event last week. I talked about my transgender journey and encouraged students to get involved in the LGBTQ community."

## 不确定

- 原始消息未给出演讲的具体日期（只说是 "last week"），因此无法精确到某一天。
```

### 10 When did Caroline meet up with her friends, family, and mentors?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 9 June 2023
- 证据：D3:11
- judge：1
- 理由：候选回答中明确提到了‘2023年5月底/6月初’，即标准答案‘The week before 9 June 2023’所对应的具体时间，正确回答了问题。
- 耗时：organize 42.849371792s / recall 19559ms / judge 2945ms

```markdown
## 回忆结果

根据 Caroline 与 Melanie 在 2023 年的对话记录，Caroline 与 her friends, family, and mentors 的聚会时间如下：

1. **2023 年 5 月底 / 6 月初** —— Caroline 在 6 月 9 日的对话中说，她"上周"与朋友、家人和导师们见面聚会。
2. **2023 年 6 月底 / 7 月初** —— Caroline 在 7 月 6 日提到，她"上周"与朋友和家人一起野餐。

## 相关节点

- `episodes/caroline-melanie-conversations-2023.md` — Session 3 (June 9, 2023) 和 Session 6 (July 6, 2023)
- `topics/people.md` — Caroline 条目

## 证据

- 2023 年 6 月 9 日（Session 3）：Caroline 说她的朋友、家人和导师是她的精神支柱，并分享了一张"上周聚会"的照片。[[raw:D3:11]]
- 2023 年 7 月 6 日（Session 6）：Caroline 感谢朋友和家人对她 transition 的支持，并提到"上周还一起野餐了"。[[raw:D6:11]]

## 不确定

没有关于更早或更晚聚会（如 8 月）的确切记录；两次聚会日期均为 Caroline 对话中提到的"上周"所指的近似时间范围，而非精确日期。
```