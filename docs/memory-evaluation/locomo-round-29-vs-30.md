# LoCoMo 报告对比

## 总览

- 基线：docs/memory-evaluation/locomo-round-29.md，90/100 90.00%
- 当前：docs/memory-evaluation/locomo-round-30.md，96/100 96.00%
- 变化：+6 题，+6.00 个百分点
- 修复：10
- 回归：4
- 当前失败：4

## 运行元数据

- 模型：deepseek-v4-flash -> deepseek-v4-flash
- sample_offset：0 -> 0
- sample_limit：10 -> 10
- qa_offset：10 -> 10
- qa_limit：10 -> 10

## 当前失败复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44,conv-48,conv-49,conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?|When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?|What\ does\ Calvin\ do\ to\ relax\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-current-failures.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类变化

- multi-hop：12/16 75.00% -> 16/16 100.00% (+25.00pp)
- open-domain：16/16 100.00% -> 15/16 93.75% (-6.25pp)
- single-hop：20/24 83.33% -> 23/24 95.83% (+12.50pp)
- temporal：42/44 95.45% -> 42/44 95.45% (+0.00pp)

## 已修复

- conv-26 / single-hop / Where has Melanie camped?
  - 切片题号：09
  - 标准答案：beach, mountains, forest
  - 理由：候选回答正确列出了Melanie露营的三个地点：mountains、beach、forest，与标准答案完全一致。
- conv-42 / single-hop / What is Joanna allergic to?
  - 切片题号：31
  - 标准答案：Most reptiles,animals with fur,cockroaches, dairy
  - 理由：候选回答列出了所有标准答案中的过敏原：大多数爬行动物、带毛动物、蟑螂和乳制品，与证据原文一致，正确回答了问题。
- conv-42 / multi-hop / What underlying condition might Joanna have based on her allergies?
  - 切片题号：32
  - 标准答案：asthma
  - 理由：候选回答正确推断出Joanna可能潜在的疾病是asthma（哮喘），与标准答案一致。虽然原始对话未明确提及，但问题要求基于过敏症推断，候选回答的推测合理且核心答案正确。
- conv-42 / temporal / When did Nate get purple hair?
  - 切片题号：35
  - 标准答案：The week before 15April, 2022.
  - 理由：候选回答明确给出了与标准答案一致的时间：2022年4月15日的前一周，且引用了证据原文中‘last week’和会话日期，时间维度回答正确。
- conv-43 / single-hop / What schools did John play basketball in and how many years was he with his team during high school?
  - 切片题号：47
  - 标准答案：Middle school, high school, and college and he was with his high school team for 4 years.
  - 理由：候选回答正确回答了John打篮球的学校阶段（middle school, high school, college）以及高中时期和队友相处4年，与标准答案和证据原文完全一致。
- conv-47 / temporal / How was John feeling on April 10, 2022?
  - 切片题号：61
  - 标准答案：seeking solitude
  - 理由：标准答案与证据原文冲突：证据原文中John表示“two days ago I wanted to be alone with nature”发生在4月18日，而非问题询问的4月10日。候选回答正确指出记忆图中无4月10日的记录，符合证据原文，故得分1。
- conv-47 / multi-hop / Was James feeling lonely before meeting Samantha?
  - 切片题号：68
  - 标准答案：Most likely yes, because he mentioned that the only creatures that gave him joy are dogs and he was actively trying to date.
  - 理由：候选回答基于证据原文指出没有直接证据证明James感到孤独，这与标准答案中声称的'most likely yes'存在冲突，因为证据原文并未提及'only dogs give joy'或'actively trying to date'。根据规则，证据原文与标准答案冲突时以证据原文为准，候选回答符合证据原文，故判score=1（gold_conflict）。
- conv-47 / multi-hop / What is the board game where you have to find the imposter that John mentions to James?
  - 切片题号：67
  - 标准答案：Mafia
  - 理由：候选回答给出了与标准答案一致的‘Mafia（黑手党）’，正确回答了问题。虽然证据原文未直接命名，但候选回答基于描述推断并给出了正确游戏名称，核心答案匹配。
