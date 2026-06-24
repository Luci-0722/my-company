# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T12:12:37+08:00
- 结束时间：2026-06-24T12:13:54+08:00
- run_id：locomo-20260624T041237.466966000Z
- git_commit：3f0a4f73
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-42
- question_regex：What recipes has Nate made\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：0
- 总体准确率：1/1 100.00%
- 运行错误：0
- 平均 organize：54.133636042s
- 平均 recall：9798ms
- 平均 judge：12914ms
- 平均总耗时：1m16.845636042s
- single-hop：1/1 100.00%

## QA 明细

### 01 What recipes has Nate made?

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
  - D3:6：[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!
  - D3:12：[9:27 am on 7 February, 2022 session_3] Nate：Well I also made a dairy-free chocolate cake with berries on it the other day, maybe you would like that!
  - D4:3：[1:07 pm on 25 February, 2022 session_4] Nate：I whipped up some chocolate and vanilla swirl.
  图片描述：a photo of a person holding a chocolate and vanilla ice cream cone
- judge：1
- 理由：候选回答包含了标准答案中的椰奶冰淇淋和巧克力香草 swirl 冰淇淋，并额外引用了 D3:12 证据支持纯素巧克力莓果蛋糕。标准答案未包含该蛋糕，与证据原文冲突（gold_conflict），但候选回答符合证据原文，核心答案正确。
- 耗时：organize 54.133636042s / recall 9798ms / judge 12914ms

```markdown
## 回忆结果

Nate 制作过 3 种食谱：椰奶冰淇淋（coconut milk ice cream）、纯素巧克力莓果蛋糕（dairy-free chocolate cake with berries）、巧克力香草 swirl 冰淇淋（chocolate and vanilla swirl ice cream）。

## 相关节点

- [[facts/nate-profile.md]] — Nate 人物事实，厨艺与饮食偏好章节
- [[episodes/conv-locomo-01-nate-joanna-conversations.md]] — Session 3 & 4

## 证据

- **椰奶冰淇淋**：[9:27 am on 7 February, 2022 session_3] Nate 说自己做了椰奶冰淇淋，评价 rich and creamy，成为新宠零食。[[raw:D3:4]] [[raw:D3:6]]
- **纯素巧克力莓果蛋糕**：[9:27 am on 7 February, 2022 session_3] Nate 说还做了无乳巧克力蛋糕配莓果，邀请 Joanna 尝试。[[raw:D3:12]]
- **巧克力香草 swirl 冰淇淋**：[1:07 pm on 25 February, 2022 session_4] Nate 为朋友制作了巧克力香草 swirl 冰淇淋。[[raw:D4:3]]

## 不确定

无。三条证据均直接明确，无歧义。
```