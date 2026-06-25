# LoCoMo Standard QA JSONL 汇总

## 总览

- 总题数：8
- exact_match：1/8 12.50%
- token_f1：51.58%
- 运行错误：0
- run_id：locomo-20260625T084025.917335000Z
- git_commit：21057278
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- model：deepseek-v4-flash

## 分类指标

- multi-hop：EM 0/1 0.00% / F1 28.57%
- single-hop：EM 1/3 33.33% / F1 50.26%
- temporal：EM 0/4 0.00% / F1 58.33%

## 低分与失败样本

### 01 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 预测答案：transgender woman from Sweden, ~28, aspiring counselor focusing on LGBTQ+/mental health, LGBTQ+ advocate, applying to adopt a child
- exact_match：False
- token_f1：0.2000

### 02 When did Melanie paint a sunrise?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 预测答案：Melanie painted a lake sunrise last year (in 2022).
- exact_match：False
- token_f1：0.2222

### 03 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 预测答案：counseling and mental health
- exact_match：False
- token_f1：0.2857

### 04 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- 预测答案：Caroline researched adoption agencies and counseling and mental health career options.
- exact_match：False
- token_f1：0.3077

### 05 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 预测答案：Saturday, May 20, 2023
- exact_match：False
- token_f1：0.4444

### 06 When is Melanie planning on going camping?

- 样本：conv-26
- 类型：temporal
- 标准答案：June 2023
- 预测答案：next month (June 2023)
- exact_match：False
- token_f1：0.6667

### 07 When did Caroline go to the LGBTQ support group?

- 样本：conv-26
- 类型：temporal
- 标准答案：7 May 2023
- 预测答案：May 7, 2023
- exact_match：False
- token_f1：1.0000
