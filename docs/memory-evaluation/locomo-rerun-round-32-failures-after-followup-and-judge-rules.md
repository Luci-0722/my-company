# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T12:33:53+08:00
- 结束时间：2026-06-24T12:40:11+08:00
- run_id：locomo-20260624T043353.264356000Z
- git_commit：c112b17f
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-26, conv-30, conv-41, conv-42, conv-43, conv-44
- question_regex：How long ago was Caroline.s 18th birthday\?|What do the dancers in the photo represent\?|What type of workout class did Maria start doing in December 2023\?|What recipes has Nate made\?|What did Nate think of the coconut milk ice cream he made\?|What kind of deals did John sign with Nike and Gatorade\?|What type of dog was Audrey looking to adopt based on her living space\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：0
- 总体准确率：7/7 100.00%
- 运行错误：0
- 平均 organize：44.793463708s
- 平均 recall：12723ms
- 平均 judge：3649ms
- 平均总耗时：1m1.165892279s
- category-5：1/1 100.00%
- open-domain：4/4 100.00%
- single-hop：1/1 100.00%
- temporal：1/1 100.00%

## QA 明细

### 01 How long ago was Caroline's 18th birthday?

- 样本：conv-26
- 类型：temporal
- 标准答案：10 years ago
- 证据：D4:5
- 证据原文：
  - D4:5：[10:37 am on 27 June, 2023 session_4] Caroline：Yep, Melanie! I've got some other stuff with sentimental value, like my hand-painted bowl. A friend made it for my 18th birthday ten years ago. The pattern and colors are awesome-- it reminds me of art and self-expression.
- 候选引用证据原文：
  - D4:5：[10:37 am on 27 June, 2023 session_4] Caroline：Yep, Melanie! I've got some other stuff with sentimental value, like my hand-painted bowl. A friend made it for my 18th birthday ten years ago. The pattern and colors are awesome-- it reminds me of art and self-expression.
- judge：1
- 理由：候选回答正确指出Caroline的18岁生日是十年前，与标准答案和证据原文一致。
- 耗时：organize 42.420934625s / recall 8029ms / judge 1850ms

```markdown
## 回忆结果

在 2023年6月27日的会话中，Caroline 说她的18岁生日是十年前（ten years ago）。

## 相关节点

- topics/people/caroline.md
- episodes/friendship-conversations-2023.md

## 证据

- [[raw:D4:5]]：Caroline 说 "A friend made it for my 18th birthday ten years ago."

## 不确定

无。raw evidence 已明确给出时长陈述。
```

### 02 What do the dancers in the photo represent?

- 样本：conv-30
- 类型：open-domain
- 标准答案：They are performing at the festival
- 证据：D1:25
- 证据原文：
  - D1:25：[4:04 pm on 20 January, 2023 session_1] Gina：Wow, it looks awesome! Are they yours at the festival? They're so graceful!
- 候选引用证据原文：
  - D1:24：[4:04 pm on 20 January, 2023 session_1] Jon：Thanks! I rehearsed with a small group of dancers after work. We do all kinds of dances, from contemporary to hip-hop. We've got some cool projects in the works. Finishing up choreography to perform at a nearby festival next month. Can't wait!
  图片描述：a photo of a group of dancers in white dresses on a stage
  - D1:25：[4:04 pm on 20 January, 2023 session_1] Gina：Wow, it looks awesome! Are they yours at the festival? They're so graceful!
  - D1:26：[4:04 pm on 20 January, 2023 session_1] Jon：Yeah, they're the ones performing at the festival! They've been practicing hard and will definitely impress with their grace and skill.
- judge：1
- 理由：候选回答明确指出舞者是Jon的舞蹈团队，正在完成编舞以便在下个月的节日表演，核心语义与标准答案“They are performing at the festival”一致，且引用证据支持。
- 耗时：organize 50.274353167s / recall 30050ms / judge 2762ms

```markdown
## 回忆结果

The dancers in the photo represent Jon's dance crew who are finishing up choreography to perform at a nearby festival next month (February 2023). Gina confirms they are "the ones performing at the festival."

## 相关节点

- `memory/episodes/gina-jon-2023-conversations.md` — 2023 conversation between Gina and Jon, session 1

## 证据

- Jon shares the photo and says: "Finishing up choreography to perform at a nearby festival next month." [[raw:D1:24]]
- Gina asks: "Are they yours at the festival?" and Jon confirms: "Yeah, they're the ones performing at the festival!" [[raw:D1:25]], [[raw:D1:26]]

## 不确定

无。raw evidence 直接说明了 dancers 的用途和身份。
```

### 03 What type of workout class did Maria start doing in December 2023?

