# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:26:06+08:00
- 结束时间：2026-06-23T21:28:02+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：5
- 总体准确率：5/5 100.00%
- multi-hop：1/1 100.00%
- single-hop：2/2 100.00%
- temporal：2/2 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确给出了“2023年5月7日”，与标准答案“7 May 2023”语义一致，正确回答了问题。
- 耗时：organize 57.455273291s / recall 7644ms / judge 1280ms

```markdown
## 回忆结果

Caroline 在 **2023年5月7日** 参加了 LGBTQ 支持小组。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 1 (2023-05-08)

## 证据

- Caroline 在 2023 年 5 月 8 日的对话中说："I went to a LGBTQ support group yesterday" — 即前一天（2023 年 5 月 7 日）参加 [[raw:D1:3]]

## 不确定

无。时间信息清晰：对话发生在 2023-05-08，Caroline 明确说 "yesterday"，故可确定支持小组在 2023-05-07。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确推断出Melanie画日出的时间为2022年，与标准答案一致。
- 耗时：organize 57.455273291s / recall 9585ms / judge 1403ms

```markdown
## 回忆结果

Melanie 在 2023 年 5 月 8 日的对话中提到，她画了一幅**湖上日出**的画，并说那是 "last year"（去年）画的，因此时间约为 **2022 年**。

## 相关节点

- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 1 (2023-05-08)
- `memory/facts/melanie-profile.md` — 创意与爱好

## 证据

- [[raw:D1:14]] — Melanie: "Yeah, I painted that lake sunrise last year! It's special to me."（2023-05-08 对话中提到去年画了湖上日出）
- [[raw:D1:16]] — Melanie 补充绘画是她表达情感和放松的方式

## 不确定

Melanie 说 "last year" 是在 2023 年 5 月，因此大致推断为 2022 年，但原始消息中没有给出更精确的具体日期（月份或季节）。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：1
- 理由：候选回答明确提到了Psychology和counseling，语义上包含了标准答案中的'Psychology, counseling certification'。
- 耗时：organize 57.455273291s / recall 12976ms / judge 1936ms

```markdown
## 回忆结果

Caroline 计划继续教育（continue her edu），其明确表达的方向是 **counseling（咨询）** 和 **mental health（心理健康）**。综合证据判断，她很可能攻读 **Psychology / Mental Health** 领域，具体聚焦 **counseling / counseling psychology**，目标是服务 LGBTQ+ 社区，特别是帮助跨性别者接纳自我、支持心理健康。

- **Psychology / Mental Health**（上位学科）— raw evidence 明确指向 counseling 和 mental health career
- **Counseling / Counseling Psychology**（具体方向）— 直接提及，并已参加 LGBTQ+ counseling workshop，学习 therapeutic methods
- **Clinical Mental Health**（子方向可能性）— 她自己有心理健康经历，想帮助有类似处境的人

## 相关节点

- `memory/facts/caroline-profile.md` — 职业方向章节
- `memory/episodes/caroline-melanie-conversations-2023.md` — Session 1、Session 4、Session 7

## 证据

- [[raw:D1:9]] — Caroline 说："Gonna continue my edu and check out career options"
- [[raw:D1:11]] — Caroline 说："I'm keen on counseling or working in mental health"
- [[raw:D4:13]] — 参加 LGBTQ+ counseling workshop，想帮助跨性别者接纳自我、支持心理健康
- [[raw:D4:15]] — 自己的经历让她关注心理健康，想为他人创造安全空间
- [[raw:D7:7]] — 心理健康经历促使她 "looking into counseling and mental health career options"

## 不确定

没有 evidence 明确说明她计划攻读学位类型（bachelor's / master's / certificate）或具体院校。counseling certification 的具体进度（是否已 enroll）也未在原语中明确。
```

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 证据：D2:8
- judge：1
- 理由：候选回答明确包含了标准答案‘收养机构（Adoption agencies）’，与问题直接相关，语义上正确回答了问题。
- 耗时：organize 57.455273291s / recall 11278ms / judge 1942ms

```markdown
## 回忆结果

Caroline 主要研究了两件事：

1. **收养机构（Adoption agencies）** — 她在研究收养机构，想找到一个 LGBTQ+ 友好的机构，作为单亲家长收养孩子。她最终选择了一家专门帮助 LGBTQ+ 群体的收养机构。

2. **咨询/心理健康职业方向（Counseling / Mental Health career）** — 她在探索咨询和心理健康领域的职业道路，参加了 LGBTQ+ 咨询工作坊（学习治疗方法和与跨性别者工作的技巧），并因自己的心理健康经历而决心帮助他人。

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`

## 证据

- 收养机构研究：[[raw:D2:8]] 表示她正在研究收养机构，梦想给需要家庭的孩子一个家；[[raw:D2:12]] 表示她选择了一家帮助 LGBTQ+ 群体的收养机构。
- 继续教育 & 咨询/心理健康探索：[[raw:D1:9]] 提及她计划继续教育并探索职业选择；[[raw:D1:11]] 明确表示她对 counseling 或 mental health 领域感兴趣。
- 参加 LGBTQ+ 咨询工作坊：[[raw:D4:13]] 记录她参加了 LGBTQ+ 咨询工作坊，学习治疗方法和如何与跨性别者工作。
- 决心帮助他人：[[raw:D4:15]] 和 [[raw:D7:7]] 说明她因自己的心理健康经历和得到的帮助，决心从事咨询/心理健康工作来帮助他人。

## 不确定

无。所有关键证据均可从原始消息中核验。
```

### 05 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 证据：D1:5
- judge：1
- 理由：候选回答明确给出了Caroline的身份是跨性别女性（transgender woman），与标准答案一致。
- 耗时：organize 57.455273291s / recall 9270ms / judge 1482ms

```markdown
## 回忆结果

Caroline 是一名来自瑞典的跨性别女性（transgender woman），约 2020 年开始性别转换（transitioning），到 2023 年 6 月已转换约 3 年。她大约生于 1995 年（2013 年满 18 岁），从瑞典搬到现居地约 4 年（截至 2023 年）。她正在 pursue 继续教育，职业方向聚焦 **counseling / mental health**，尤其想帮助跨性别者接纳自我、支持心理健康。她还计划作为单亲家长收养孩子（single parent adoption）。

## 相关节点

- `memory/facts/caroline-profile.md`
- `memory/current.md`
- `memory/episodes/caroline-melanie-conversations-2023.md`

## 证据

- 跨性别女性，约 2020 年开始转换：[[raw:D3:1]]
- 来自瑞典，从祖国搬来约 4 年，祖母仍在瑞典：[[raw:D4:3]]、[[raw:D3:13]]
- 约 1995 年出生（18 岁生日距今 10 年，2013 年）：[[raw:D4:5]]
- 追求继续教育，对 counseling / mental health 感兴趣，想帮助跨性别者：[[raw:D1:9]]、[[raw:D1:11]]、[[raw:D4:13]]、[[raw:D4:15]]
- 计划作为单亲家长收养孩子：[[raw:D2:8]]、[[raw:D2:14]]

## 不确定

无。所有身份信息均已从原始消息证据中核验。
```