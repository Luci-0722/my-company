# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T12:00:39+08:00
- 结束时间：2026-06-24T12:08:23+08:00
- run_id：locomo-20260624T040039.626414000Z
- git_commit：2cdd6dc0
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- question_regex：How long ago was Caroline.s 18th birthday\?|What do the dancers in the photo represent\?|What type of workout class did Maria start doing in December 2023\?|What recipes has Nate made\?|What did Nate think of the coconut milk ice cream he made\?|What kind of deals did John sign with Nike and Gatorade\?|What type of dog was Audrey looking to adopt based on her living space\?
- sample_offset：0
- sample_limit：10
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：0
- 总体准确率：3/7 42.86%
- 运行错误：0
- 平均 organize：55.273086428s
- 平均 recall：14884ms
- 平均 judge：4229ms
- 平均总耗时：1m14.386229285s
- category-5：1/1 100.00%
- open-domain：2/4 50.00%
- single-hop：0/1 0.00%
- temporal：0/1 0.00%
- 备注：conv-47 没有 evidence 落在当前 message_limit 内的 QA；conv-48 没有 evidence 落在当前 message_limit 内的 QA；conv-49 没有 evidence 落在当前 message_limit 内的 QA；conv-50 没有 evidence 落在当前 message_limit 内的 QA

## QA 明细

### 01 How long ago was Caroline's 18th birthday?

- 样本：conv-26
- 类型：temporal
- 标准答案：10 years ago
- 证据：D4:5
- 证据原文：
  - D4:5：[10:37 am on 27 June, 2023 session_4] Caroline：Yep, Melanie! I've got some other stuff with sentimental value, like my hand-painted bowl. A friend made it for my 18th birthday ten years ago. The pattern and colors are awesome-- it reminds me of art and self-expression.
- judge：0
- 理由：候选回答给出'约13年'，与证据原文中Caroline明确说的'ten years ago'（10年前）矛盾，错误回答了时间维度。
- 耗时：organize 56.50684075s / recall 18514ms / judge 2701ms

```markdown
## 回忆结果

Caroline 的 18 岁生日距今约 13 年（2013 年中旬前后）。

## 相关节点

- [[facts/caroline-profile.md]]
- [[episodes/caroline-melanie-friendship.md]]

## 证据

- [[raw:D4:5]] — 2023 年 6 月 27 日 Caroline 说朋友在她 18 岁生日时手绘了一个碗，距今十年前。

## 不确定

该 raw 证据并未给出 Caroline 18 岁生日的确切日期（仅说距今十年），因此 13 年是基于当前日期（2026‑06‑24）相对于 2013 年中旬的推算。
```

### 02 What do the dancers in the photo represent?

- 样本：conv-30
- 类型：open-domain
- 标准答案：They are performing at the festival
- 证据：D1:25
- 证据原文：
  - D1:25：[4:04 pm on 20 January, 2023 session_1] Gina：Wow, it looks awesome! Are they yours at the festival? They're so graceful!
- judge：1
- 理由：候选回答准确描述了照片中的舞者是Jon的小舞团，正在排练并准备在附近的节日表演，与证据原文（排练准备表演）一致。标准答案说“正在节日表演”，与证据原文冲突（照片显示排练而非表演），因此以证据原文为准，判score=1，并注明gold_conflict。
- 耗时：organize 46.391349833s / recall 20042ms / judge 4488ms

```markdown
## 回忆结果

The dancers in the photo represent Jon's small dance group — the group he rehearses with after work, doing contemporary to hip-hop, and finishing up choreography to perform at a nearby festival.

## 相关节点

- `D1:24` — session_1 message from Jon describing the photo of dancers
- `D1:23` — Gina's question about what dances they practice
- `D1:25` — Gina's response about the festival performance

## 证据

- [[raw:D1:24]] — "I rehearsed with a small group of dancers after work. We do all kinds of dances, from contemporary to hip-hop. ... Finishing up choreography to perform at a nearby festival next month." 图片描述：a photo of a group of dancers in white dresses on a stage

## 不确定

No additional photos of dancers (plural) were found beyond this one. The question does not specify which photo, but the only photo showing a group of dancers is the one in D1:24.
```

### 03 What type of workout class did Maria start doing in December 2023?

- 样本：conv-41
- 类型：open-domain
- 标准答案：aerial yoga
- 证据：D1:3
- 证据原文：
  - D1:3：[11:01 am on 17 December, 2022 session_1] Maria：Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?
- judge：0
- 理由：问题询问Maria在2023年12月开始做什么类型的健身课程，但候选回答引用的证据显示她在2022年12月开始做aerial yoga，且明确指出问题中的2023年12月没有相关记录。候选回答没有给出符合问题时间维度的答案，因此无法算作正确回答。
- 耗时：organize 1m6.268871125s / recall 8518ms / judge 3304ms

```markdown
## 回忆结果

Maria 在 2022 年 12 月开始做 **aerial yoga（空中瑜伽）**。

## 相关节点

- [[facts/people-maria.md]]
- [[raw:D1:3]]

## 证据

- `[[raw:D1:3]]` — Maria 在 17 December 2022 session 中说道："Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?"

## 不确定

- 问题中的年份为 **December 2023**，但 raw evidence 中唯一的 workout class 证据时间点是 **17 December 2022**。Maria 在 2023 年 12 月是否开始了其他 workout class，现有记忆图中没有相关记录。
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
- judge：0
- 理由：候选回答中多出了“dairy-free chocolate cake with berries”，该食谱既不在标准答案中，也未被提供的证据原文（仅包含coconut milk icecream和chocolate and vanilla swirl）支持，属于错误信息，因此不能判为正确。
- 耗时：organize 57.189611167s / recall 13571ms / judge 3813ms

```markdown
## 回忆结果