- 样本：conv-41
- 类型：open-domain
- 标准答案：aerial yoga
- 证据：D1:3
- 证据原文：
  - D1:3：[11:01 am on 17 December, 2022 session_1] Maria：Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?
- 候选引用证据原文：
  - D1:3：[11:01 am on 17 December, 2022 session_1] Maria：Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?
- judge：1
- 理由：候选回答正确给出了 workout class 的类型 'aerial yoga'，与标准答案一致；同时指出了证据原文日期为2022年12月而问题询问2023年12月的时间冲突（gold_conflict），符合类型题判分规则。
- 耗时：organize 46.88486725s / recall 9020ms / judge 3384ms

```markdown
## 回忆结果

Maria 开始做的 workout class 是 **aerial yoga**。

## 相关节点

- 事实页: `memory/facts/maria-profile.md`（第25行）
- 原始消息: `D1:3`

## 证据

- Maria 在 2022年12月17日的会话中说："**Just started doing aerial yoga**, it's great." [[raw:D1:3]]

## 不确定

- raw evidence 中提及的日期是 **2022年12月17日**，而 query 问的是 **December 2023**；在 2022年12月之后的对话中未再提及新的 workout class 或更换健身课程，因此无法判断 2023年12月是否仍在做同一课程或已更换。
```

### 04 What recipes has Nate made?

- 样本：conv-42
- 类型：single-hop
- 标准答案：coconut milk icecream, chocolate and vanilla swirl
- 证据：D3:4, D4:3
- 证据原文：
  - D3:4：[9:27 am on 7 February, 2022 session_3] Nate：Thanks, Joanna. Not much has changed for me, but I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself.
  图片描述：a photo of a bowl of ice cream with a spoon in it
  - D4:3：[1:07 pm on 25 February, 2022 session_4] Nate：I whipped up some chocolate and vanilla swirl.
  图片描述：a photo of a person holding a chocolate and vanilla ice cream cone
- 候选引用证据原文：
  - D3:4：[9:27 am on 7 February, 2022 session_3] Nate：Thanks, Joanna. Not much has changed for me, but I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself.
  图片描述：a photo of a bowl of ice cream with a spoon in it
  - D3:10：[9:27 am on 7 February, 2022 session_3] Nate：I love coconut milk, but I also enjoy chocolate and mixed berry flavors.
  - D3:12：[9:27 am on 7 February, 2022 session_3] Nate：Well I also made a dairy-free chocolate cake with berries on it the other day, maybe you would like that!
  - D4:1：[1:07 pm on 25 February, 2022 session_4] Nate：Hey Joanna! Sorry I haven't been around. I made my friend some ice cream and they loved it!
  - D4:3：[1:07 pm on 25 February, 2022 session_4] Nate：I whipped up some chocolate and vanilla swirl.
  图片描述：a photo of a person holding a chocolate and vanilla ice cream cone
- judge：1
- 理由：候选回答正确包含了标准答案中的椰奶冰淇淋和巧克力香草旋风味冰淇淋，并额外补充了有证据支持的无奶巧克力莓果蛋糕，未遗漏或矛盾。
- 耗时：organize 50.1024555s / recall 8656ms / judge 3246ms

```markdown
## 回忆结果

Nate 做过 3 种食谱：椰奶冰淇淋（dairy-free，尝试了巧克力味和混合莓果味）、无奶巧克力莓果蛋糕，以及巧克力香草旋风味冰淇淋。

## 相关节点

- `memory/facts/nate-profile.md`
- `memory/episodes/joanna-nate-2022-conversations.md`

## 证据

- 椰奶冰淇淋（dairy-free）[[raw:D3:4]]
- 尝试巧克力味和混合莓果味 [[raw:D3:10]]
- 无奶巧克力莓果蛋糕 [[raw:D3:12]]
- 为朋友做了巧克力香草旋风味冰淇淋，朋友很喜欢 [[raw:D4:1]] [[raw:D4:3]]

## 不确定

无——所有食谱信息均有 raw evidence 支持。
```

### 05 What did Nate think of the coconut milk ice cream he made?

