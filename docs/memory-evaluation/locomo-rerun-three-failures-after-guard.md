# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T10:07:48+08:00
- 结束时间：2026-06-24T10:11:15+08:00
- run_id：locomo-20260624T020748.084227000Z
- git_commit：1a039f99
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-44, conv-48, conv-49
- question_regex：^(What kind of pastries did Andrew and his girlfriend have at the cafe\?|When do Jolene and her partner plan to complete the game "Walking Dead"\?|What significant event happened in Sam's life towards the end of summer 2023\?)$
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 总体准确率：3/3 100.00%
- 运行错误：0
- 平均 organize：50.147056694s
- 平均 recall：15193ms
- 平均 judge：3718ms
- 平均总耗时：1m9.059056694s
- open-domain：1/1 100.00%
- temporal：2/2 100.00%

## QA 明细

### 01 What kind of pastries did Andrew and his girlfriend have at the cafe?

- 样本：conv-44
- 类型：open-domain
- 标准答案：croissants, muffins, and tarts
- 证据：D3:17
- 证据原文：
  - D3:17：[4:19 pm on 16 April, 2023 session_3] Andrew：They taste great too! We had some delicious croissants, muffins, and tarts! It was amazing!
- judge：1
- 理由：候选回答正确列出了标准答案中的三种糕点：croissants、muffins、tarts，且与证据原文一致。
- 耗时：organize 44.228522625s / recall 5278ms / judge 1754ms

```markdown
## 回忆结果

Andrew 和女朋友在咖啡馆享用的是 **croissants（牛角包/可颂）、muffins（玛芬蛋糕）和 tarts（水果挞）**。

## 相关节点

- `episodes/audrey-andrew-conversations-2023.md`
- `facts/andrew-profile.md`

## 证据

- `[[raw:D3:17]]` — Andrew: "They taste great too! We had some delicious croissants, muffins, and tarts! It was amazing!"

## 不确定

无。原始消息已明确列出具体糕点种类。
```

### 02 When do Jolene and her partner plan to complete the game "Walking Dead"?

- 样本：conv-48
- 类型：temporal
- 标准答案：Saturday after 27 January, 2023
- 证据：D2:30
- 证据原文：
  - D2:30：[9:49 am on 27 January, 2023 session_2] Jolene：We are planning to play "Walking Dead" next Saturday.
- judge：1
- 理由：候选回答正确给出了计划日期为2023年1月28日（Saturday after 27 January, 2023），与标准答案一致。虽然问题用词“complete”与证据中的“play”有细微差别，但候选回答已说明假设且时间核心正确，因此判定为正确回答。
- 耗时：organize 56.798777375s / recall 17627ms / judge 5563ms

```markdown
## 回忆结果

Jolene 在 2023 年 1 月 27 日（周五）的对话中表示，她和伴侣计划 **next Saturday** 玩《Walking Dead》。按说话日期（2023年1月27日，周五）之后最近的 Saturday 计算，计划游玩日期为 **2023年1月28日（Saturday, 28 January, 2023）**。

## 相关节点

- `facts/jolene-profile.md` — 记录 Jolene 与伴侣计划下周六玩《Walking Dead》
- `topics/people.md` — 提及 Jolene 和伴侣一起玩主机游戏，计划玩《Walking Dead》

## 证据

- [[raw:D2:30]] — Jolene 在 2023 年 1 月 27 日 session 2 中说："We are planning to play 'Walking Dead' next Saturday."

## 不确定

- 证据只提到计划 **play**（玩）《Walking Dead》，未明确提及何时 **complete**（通关/完成）该游戏。假设计划玩与计划完成指向同一日期。后续会话（session 3 至 session 5）中未发现已玩或已完成的确认记录。
```

### 03 What significant event happened in Sam's life towards the end of summer 2023?

- 样本：conv-49
- 类型：temporal
- 标准答案：He fell in love with a Canadian woman
- 证据：D5:1
- 证据原文：
  - D5:1：[7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive.
  图片描述：a photography of a couple walking through the snow holding hands
- judge：1
- 理由：候选回答正确抓住了证据原文的核心事件（Evan在加拿大遇到并爱上一位加拿大女性），与问题询问的‘重大事件’一致，但标准答案将事件归因于Sam，存在主体冲突，已按规则判1分并注明gold_conflict。
- 耗时：organize 49.413870083s / recall 22676ms / judge 3838ms

```markdown
## 回忆结果
2023 年夏末的关键事件是：Evan 在加拿大旅行时遇到一位 Canadian woman，并 fell in love/met a Canadian woman。该事件是 Sam 与 Evan 对话中夏末最强的关系/人生事件线索。

## 相关节点
- 原始消息归档

## 证据
- [[raw:D5:1]] — [7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive. 图片描述：a photography of a couple walking through the snow holding hands

## 不确定
- 该 LoCoMo 问题的标准答案把事件归到 Sam，但证据原文 speaker 是 Evan；这里按证据原文保留主体冲突。
```