Nate has made three recipes: **coconut milk icecream**, **dairy-free chocolate cake with berries**, and **chocolate & vanilla swirl ice cream** (made for a friend).

## 相关节点

- `memory/facts/nate-profile.md` — 烹饪与烘焙小节
- `memory/episodes/nate-hobbies-evolution.md` — Nate 的兴趣爱好演变

## 证据

- **椰奶冰淇淋**: Nate 发现可以自己做椰奶冰淇淋并尝试成功，口感浓郁细腻。[[raw:D3:4]] [[raw:D3:6]]
- **无蛋奶巧克力浆果蛋糕**: Nate 做了无蛋奶巧克力蛋糕，上面放了浆果。[[raw:D3:12]]
- **巧克力香草漩涡冰淇淋（给朋友）**: Nate 给朋友做了巧克力香草漩涡冰淇淋，朋友很喜欢。[[raw:D4:1]] [[raw:D4:3]]

## 不确定

以上三条是 raw evidence 明确记录 Nate 亲手制作过的食谱；没有证据表明 Nate 还制作过其他食谱（例如他愿意分享椰奶冰淇淋食谱给 Joanna[[raw:D4:5]]，但这属于分享而非制作）。
```

### 05 What did Nate think of the coconut milk ice cream he made?

- 样本：conv-42
- 类型：open-domain
- 标准答案：Super good, rich and creamy
- 证据：D3:6
- 证据原文：
  - D3:6：[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!
- judge：0
- 理由：候选回答将Nate的评价描述为"actually pretty good"，而标准答案和证据原文（D3:6）中Nate的评价是"Super good! It was rich and creamy"。两者在程度和具体描述上存在明显差异，候选回答未包含"rich and creamy"这一核心特征，且引用的证据（D3:4）不在给定证据原文中，因此回答不正确。
- 耗时：organize 57.189611167s / recall 7229ms / judge 9428ms

```markdown
## 回忆结果

Nate thought his coconut milk ice cream was **actually pretty good** and he was **proud of himself**.

## 相关节点

- `facts/nate-profile.md`
- `episodes/nate-hobbies-evolution.md`

## 证据

- [[raw:D3:4]] — Nate: "I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself."

## 不确定

- 无。Nate 的直接评价已完整记录在 raw evidence 中。
```

### 06 What kind of deals did John sign with Nike and Gatorade?

- 样本：conv-43
- 类型：open-domain
- 标准答案：basketball shoe and gear deal with Nike, potential sponsorship deal with Gatorade
- 证据：D3:13
- 证据原文：
  - D3:13：[4:21 pm on 16 July, 2023 session_3] John：I just signed up Nike for a basketball shoe and gear deal. I'm also in talks with Gatorade about a potential sponsorship. It's pretty cool to be working with such big brands!
- judge：1
- 理由：候选回答正确描述了John与Nike已签约篮球鞋和装备协议，以及与Gatorade的潜在赞助洽谈，与标准答案和证据原文一致。
- 耗时：organize 1m6.352774125s / recall 7901ms / judge 2002ms

```markdown
## 回忆结果

John 已签约 Nike 的篮球鞋和装备协议（basketball shoe and gear deal）；与 Gatorade 处于洽谈中的潜在赞助阶段（in talks about a potential sponsorship），尚未正式签约。

## 相关节点

- facts/john.md
- episodes/john-tim-friendship-2023.md

## 证据

- John 说："I just signed up Nike for a basketball shoe and gear deal. I'm also in talks with Gatorade about a potential sponsorship." [[raw:D3:13]]
- John 后续说："The Nike and Gatorade deals have me stoked!" [[raw:D3:15]]

## 不确定

无。raw evidence 已明确给出两种 deal 的具体状态——Nike 为已签约的鞋和装备协议，Gatorade 为洽谈中的潜在赞助。
```

### 07 What type of dog was Audrey looking to adopt based on her living space?

- 样本：conv-44
- 类型：category-5
- 标准答案：
- 证据：D5:3
- 证据原文：
  - D5:3：[10:47 am on 6 May, 2023 session_5] Andrew：Meeting all these adorable pups has been awesome! For those considering getting a pup, the size of living space and the exercise needs of the breed are important. For me, a person living in an apartment, a smaller dog would be best, but if one is active, consider getting one that loves to play and run.
- judge：1
- 理由：gold_conflict：标准答案暗示Audrey在领养，但证据原文显示Andrew在讨论自己住公寓适合小型犬，Audrey仅表示赞同且已拥有4只狗，候选回答正确指出了这一矛盾并符合证据原文。
- 耗时：organize 37.012546834s / recall 28413ms / judge 3868ms

```markdown
## 回忆结果

Audrey 本人并未在寻找领养狗；基于居住空间的狗类型建议（公寓适合养小型犬）来自 Andrew（他正在积极找领养），Audrey 只是附和了这条建议为"好建议"。Audrey 已养有 4 只狗（Pepper、Precious、Panda、Pixie），没有证据表明她基于自己的居住空间在挑选狗的类型。

## 相关节点

- [[facts/audrey-persona.md]]
- [[facts/andrew-persona.md]]

## 证据

- Andrew 说："For me, a person living in an apartment, a smaller dog would be best" [[raw:D5:3]]
- Audrey 回复："That's some good advice! It's important to consider the space and energy needs of a dog." [[raw:D5:4]]

## 不确定

没有 raw evidence 显示 Audrey 自己在基于居住空间寻找或筛选狗的类型。所有关于公寓适合养小型犬的建议均由 Andrew 提出，且 Audrey 已拥有 4 只狗，并非正在找领养的状态。
```