- 样本：conv-42
- 类型：open-domain
- 标准答案：Super good, rich and creamy
- 证据：D3:6
- 证据原文：
  - D3:6：[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!
- 候选引用证据原文：
  - D3:4：[9:27 am on 7 February, 2022 session_3] Nate：Thanks, Joanna. Not much has changed for me, but I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself.
  图片描述：a photo of a bowl of ice cream with a spoon in it
  - D3:5：[9:27 am on 7 February, 2022 session_3] Joanna：Looks delish! Glad you tried something new and it went well. What did you think of it?
  - D3:6：[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!
- judge：1
- 理由：候选回答直接引用了Nate的原话，包含'Super good'和'rich and creamy'，与标准答案一致。
- 耗时：organize 50.1024555s / recall 6484ms / judge 1539ms

```markdown
## 回忆结果
[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!

## 相关节点
- 原始消息归档中的相邻评价问答

## 证据
- [[raw:D3:4]] — 目标事件：[9:27 am on 7 February, 2022 session_3] Nate：Thanks, Joanna. Not much has changed for me, but I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself. 图片描述：a photo of a bowl of ice cream with a spoon in it
- [[raw:D3:5]] — 评价追问：[9:27 am on 7 February, 2022 session_3] Joanna：Looks delish! Glad you tried something new and it went well. What did you think of it?
- [[raw:D3:6]] — 直接评价回答：[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!

## 不确定
- 已按 query 的评价维度优先采用相邻追问后的直接评价回答：What did Nate think of the coconut milk ice cream he made?
```

### 06 What kind of deals did John sign with Nike and Gatorade?

- 样本：conv-43
- 类型：open-domain
- 标准答案：basketball shoe and gear deal with Nike, potential sponsorship deal with Gatorade
- 证据：D3:13
- 证据原文：
  - D3:13：[4:21 pm on 16 July, 2023 session_3] John：I just signed up Nike for a basketball shoe and gear deal. I'm also in talks with Gatorade about a potential sponsorship. It's pretty cool to be working with such big brands!
- 候选引用证据原文：
  - D3:13：[4:21 pm on 16 July, 2023 session_3] John：I just signed up Nike for a basketball shoe and gear deal. I'm also in talks with Gatorade about a potential sponsorship. It's pretty cool to be working with such big brands!
- judge：1
- 理由：候选回答准确描述了John与Nike签署的篮球鞋和装备合约，以及与Gatorade的潜在赞助协议，与标准答案和证据原文完全一致。
- 耗时：organize 32.752660958s / recall 7328ms / judge 1901ms

```markdown
## 回忆结果

John 与 Nike 签的是 **basketball shoe and gear deal**（篮球鞋和装备合约）；与 Gatorade 仍在**洽谈 potential sponsorship**（潜在赞助），尚未最终签约。

## 相关节点

- [[memory/facts/john-basketball-player.md|John — 职业篮球运动员]]
- [[memory/episodes/john-tim-conversations.md|John 与 Tim 的对话系列]]
- [[memory/current.md]]

## 证据

- John 确认签下 Nike 篮球鞋和装备 deal，同时与 Gatorade 洽谈潜在赞助 [[raw:D3:13]]

## 不确定

无。raw evidence 对两种 deal 的状态和类型描述明确。
```

### 07 What type of dog was Audrey looking to adopt based on her living space?

- 样本：conv-44
- 类型：category-5
- 标准答案：
- 证据：D5:3
- 证据原文：
  - D5:3：[10:47 am on 6 May, 2023 session_5] Andrew：Meeting all these adorable pups has been awesome! For those considering getting a pup, the size of living space and the exercise needs of the breed are important. For me, a person living in an apartment, a smaller dog would be best, but if one is active, consider getting one that loves to play and run.
- 候选引用证据原文：
  - D5:4：[10:47 am on 6 May, 2023 session_5] Audrey：That's some good advice! It's important to consider the space and energy needs of a dog.
- judge：1
- 理由：候选回答准确指出raw evidence中缺乏Audrey本人基于居住空间想领养狗类型的记录，并引用了D5:4作为证据，与证据原文一致。标准答案未明确给出，但候选回答的结论与证据相符，没有错误或矛盾。
- 耗时：organize 41.016518958s / recall 19494ms / judge 10864ms

```markdown
## 回忆结果

Raw evidence 中没有 Audrey 本人基于自己居住空间谈论想领养什么类型狗的记录。Audrey 在对话中仅表示认可"考虑空间和能量需求很重要"，并未表达自己需要领养狗或选择品种的偏好。

## 相关节点

- [[episodes/audrey-andrew-conversations.md]]
- [[facts/andrew-profile.md]]
- [[facts/audrey-dogs.md]]

## 证据

[[raw:D5:4]]

## 不确定

缺乏 Audrey 本人基于居住空间想领养狗类型的 raw evidence。对话中唯一关于居住空间与狗类型的直接建议来自 Andrew（D5:3），他提到自己住公寓所以 smaller dog 最适合，但该陈述属于 Andrew 而非 Audrey。Audrey 当时已有 4 只城市狗（Pepper, Precious, Panda, Pixie），并未在寻找领养。
```