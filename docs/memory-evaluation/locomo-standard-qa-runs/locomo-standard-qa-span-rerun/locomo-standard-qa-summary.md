# LoCoMo Standard QA JSONL 汇总

## 总览

- 总题数：8
- exact_match：5/8 62.50%
- token_f1：75.45%
- 运行错误：0
- run_id：locomo-20260625T104418.470647000Z
- git_commit：88becb6f
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- model：deepseek-v4-flash

## 分类指标

- multi-hop：EM 0/1 0.00% / F1 28.57%
- single-hop：EM 2/3 66.67% / F1 75.00%
- temporal：EM 3/4 75.00% / F1 87.50%

## 低分与失败样本

### 01 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 预测答案：counseling and mental health, and adoption
- exact_match：False
- token_f1：0.2500

### 02 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 预测答案：counseling and mental health
- exact_match：False
- token_f1：0.2857

### 03 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 预测答案：20 May 2023
- exact_match：False
- token_f1：0.5000
