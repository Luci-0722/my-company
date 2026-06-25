# LoCoMo Standard QA JSONL 汇总

## 总览

- 总题数：8
- exact_match：1/8 12.50%
- token_f1：65.65%
- 运行错误：0
- run_id：locomo-20260625T105105.544678000Z
- git_commit：7eb5e38d
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- model：deepseek-v4-flash

## 分类指标

- open-domain：EM 0/2 0.00% / F1 47.13%
- single-hop：EM 0/2 0.00% / F1 48.81%
- temporal：EM 1/4 25.00% / F1 83.33%

## 低分与失败样本

### 01 Why did Jon decide to start his dance studio?

- 样本：conv-30
- 类型：open-domain
- 标准答案：He lost his job and decided to start his own business to share his passion.
- 预测答案：He is passionate about dancing and wants to share the joy of dancing with others.
- exact_match：False
- token_f1：0.2759

### 02 When is Jon's group performing at a festival?

- 样本：conv-30
- 类型：temporal
- 标准答案：February, 2023
- 预测答案：February 2023 (sometime between January 20 and February 8, 2023)
- exact_match：False
- token_f1：0.3333

### 03 What do Jon and Gina both have in common?

- 样本：conv-30
- 类型：single-hop
- 标准答案：They lost their jobs and decided to start their own businesses.
- 预测答案：They both lost their jobs, love dancing, and became entrepreneurs.
- exact_match：False
- token_f1：0.4762

### 04 What Jon thinks the ideal dance studio should look like?

- 样本：conv-30
- 类型：single-hop
- 标准答案：By the water, with natural light and Marley flooring
- 预测答案：by the water with an ocean view, downtown, with great natural light, Marley flooring, good size with enough bounce for safe dancing
- exact_match：False
- token_f1：0.5000

### 05 How do Jon and Gina both like to destress?

- 样本：conv-30
- 类型：open-domain
- 标准答案：by dancing
- 预测答案：dancing
- exact_match：False
- token_f1：0.6667

### 06 When Jon has lost his job as a banker?

- 样本：conv-30
- 类型：temporal
- 标准答案：19 January, 2023
- 预测答案：January 19, 2023
- exact_match：False
- token_f1：1.0000

### 07 When did Gina launch an ad campaign for her store?

- 样本：conv-30
- 类型：temporal
- 标准答案：29 January, 2023
- 预测答案：January 29, 2023
- exact_match：False
- token_f1：1.0000
