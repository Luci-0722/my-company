# LoCoMo Standard QA 评测报告

## 总览

- 开始时间：2026-06-25T15:16:13+08:00
- 结束时间：2026-06-25T15:17:13+08:00
- run_id：locomo-20260625T071613.396508000Z
- git_commit：d18c5028
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- 协议：LoCoMo-QA answer prediction，主指标为 normalized exact match 和 token F1；不使用 LLM judge。
- 模型：deepseek-v4-flash
- sample_ids：conv-50
- question_regex：What did Calvin receive as a gift from another artist\?
- sample_offset：0
- sample_limit：0
- qa_offset：0
- qa_limit：0
- message_limit：0
- min_f1_percent：0
- min_em_percent：0
- exact_match：0/1 0.00%
- token_f1：22.22%
- 运行错误：0
- 平均 organize：52.645523166s
- 平均 recall：7210ms
- open-domain：EM 0/1 0.00% / F1 22.22% / recall 7210ms / organize 52.645523166s

## QA 明细

### 01 What did Calvin receive as a gift from another artist?

- 样本：conv-50
- 类型：open-domain
- 标准答案：a gold necklace with a diamond pendant
- 预测答案：Calvin 从另一位艺术家那里收到了一条 **necklace（项链）**。
- exact_match：false
- token_f1：0.2222
- 证据：D4:26
- 证据原文：
  - D4:26：[6:24 pm on 1 May, 2023 session_4] Calvin：Thanks, Dave! I got it from another artist as a gift - it's a great reminder of why I keep hustling as a musician!
- 耗时：organize 52.645523166s / recall 7210ms

```markdown
## 回忆结果

Calvin 从另一位艺术家那里收到了一条 **necklace（项链）**。

## 相关节点

- facts/calvin-profile.md
- topics/relationships.md

## 证据

- [[raw:D4:25]] — Dave: "Wow, that's a great necklace! Where did you get it?"
- [[raw:D4:26]] — Calvin: "Thanks, Dave! I got it from another artist as a gift - it's a great reminder of why I keep hustling as a musician!"

## 不确定

无。
```