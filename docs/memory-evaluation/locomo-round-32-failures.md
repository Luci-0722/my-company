# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-32.md
- 总体准确率：91/98 92.86%
- 失败题数：7
- run_id：locomo-20260624T032344.364379000Z
- git_commit：2cdd6dc0
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- sample_offset：0
- sample_limit：10
- qa_offset：10
- qa_limit：10
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 运行错误：0
- 平均 organize：46.136237419s
- 平均 recall：11433ms
- 平均 judge：2562ms
- 平均总耗时：1m0.132665991s

## 失败模式

- 其他：7
  - 建议动作：人工检查失败条目并补充更细的模式规则。

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-44,conv-30,conv-41,conv-42,conv-43,conv-26
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：What\ type\ of\ dog\ was\ Audrey\ looking\ to\ adopt\ based\ on\ her\ living\ space\?|What\ do\ the\ dancers\ in\ the\ photo\ represent\?|What\ type\ of\ workout\ class\ did\ Maria\ start\ doing\ in\ December\ 2023\?|What\ did\ Nate\ think\ of\ the\ coconut\ milk\ ice\ cream\ he\ made\?|What\ kind\ of\ deals\ did\ John\ sign\ with\ Nike\ and\ Gatorade\?|What\ recipes\ has\ Nate\ made\?|How\ long\ ago\ was\ Caroline's\ 18th\ birthday\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44,conv-30,conv-41,conv-42,conv-43,conv-26 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ type\ of\ dog\ was\ Audrey\ looking\ to\ adopt\ based\ on\ her\ living\ space\?|What\ do\ the\ dancers\ in\ the\ photo\ represent\?|What\ type\ of\ workout\ class\ did\ Maria\ start\ doing\ in\ December\ 2023\?|What\ did\ Nate\ think\ of\ the\ coconut\ milk\ ice\ cream\ he\ made\?|What\ kind\ of\ deals\ did\ John\ sign\ with\ Nike\ and\ Gatorade\?|What\ recipes\ has\ Nate\ made\?|How\ long\ ago\ was\ Caroline'"'"'s\ 18th\ birthday\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-32-failures-next.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- category-5：1
- open-domain：4
- single-hop：1
- temporal：1

## 分类复测命令

### category-5

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ type\ of\ dog\ was\ Audrey\ looking\ to\ adopt\ based\ on\ her\ living\ space\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-32-failures-next-category-5.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

### open-domain

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-30,conv-41,conv-42,conv-43 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ do\ the\ dancers\ in\ the\ photo\ represent\?|What\ type\ of\ workout\ class\ did\ Maria\ start\ doing\ in\ December\ 2023\?|What\ did\ Nate\ think\ of\ the\ coconut\ milk\ ice\ cream\ he\ made\?|What\ kind\ of\ deals\ did\ John\ sign\ with\ Nike\ and\ Gatorade\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-32-failures-next-open-domain.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

### single-hop

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-42 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ recipes\ has\ Nate\ made\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-32-failures-next-single-hop.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

### temporal

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-26 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='How\ long\ ago\ was\ Caroline'"'"'s\ 18th\ birthday\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-32-failures-next-temporal.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## category-5

- conv-44 / category-5 / What type of dog was Audrey looking to adopt based on her living space?
  - 切片题号：58
  - 证据原文：- D5:3：[10:47 am on 6 May, 2023 session_5] Andrew：Meeting all these adorable pups has been awesome! For those considering getting a pup, the size of living space and the exercise needs of the breed are important. For me, a person living in an apartment, a smaller dog would be best, but if one is active, consider getting one that loves to play and run.
  - 候选回忆：Audrey 并非正在"寻找领养"——她已经拥有 4 只狗，并在 Session 2（2023 年 4 月 2 日）新领养了一只名叫 Pixie 的小白狗。记忆中没有 Audrey 本人基于居住空间选择特定犬种的直接陈述；居住空间与犬种大小的关联建议是由 Andrew 提出的。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答没有直接回答Audrey基于居住空间想要领养什么类型的狗，而是指出没有直接证据，并纠正了问题预设。核心询问的“什么类型”未给出具体答案，因此判0。
  - 证据：D5:3

## open-domain

- conv-30 / open-domain / What do the dancers in the photo represent?
  - 切片题号：20
  - 标准答案：They are performing at the festival
  - 证据原文：- D1:25：[4:04 pm on 20 January, 2023 session_1] Gina：Wow, it looks awesome! Are they yours at the festival? They're so graceful!
  - 候选回忆：在对话的语境中，照片中的舞者（身穿芭蕾舞裙摆pose的女性）代表**自由和自我表达**——能够不顾他人眼光、无忧无虑地做自己。Jon 在分享该照片时说道："拥有自由、无顾虑地表达自己太重要了。舞蹈让我能逃离现实，做我自己。"
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答将舞者解释为“自由和自我表达”，而问题对应的证据原文（D1:25）明确提及“Are they yours at the festival?”，标准答案“They are performing at the festival”与证据一致。候选回答未抓住核心事件（节日表演），且引入了无关的象征意义，因此错误。
  - 证据：D1:25
