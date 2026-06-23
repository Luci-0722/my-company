# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-23T21:20:02+08:00
- 结束时间：2026-06-23T21:21:38+08:00
- 模型：deepseek-v4-flash
- sample_limit：1
- qa_limit：3
- 总体准确率：2/3 66.67%
- multi-hop：0/1 0.00%
- temporal：2/2 100.00%

## QA 明细

### 01 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 证据：D1:3
- judge：1
- 理由：候选回答明确给出了与标准答案一致的日期“2023年5月7日”，并提供了证据支持，语义上正确回答了问题。
- 耗时：organize 46.724142s / recall 11068ms / judge 1892ms

```markdown
## 回忆结果

Caroline 在 **2023 年 5 月 7 日**（对话发生日的前一天）参加了 LGBTQ 支持小组。

## 相关节点

- `memory/facts/caroline.md`（第 15 行）
- `memory/topics/conversation-caroline-melanie.md`（第 15 行）
- `memory/episodes/caroline-melanie-friendship-2023.md`（第 16 行）

## 证据

- `[[raw:D1:3]]`：Caroline 在 2023 年 5 月 8 日的对话中说："I went to a LGBTQ support group yesterday and it was so powerful."（昨天去参加了一个 LGBTQ 支持小组，非常有力量。）

## 不确定

无。原始消息明确显示了具体日期。
```

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 证据：D1:12
- judge：1
- 理由：候选回答明确指出Melanie在2022年画了湖上日出，与标准答案一致。
- 耗时：organize 46.724142s / recall 9724ms / judge 1196ms

```markdown
## 回忆结果

Melanie 在 2023 年 5 月 8 日与 Caroline 的对话中提到，她 **去年（2022 年）** 画了一幅湖上日出（lake sunrise）的画。

## 相关节点

- [[memory/facts/melanie.md]]（第 14 行）
- [[memory/topics/conversation-caroline-melanie.md]]（会话 1，2023-05-08）

## 证据

- Melanie 在 2023-05-08 对话中说："Yeah, I painted that lake sunrise last year! It's special to me." [[raw:D1:14]]

## 不确定

无。证据清晰，无需进一步猜测。
```

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 证据：D1:9, D1:11
- judge：0
- 理由：候选回答正确提到了counseling/心理咨询领域，但未包含标准答案中的'Psychology'（心理学），而'Mental Health'（心理健康）与心理学虽有重叠但不能等同，因此语义上不完整，缺失关键部分。
- 耗时：organize 46.724142s / recall 20667ms / judge 4745ms

```markdown
## 回忆结果

Caroline 很可能在 **Counseling（心理咨询）** 或 **Mental Health（心理健康）** 领域继续深造，特别是面向 **LGBTQ+ / 跨性别群体** 的方向。

多条跨会话的证据一致指向这一方向：
- 她明确表示要 **继续教育**（"Gonna continue my edu"），并探索职业选项。
- 她对 **counseling 和 mental health** 工作有持续热情，重复表达这是她的职业方向。
- 她参加了 **LGBTQ+ counseling workshop**，学习了针对跨性别群体的治疗方法。
- 她的动机来自自身心理健康经历，希望帮助有类似经历的人，尤其是跨性别群体。

派生字段：虽然她未精确指定学位名称（如 Master of Counseling 或 Psychology degree），但基于她参加的 workshop 内容和职业目标，可合理推断她很可能 pursue 一个 **Counseling / Clinical Mental Health 相关的学位或认证项目**，可能聚焦于 **Gender Affirmative Therapy / LGBTQ+ 心理健康**。

## 相关节点

- [[memory/facts/caroline.md]]
- [[memory/topics/conversation-caroline-melanie.md]]
- [[memory/current.md]]

## 证据

- 计划继续教育：[[raw:D1:9]] ("Gonna continue my edu and check out career options")
- 对 counseling / mental health 感兴趣：[[raw:D1:11]] ("keen on counseling or working in mental health")
- 探索 counseling 和 mental health 作为职业：[[raw:D4:11]] ("looking into counseling and mental health as a career")
- 参加 LGBTQ+ counseling workshop，想帮助 trans people：[[raw:D4:13]] ("went to an LGBTQ+ counseling workshop... working with trans people")
- 确认 counseling 和 mental health 是方向：[[raw:D5:3]] ("counseling and mental health is the way to go")
- 持续深入探索 counseling / mental health 工作：[[raw:D6:3]] ("looking into counseling or mental health work more")
- 以自身经历为动力，寻找 counseling 和 mental health 职业选项：[[raw:D7:7]] ("looking into counseling and mental health career options")

## 不确定

- 她未明确提到具体学位名称（如 Bachelor's / Master's / certificate program）、学校或入学时间。仅从动机和 workshop 参与推断是 counseling / mental health 方向，而非某个精确的专业名称。从 D4:13 她参加的 workshop 内容和她说 "still figuring o

...（已截断）
```