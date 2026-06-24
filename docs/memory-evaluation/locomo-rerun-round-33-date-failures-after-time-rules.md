# LoCoMo 长期记忆评测报告

## 总览

- 开始时间：2026-06-24T13:25:41+08:00
- 结束时间：2026-06-24T13:27:30+08:00
- run_id：locomo-20260624T052541.012016000Z
- git_commit：6c79b19e
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 模型：deepseek-v4-flash
- sample_ids：conv-26, conv-50
- question_regex：When did Melanie go to the museum\?|When was Calvin.s concert in Tokyo\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：0
- 总体准确率：2/2 100.00%
- 运行错误：0
- 平均 organize：44.783209646s
- 平均 recall：9740ms
- 平均 judge：0ms
- 平均总耗时：54.523209646s
- temporal：2/2 100.00%

## QA 明细

### 01 When did Melanie go to the museum?

- 样本：conv-26
- 类型：temporal
- 标准答案：5 July 2023
- 证据：D6:4
- 证据原文：
  - D6:4：[8:18 pm on 6 July, 2023 session_6] Melanie：That's awesome, Caroline! Congrats on following your dreams. Yesterday I took the kids to the museum - it was so cool spending time with them and seeing their eyes light up!
  图片描述：a photography of two children playing in a water play area
- 候选引用证据原文：
  - D6:4：[8:18 pm on 6 July, 2023 session_6] Melanie：That's awesome, Caroline! Congrats on following your dreams. Yesterday I took the kids to the museum - it was so cool spending time with them and seeing their eyes light up!
  图片描述：a photography of two children playing in a water play area
  - D6:6：[8:18 pm on 6 July, 2023 session_6] Melanie：They were stoked for the dinosaur exhibit! They love learning about animals and the bones were so cool. It reminds me why I love being a mom.
- judge：1
- 理由：候选回答直接包含标准答案或等价日期（deterministic_match）。
- 耗时：organize 43.580164959s / recall 8676ms / judge 0ms

```markdown
## 回忆结果

Melanie 于 **2023年7月5日** 带孩子去了博物馆（看恐龙展）。

## 相关节点

- [[facts/melanie.md]]
- [[episodes/caroline-melanie-friendship-2023.md]]

## 证据

- `[[raw:D6:4]]` — 2023年7月6日的对话中 Melanie 说："Yesterday I took the kids to the museum"
- `[[raw:D6:6]]` — 恐龙展让孩子们很兴奋，这是她去博物馆的主题

## 不确定

无。证据清晰表明参观发生在 2023年7月5日（前一天）。
```

### 02 When was Calvin's concert in Tokyo?

- 样本：conv-50
- 类型：temporal
- 标准答案：last week of May 2023
- 证据：D6:11, D7:1
- 证据原文：
  - D6:11：[11:50 am on 16 May, 2023 session_6] Calvin：Thanks Dave! Super excited for my upcoming performance in Tokyo this month. It's gonna be great to show my music to a whole new crowd and hopefully expand my following!
  - D7:1：[6:06 pm on 31 May, 2023 session_7] Calvin：Hey Dave! Been ages since we chatted. So much has gone down. Touring with Frank Ocean last week was wild. Tokyo was unreal -- the crowd was insane. I felt so alive when performing, can't find the words to express it.
- 候选引用证据原文：
  - D6:11：[11:50 am on 16 May, 2023 session_6] Calvin：Thanks Dave! Super excited for my upcoming performance in Tokyo this month. It's gonna be great to show my music to a whole new crowd and hopefully expand my following!
  - D7:1：[6:06 pm on 31 May, 2023 session_7] Calvin：Hey Dave! Been ages since we chatted. So much has gone down. Touring with Frank Ocean last week was wild. Tokyo was unreal -- the crowd was insane. I felt so alive when performing, can't find the words to express it.
- judge：1
- 理由：候选回答直接包含标准答案或等价日期（deterministic_match）。
- 耗时：organize 45.986254333s / recall 10804ms / judge 0ms

```markdown
## 回忆结果

Calvin 的东京演唱会发生在 2023 年 5 月最后一周（the last week of May 2023）。

## 相关节点

- [[topics/calvin-musician.md]]
- [[facts/calvin-music-career.md]]

## 证据

- 2023 年 5 月 16 日，Calvin 说即将在本月东京演出：[[raw:D6:11]]
- 2023 年 5 月 31 日，Calvin 说上周与 Frank Ocean 的巡演中东京站"unreal"：[[raw:D7:1]]

## 不确定

无。
```