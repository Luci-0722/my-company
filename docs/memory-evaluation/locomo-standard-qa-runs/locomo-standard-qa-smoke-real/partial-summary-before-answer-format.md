# LoCoMo Standard QA JSONL 汇总

## 总览

- 总题数：73
- exact_match：1/73 1.37%
- token_f1：25.38%
- 运行错误：0
- run_id：locomo-20260625T081507.509423000Z
- git_commit：21057278
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- model：deepseek-v4-flash

## 分类指标

- multi-hop：EM 0/9 0.00% / F1 30.92%
- single-hop：EM 0/29 0.00% / F1 22.02%
- temporal：EM 1/35 2.86% / F1 26.74%

## 低分与失败样本

### 01 How long has Melanie been practicing art?

- 样本：conv-26
- 类型：temporal
- 标准答案：Since 2016
- 预测答案：Melanie 在 2023 年 9 月 13 日时已经从事艺术 **7 年**。
- exact_match：False
- token_f1：0.0000

### 02 How many times has Melanie gone to the beach in 2023?

- 样本：conv-26
- 类型：single-hop
- 标准答案：2
- 预测答案：Melanie在2023年去过**1次**海滩（一次家庭海滩露营/海滩之旅，包含露营篝火、放风筝、堆沙堡等活动，发生在2023年7月上旬）。
- exact_match：False
- token_f1：0.0000

### 03 What are some changes Caroline has faced during her transition journey?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Changes to her body, losing unsupportive friends
- 预测答案：Caroline 在 transition 旅程中经历了：身体变化、部分朋友离开、心理健康挑战、职业方向转向心理咨询/心理健康、收养 journey、在学校公开演讲分享经历、遭遇宗教保守人士负面言论、通过艺术探索和接受自我。
- exact_match：False
- token_f1：0.0000

### 04 What do Melanie's kids like?

- 样本：conv-26
- 类型：single-hop
- 标准答案：dinosaurs, nature
- 预测答案：Melanie 的孩子们喜欢：恐龙和动物、陶艺、画画（尤其是自然主题）、露营/探索森林/徒步、海滩玩/放风筝、烤棉花糖和篝火故事、看流星雨、做志愿者。
- exact_match：False
- token_f1：0.0000

### 05 What does Melanie do with her family on hikes?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Roast marshmallows, tell stories
- 预测答案：Melanie 和家人一起在山里徒步、探索森林，欣赏山顶美景，用徒步连接自然和彼此。
- exact_match：False
- token_f1：0.0000

### 06 What has Melanie painted?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Horse, sunset, sunrise
- 预测答案：Melanie 画过湖上日出、马、向日葵和抽象蓝色画。
- exact_match：False
- token_f1：0.0000

### 07 What kind of art does Caroline make?

- 样本：conv-26
- 类型：single-hop
- 标准答案：abstract art
- 预测答案：Caroline 创作绘画（自画像、风景、抽象画、花、日落）和 stained glass 作品。
- exact_match：False
- token_f1：0.0000

### 08 What personality traits might Melanie say Caroline has?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Thoughtful, authentic, driven
- 预测答案：Kind, brave, strong, caring, and inspiring.
- exact_match：False
- token_f1：0.0000

### 09 What subject have Caroline and Melanie both painted?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Sunsets
- 预测答案：抽象画（abstract painting）。
- exact_match：False
- token_f1：0.0000

### 10 What symbols are important to Caroline?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Rainbow flag, transgender symbol
- 预测答案：祖母给的项链（象征 love, faith and strength）、彩虹图案（象征 togetherness 和庆祝差异）、歌曲 "Brave" by Sara Bareilles（象征勇气和坚持正义）、以及她画作中红蓝两色的使用（反思二元性别体系）。
- exact_match：False
- token_f1：0.0000

### 11 When did Caroline apply to adoption agencies?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week of 23 August 2023
- 预测答案：Caroline 在 2023年8月23日（或之前那一周）向收养机构提交了申请。
- exact_match：False
- token_f1：0.0000

### 12 When did Caroline encounter people on a hike and have a negative experience?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 25 August 2023
- 预测答案：2023年8月（2023年8月17日之前的某次徒步）。
- exact_match：False
- token_f1：0.0000

### 13 When did Melanie get hurt?

- 样本：conv-26
- 类型：temporal
- 标准答案：September 2023
- 预测答案：2023年9月（Melanie在2023年10月13日说"上月"受伤了）。
- exact_match：False
- token_f1：0.0000

### 14 When did Melanie go to the museum?

- 样本：conv-26
- 类型：temporal
- 标准答案：5 July 2023
- 预测答案：Melanie 在 2023年7月5日 去了博物馆。
- exact_match：False
- token_f1：0.0000

### 15 When did Melanie go to the pottery workshop?

- 样本：conv-26
- 类型：temporal
- 标准答案：The Friday before 15 July 2023
- 预测答案：2023年7月14日（星期五）。
- exact_match：False
- token_f1：0.0000

### 16 When did Melanie's family go on a roadtrip?

- 样本：conv-26
- 类型：temporal
- 标准答案：The weekend before 20 October 2023
- 预测答案：2023年10月14–15日那个周末（2023年10月20日前的周末）
- exact_match：False
- token_f1：0.0000

### 17 Who supports Caroline when she has a negative experience?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Her mentors, family, and friends
- 预测答案：Melanie supports Caroline when she has a negative experience.
- exact_match：False
- token_f1：0.0000

