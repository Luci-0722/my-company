# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-30.md
- 总体准确率：96/100 96.00%
- 失败题数：4
- sample_offset：0
- sample_limit：10
- qa_offset：10
- qa_limit：10

## 失败模式

- 答案遗漏：2
  - 建议动作：扩展召回线索并强制补全清单项。
- 答案不收敛：1
  - 建议动作：强化答案收敛规则，避免输出多候选或不确定表达。
- 证据矛盾：1
  - 建议动作：优先精读正向 raw evidence，避免被概括记忆覆盖。

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-44,conv-50,conv-48,conv-49
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?|What\ does\ Calvin\ do\ to\ relax\?|When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam's\ life\ towards\ the\ end\ of\ summer\ 2023\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44,conv-50,conv-48,conv-49 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?|What\ does\ Calvin\ do\ to\ relax\?|When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- open-domain：1
- single-hop：1
- temporal：2

## 分类复测命令

### open-domain

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-open-domain.md \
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
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ does\ Calvin\ do\ to\ relax\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-single-hop.md \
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
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-48,conv-49 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-temporal.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## open-domain

- conv-44 / open-domain / What kind of pastries did Andrew and his girlfriend have at the cafe?
  - 切片题号：56
  - 标准答案：croissants, muffins, and tarts
  - 候选回忆：Andrew 和女友在一家城市咖啡馆享用了一些美味的糕点（pastries）。具体种类在文字记录中未单独点名，仅有随附的图片描述显示为一组 bakery display 糕点搭配咖啡。
  - 错误模式：证据矛盾
  - 建议动作：以证据原文为准重读 raw，禁止用概括记忆否定已出现的具体事实。
  - 理由：候选回答错误地声称具体种类未在文字记录中提及，但证据原文D3:17明确列出了croissants, muffins, and tarts。候选回答的结论与标准答案和证据原文直接矛盾。
  - 证据：D3:17

## single-hop

- conv-50 / single-hop / What does Calvin do to relax?
  - 切片题号：99
  - 标准答案：take long drives in his car, embrace nature, fixing cars
  - 候选回忆：Calvin 通过以下方式放松： 1. **长途驾驶跑车** — 享受风吹过和开阔道路的自由感，帮助理清思绪 2. **亲近自然 & 了解日本文化** — 认为大自然让人平静 3. **创作音乐 & 录音室 session** — 写新曲、参与录音室合作 4. **现场表演** — 在舞台上感到充满活力 5. **尝试不同音乐风格** — 为歌曲加入电子元素，探索新 genre 6. **将日本 mansion 改造为录音室** — 将其视为个人 sanctuary 7. **欣赏风景** — 分享日本小镇的山景
  - 错误模式：答案遗漏
  - 建议动作：读取命中 raw 的 adjacent_message_ids，并补全证据原文中的具体项。
  - 理由：候选回答遗漏了标准答案中明确列出的放松方式之一“修理汽车”（fixing cars），而该方式在证据原文中有直接支持。虽然候选回答包含了长途驾驶和亲近自然两项，但缺少核心内容，不满足语义上包含全部标准答案的要求。
  - 证据：D5:8, D5:10, D7:5

## temporal

- conv-48 / temporal / When do Jolene and her partner plan to complete the game "Walking Dead"?
  - 切片题号：77
  - 标准答案：Saturday after 27 January, 2023
  - 候选回忆：Jolene 在 2023 年 1 月 27 日（星期五）的对话中表示，她和伴侣计划在 **next Saturday（下周六）** 玩《Walking Dead》。从该说话日期推算，"next Saturday" 最可能指 **2023 年 1 月 28 日（星期六）**，但也可能指 **2023 年 2 月 4 日（星期六）**，取决于对"next Saturday"的语义理解。没有后续证据确认是否如期完成。
  - 错误模式：答案不收敛
  - 建议动作：按证据原文选择唯一答案，去掉未被问到的备选解释。
  - 理由：问题询问计划完成游戏的具体时间，标准答案为确定的“Saturday after 27 January, 2023”（即1月28日）。候选回答虽然提到了1月28日作为可能性之一，但同时给出了2月4日的另一种解释，并声明无法确定，没有给出明确唯一的答案，因此未正确回答问题。
  - 证据：D2:30
- conv-49 / temporal / What significant event happened in Sam's life towards the end of summer 2023?
  - 切片题号：84
  - 标准答案：He fell in love with a Canadian woman
  - 候选回忆：2023年夏末，Sam 经历了一次重要的健康转型。**2023年8月19日**，Sam 向好友 Evan 宣布自己开始节食和健康生活方式（"some big news: I'm on a diet and living healthier!"），并感受到明显改善——精力更充沛、饭后不再萎靡。**2023年8月27日**，他进一步启动了新的饮食+运动计划，称效果显著（"made a huge difference. I feel great!"）。**2023年9月11日**，Sam 上传了自己的减肥前后对比照（before and after body），希望以此激励他人做出更好的健康选择。
  - 错误模式：答案遗漏
  - 建议动作：扩大 raw 搜索词并逐条核对标准答案中的缺失项。
  - 理由：候选回答描述的是Sam的健康转型事件（节食、运动、减肥），而问题询问的是2023年夏末Sam生活中发生的重大事件，标准答案是他爱上了一名加拿大女子。候选回答完全未提及该事件，因此回答错误。
  - 证据：D5:1
