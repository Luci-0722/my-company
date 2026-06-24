# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T10:19:03+08:00
- 结束时间：2026-06-24T10:20:32+08:00
- run_id：locomo-20260624T021903.826034000Z
- git_commit：5ef5fff8
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-50
- question_regex：What does Calvin do to relax\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：0
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 总体准确率：1/1 100.00%
- 运行错误：0
- 平均 organize：1m5.699899166s
- 平均 recall：19004ms
- 平均 judge：4013ms
- 平均总耗时：1m28.716899166s
- single-hop：1/1 100.00%

## QA 明细

### 01 What does Calvin do to relax?

- 样本：conv-50
- 类型：single-hop
- 标准答案：take long drives in his car, embrace nature, fixing cars
- 证据：D5:8, D5:10, D7:5
- 证据原文：
  - D5:8：[1:16 pm on 3 May, 2023 session_5] Calvin：Hey Dave, long drives in [this car] really help me relax. The feeling of the wind and the open road is so freeing. It helps me clear my head. What do you like to do to chill out?
  图片描述：a photo of a red sports car driving down a road
  - D5:10：[1:16 pm on 3 May, 2023 session_5] Calvin：Yea, I totally hear ya. Embracing nature has been really calming for me too. I've been loving getting to know Japanese culture. On the other hand, I'm stuck with my music at the moment, like my creativity's frozen or something. Any tips?
  - D7:5：[6:06 pm on 31 May, 2023 session_7] Calvin：Yeah, totally! Fixing cars really calms me down and gives me a real sense of achievement - like meditating. Do you have any hobbies that give you the same satisfaction?
- judge：1
- 理由：候选回答正确包含了标准答案中的三项放松方式：long drives、fixing cars、embracing nature，且与证据原文一致。额外添加的music creation不改变核心答案的正确性。
- 耗时：organize 1m5.699899166s / recall 19004ms / judge 4013ms

```markdown
## 回忆结果

Calvin 通过以下方式放松：

- **Long drives** — 在空旷道路上驾车，感受风和开阔路面，帮助清空思绪 [[raw:D5:8]]
- **Fixing/working on cars** — 修车让他平静下来，带来成就感，像冥想一样 [[raw:D7:5]] [[raw:D7:3]]；他也喜欢接手汽车项目来 chill out [[raw:D21:3]]
- **Embracing nature** — 亲近自然让他感到平静 [[raw:D5:10]]
- **Music creation** — 把音乐创作视为自己的"therapy"，通过音乐表达和疏导情绪 [[raw:D25:12]]

## 相关节点

- [[facts/calvin-musician.md]]
- [[current.md]]

## 证据

- [[raw:D5:8]] — "long drives in [this car] really help me relax. The feeling of the wind and the open road is so freeing. It helps me clear my head."
- [[raw:D7:5]] — "Fixing cars really calms me down and gives me a real sense of achievement - like meditating."
- [[raw:D7:3]] — "Working on cars helps me chill and clear my head."
- [[raw:D5:10]] — "Embracing nature has been really calming for me too."
- [[raw:D21:3]] — "I love working on it to chill out."（指汽车项目）
- [[raw:D25:12]] — "it's a way for me to express myself and work through my emotions. It's like my own form of therapy."

## 不确定

无。原始证据直接覆盖了 Calvin 的放松方式，回答完整。
```