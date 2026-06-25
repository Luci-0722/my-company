# LoCoMo Standard QA JSONL 对比

## 总览

- before 总题数：8
- after 总题数：8
- 可对比题数：8
- before EM：5/8 62.50%
- after EM：5/8 62.50%
- before Token F1：72.32%
- after Token F1：79.17%
- EM delta：+0.00pp
- Token F1 delta：+6.85pp

## 分类对比

- multi-hop：EM 0/1 0.00% -> 0/1 0.00% / F1 28.57% -> 50.00%
- single-hop：EM 2/3 66.67% -> 2/3 66.67% / F1 66.67% -> 77.78%
- temporal：EM 3/4 75.00% -> 3/4 75.00% / F1 87.50% -> 87.50%

## 退化样本

### 01 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- before：EM True / F1 1.0000 / `transgender woman`
- after：EM False / F1 0.3333 / `a trans woman from Sweden`


## 改进样本

### 01 What did Caroline research?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Adoption agencies
- before：EM False / F1 0.0000 / `counseling and mental health`
- after：EM True / F1 1.0000 / `adoption agencies`

### 02 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- before：EM False / F1 0.2857 / `counseling and mental health`
- after：EM False / F1 0.5000 / `Psychology / mental health and counseling`
