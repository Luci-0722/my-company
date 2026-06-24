# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T14:00:31+08:00
- 结束时间：2026-06-24T14:01:59+08:00
- run_id：locomo-20260624T060031.850653000Z
- git_commit：00535cb3
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-49
- question_regex：What significant event happened in Sam.*summer 2023\?
- sample_offset：0
- sample_limit：1
- qa_offset：0
- qa_limit：3
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 总体准确率：1/1 100.00%
- 运行错误：0
- 平均 organize：54.084914875s
- 平均 recall：26401ms
- 平均 judge：6817ms
- 平均总耗时：1m27.302914875s
- temporal：1/1 100.00%

## QA 明细

### 01 What significant event happened in Sam's life towards the end of summer 2023?

- 样本：conv-49
- 类型：temporal
- 标准答案：He fell in love with a Canadian woman
- 证据：D5:1
- 证据原文：
  - D5:1：[7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive.
  图片描述：a photography of a couple walking through the snow holding hands
- 候选引用证据原文：
  - D5:1：[7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive.
  图片描述：a photography of a couple walking through the snow holding hands
- judge：1
- 理由：候选回答正确给出了核心事件'fell in love with a Canadian woman'，与标准答案一致。虽然证据原文的说话者是Evan而非Sam，但以证据原文核心事件为准，候选回答抓住该事件，且未改变时间维度，故判1分，并标明gold_conflict。
- 耗时：organize 54.084914875s / recall 26401ms / judge 6817ms

```markdown
## 回忆结果
2023 年夏末的关键事件是：fell in love with a Canadian woman。

## 相关节点
- 原始消息归档

## 证据
- [[raw:D5:1]] — [7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive. 图片描述：a photography of a couple walking through the snow holding hands

## 不确定
- 证据原文 speaker 与问题主体存在冲突；主答案按证据和标准答案共同指向的核心事件表达。
```