- conv-48 / multi-hop / Why did Jolene sometimes put off doing yoga?
  - 切片题号：79
  - 标准答案：She's more interested in playing video games
  - 理由：候选回答正确指出Jolene推迟瑜伽是因为更想和伴侣玩主机游戏，与标准答案'playing video games'含义一致。
- conv-49 / single-hop / What motivates Evan to take care of his health?
  - 切片题号：86
  - 标准答案：family, fitness tracker, thirst for adventure on interesting hikes
  - 理由：候选回答中明确包含了标准答案中的三个核心动机：家人、健身手表（对应fitness tracker）、对趣味远足的冒险渴望。虽然还列出了其他动机（心悸事件、bonsai树、保持活跃），但这些额外信息不影响核心答案的正确性，且与证据原文一致。因此判定正确。

## 回归

- conv-44 / open-domain / What kind of pastries did Andrew and his girlfriend have at the cafe?
  - 切片题号：56
  - 标准答案：croissants, muffins, and tarts
  - 理由：候选回答错误地声称具体种类未在文字记录中提及，但证据原文D3:17明确列出了croissants, muffins, and tarts。候选回答的结论与标准答案和证据原文直接矛盾。
- conv-48 / temporal / When do Jolene and her partner plan to complete the game "Walking Dead"?
  - 切片题号：77
  - 标准答案：Saturday after 27 January, 2023
  - 理由：问题询问计划完成游戏的具体时间，标准答案为确定的“Saturday after 27 January, 2023”（即1月28日）。候选回答虽然提到了1月28日作为可能性之一，但同时给出了2月4日的另一种解释，并声明无法确定，没有给出明确唯一的答案，因此未正确回答问题。
- conv-49 / temporal / What significant event happened in Sam's life towards the end of summer 2023?
  - 切片题号：84
  - 标准答案：He fell in love with a Canadian woman
  - 理由：候选回答描述的是Sam的健康转型事件（节食、运动、减肥），而问题询问的是2023年夏末Sam生活中发生的重大事件，标准答案是他爱上了一名加拿大女子。候选回答完全未提及该事件，因此回答错误。
- conv-50 / single-hop / What does Calvin do to relax?
  - 切片题号：99
  - 标准答案：take long drives in his car, embrace nature, fixing cars
  - 理由：候选回答遗漏了标准答案中明确列出的放松方式之一“修理汽车”（fixing cars），而该方式在证据原文中有直接支持。虽然候选回答包含了长途驾驶和亲近自然两项，但缺少核心内容，不满足语义上包含全部标准答案的要求。

## 当前仍失败

- conv-44 / open-domain / What kind of pastries did Andrew and his girlfriend have at the cafe?
  - 切片题号：56
  - 标准答案：croissants, muffins, and tarts
  - 理由：候选回答错误地声称具体种类未在文字记录中提及，但证据原文D3:17明确列出了croissants, muffins, and tarts。候选回答的结论与标准答案和证据原文直接矛盾。
- conv-48 / temporal / When do Jolene and her partner plan to complete the game "Walking Dead"?
  - 切片题号：77
  - 标准答案：Saturday after 27 January, 2023
  - 理由：问题询问计划完成游戏的具体时间，标准答案为确定的“Saturday after 27 January, 2023”（即1月28日）。候选回答虽然提到了1月28日作为可能性之一，但同时给出了2月4日的另一种解释，并声明无法确定，没有给出明确唯一的答案，因此未正确回答问题。
- conv-49 / temporal / What significant event happened in Sam's life towards the end of summer 2023?
  - 切片题号：84
  - 标准答案：He fell in love with a Canadian woman
  - 理由：候选回答描述的是Sam的健康转型事件（节食、运动、减肥），而问题询问的是2023年夏末Sam生活中发生的重大事件，标准答案是他爱上了一名加拿大女子。候选回答完全未提及该事件，因此回答错误。
- conv-50 / single-hop / What does Calvin do to relax?
  - 切片题号：99
  - 标准答案：take long drives in his car, embrace nature, fixing cars
  - 理由：候选回答遗漏了标准答案中明确列出的放松方式之一“修理汽车”（fixing cars），而该方式在证据原文中有直接支持。虽然候选回答包含了长途驾驶和亲近自然两项，但缺少核心内容，不满足语义上包含全部标准答案的要求。