- conv-41 / open-domain / What type of workout class did Maria start doing in December 2023?
  - 切片题号：22
  - 标准答案：aerial yoga
  - 证据原文：- D1:3：[11:01 am on 17 December, 2022 session_1] Maria：Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?
  - 候选回忆：在可用的记忆和原始消息中，没有找到 Maria 在 **2023 年 12 月** 开始任何 workout class 的记录。现有对话记录的时间范围为 2022 年 12 月 17 日至 2023 年 2 月 5 日，不覆盖 2023 年 12 月。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答未给出标准答案“aerial yoga”，而是声称没有2023年12月的记录，因此不符合问题所询问的维度。
  - 证据：D1:3
- conv-42 / open-domain / What did Nate think of the coconut milk ice cream he made?
  - 切片题号：40
  - 标准答案：Super good, rich and creamy
  - 证据原文：- D3:6：[9:27 am on 7 February, 2022 session_3] Nate：Super good! It was rich and creamy - might be my new favorite snack!
  - 候选回忆：Nate 觉得他做的椰子奶冰淇淋 **actually pretty good（实际上挺不错的）**，并为此感到自豪（proud of myself）。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答给出“actually pretty good”，与标准答案“Super good, rich and creamy”在评价强度上不一致，未正确包含标准答案的核心内容。
  - 证据：D3:6
- conv-43 / open-domain / What kind of deals did John sign with Nike and Gatorade?
  - 切片题号：49
  - 标准答案：basketball shoe and gear deal with Nike, potential sponsorship deal with Gatorade
  - 证据原文：- D3:13：[4:21 pm on 16 July, 2023 session_3] John：I just signed up Nike for a basketball shoe and gear deal. I'm also in talks with Gatorade about a potential sponsorship. It's pretty cool to be working with such big brands!
  - 候选回忆：John 与 **Nike** 签下的是 **篮球鞋和装备合作（basketball shoe and gear deal）**，与 **Gatorade** 签下的是 **赞助合作（sponsorship deal）**。两项均为品牌代言性质，John 将其统称为"deals（代言合作）"。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答错误陈述了与Gatorade的deal为已签下的赞助合作，而证据原文显示John仅处于谈判阶段（in talks about a potential sponsorship），与标准答案和证据不符。
  - 证据：D3:13

## single-hop

- conv-42 / single-hop / What recipes has Nate made?
  - 切片题号：34
  - 标准答案：coconut milk icecream, chocolate and vanilla swirl
  - 证据原文：- D3:4：[9:27 am on 7 February, 2022 session_3] Nate：Thanks, Joanna. Not much has changed for me, but I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself. 图片描述：a photo of a bowl of ice cream with a spoon in it - D4:3：[1:07 pm on 25 February, 2022 session_4] Nate：I whipped up some chocolate and vanilla swirl. 图片描述：a photo of a person holding a chocolate and vanilla ice cream cone
  - 候选回忆：Nate 制作过以下食谱： 1. **椰奶冰淇淋（coconut milk ice cream）** — 自己尝试制作，口感浓郁顺滑 2. **无奶巧克力莓果蛋糕（dairy-free chocolate cake with berries）** — 用无奶配方制作，蛋糕上放了莓果 3. **巧克力香草双旋冰淇淋（chocolate and vanilla swirl ice cream）** — 为朋友制作，朋友很喜欢 此外 Nate 表示有椰奶冰淇淋配方可分享，并喜欢尝试不同口味（巧克力、混合莓果等）。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答除了标准答案中的椰奶冰淇淋和巧克力香草双旋冰淇淋外，还额外列出了‘无奶巧克力莓果蛋糕’，该食谱在提供的证据原文中并未出现，属于错误信息，因此不符合正确答案的要求。
  - 证据：D3:4, D4:3

## temporal

- conv-26 / temporal / How long ago was Caroline's 18th birthday?
  - 切片题号：03
  - 标准答案：10 years ago
  - 证据原文：- D4:5：[10:37 am on 27 June, 2023 session_4] Caroline：Yep, Melanie! I've got some other stuff with sentimental value, like my hand-painted bowl. A friend made it for my 18th birthday ten years ago. The pattern and colors are awesome-- it reminds me of art and self-expression.
  - 候选回忆：Caroline 的 18 岁生日距今约 **13 年前**。她在 2023 年 6 月 27 日提到朋友在她 18 岁生日时送了一只手工彩绘碗，当时说是"十年前"的事。从当前日期（2026 年 6 月 24 日）推算，约 13 年前。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答给出的时间“13年前”与标准答案“10年前”不一致。虽然证据原文中Caroline在2023年说18岁生日是10年前，但问题未指定参考时间点，默认应以标准答案（与证据原文一致）为准。候选回答自行引用当前日期（2026年）重新计算，导致时间错误。
  - 证据：D4:5