### 18 Would Melanie likely enjoy the song "The Four Seasons" by Vivaldi?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Yes; it's classical music
- 预测答案：是的，Melanie 很可能会喜欢维瓦尔第的《四季》。
- exact_match：False
- token_f1：0.0000

### 19 What events has Caroline participated in to help children?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Mentoring program, school speech
- 预测答案：Caroline 参与过以下帮助儿童的活动：在 **LGBTQ+ youth center 做志愿者**（包括 mentoring 一名 transgender teen）、**在学校演讲**分享 her transgender journey 并鼓励学生参与 LGBTQ+ 社区，以及通过 **收养机构申请、收养咨询会议和建议小组** 为帮助需要家庭的儿童做准备。
- exact_match：False
- token_f1：0.0714

### 20 When did Caroline go to a pride parade during the summer?

- 样本：conv-26
- 类型：temporal
- 标准答案：The week before 3 July 2023
- 预测答案：Caroline 在 2023 年夏天参加了两次 pride parade：一次是 2023 年 6 月最后一周（6 月底），另一次是 2023 年 8 月 11 日（星期五）。
- exact_match：False
- token_f1：0.0769

### 21 What LGBTQ+ events has Caroline participated in?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Pride parade, school speech, support group
- 预测答案：Caroline 参与了 LGBTQ 支持小组、学校演讲（分享 transgender journey）、LGBTQ+ pride parade、transgender conference、加入 "Connected LGBTQ Activists" 活动家团体、transgender poetry reading、在 LGBTQ+ youth center 做志愿者（mentor transgender teen）、组织 LGBTQ art show、参加 LGBTQ+ counseling workshop。
- exact_match：False
- token_f1：0.0930

### 22 When did Melanie run a charity race?

- 样本：conv-26
- 类型：temporal
- 标准答案：The sunday before 25 May 2023
- 预测答案：Melanie 在 **2023 年 5 月 20 日（星期六）** 参加了心理健康慈善跑（mental health charity race）。
- exact_match：False
- token_f1：0.1053

### 23 What activities has Melanie done with her family?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Pottery, painting, camping, museum, swimming, hiking
- 预测答案：Melanie 和家人一起进行了以下活动：露营（beach/forest/mountains，烤棉花糖、篝火故事）、hiking、去海滩放风筝、参观博物馆（恐龙展）、陶艺工坊（pottery workshop）、一起画画（nature-inspired）、在 homeless shelter 做志愿者、看 Perseid 流星雨、参加女儿生日音乐会（Matt Patterson）、公路旅行（Grand Canyon）。
- exact_match：False
- token_f1：0.1081

### 24 What fields would Caroline be likely to pursue in her educaton?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：Psychology, counseling certification
- 预测答案：Caroline would likely pursue **counseling / mental health**, with a focus on **LGBTQ+ / trans mental health**.
- exact_match：False
- token_f1：0.1176

### 25 When did Melanie's friend adopt a child?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 预测答案：Melanie 说她的一个朋友（buddy）在 2022 年（last year，相对于 2023 年 10 月 13 日的会话时间）领养了一个孩子。
- exact_match：False
- token_f1：0.1176

### 26 In what ways is Caroline participating in the LGBTQ community?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Joining activist group, going to pride parades, participating in an art show, mentoring program
- 预测答案：Caroline 通过以下方式参与 LGBTQ 社区：参加 LGBTQ 支持小组、在学校演讲分享 transgender journey 并鼓励学生参与、参加 pride parades、参加 transgender conference、参加 LGBTQ+ counseling workshop、加入 "Connected LGBTQ Activists" 活动家团体、在 LGBTQ+ youth center 做志愿者、mentor 一名 transgender teen、组织 LGBTQ art show、创作 LGBTQ 主题艺术（stained glass 彩虹旗 mural、身份主题画作）、参加 transgender poetry reading，以及计划从事服务 trans 人群的心理健康咨询工作。
- exact_match：False
- token_f1：0.1194

### 27 Would Caroline pursue writing as a career option?

- 样本：conv-26
- 类型：multi-hop
- 标准答案：LIkely no; though she likes reading, she wants to be a counselor
- 预测答案：No — Caroline 没有把写作作为职业选项来追求。她的职业方向明确是 counseling / mental health，希望通过帮助有相似经历的人来用自己的故事和 advocacy 支持 LGBTQ+ 社区。
- exact_match：False
- token_f1：0.1429

### 28 What is Caroline's identity?

- 样本：conv-26
- 类型：single-hop
- 标准答案：Transgender woman
- 预测答案：Caroline 是一名 crossgender female (transgender woman)，来自瑞典，约 28 岁，正在探索 counseling/mental health 职业方向，是 LGBTQ+ 倡导者和志愿者，艺术创作者（绘画、stained glass），正在收养 journey 中。
- exact_match：False
- token_f1：0.1481

### 29 When did Melanie sign up for a pottery class?

- 样本：conv-26
- 类型：temporal
- 标准答案：2 July 2023
- 预测答案：Melanie 在 **2023 年 7 月 2 日** 报名了陶艺课（2023 年 7 月 3 日她说 "I just signed up for a pottery class yesterday"）。
- exact_match：False
- token_f1：0.1538

### 30 When did Melanie read the book "nothing is impossible"?

- 样本：conv-26
- 类型：temporal
- 标准答案：2022
- 预测答案：Melanie 在 2022 年（last year，相对于 2023-07-12 会话）读了这本书。
- exact_match：False
- token_f1：0.1538
