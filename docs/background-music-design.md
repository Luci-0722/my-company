# 背景音乐设计

## 目标

为项目里的主要使用场景提供低干扰、可长时间循环的背景音乐。当前主方案改为播放真实音频文件：曲目来自 Kevin MacLeod / Incompetech，并通过 Wikimedia Commons 的可直连 MP3 地址加载。用户需要先点击右下角 BGM 按钮开启音乐，之后可以跟随场景自动换曲，也可以在右下角面板里手动切换曲目。

内置 Web Audio 合成器仍作为备用曲库保留。它只在用户手动选择备用曲目时播放，不再作为默认场景音乐。

## 真实音频曲库

| 默认场景 | 曲目名 | 作者 | 许可 | 音乐方向 |
| --- | --- | --- | --- | --- |
| 首次引导、聊天、设置 | Gymnopedie No. 1 | Kevin MacLeod | CC BY 3.0 | Satie 钢琴小品，节奏很慢，适合阅读、设置和夜间办公。 |
| 董事长办公室、终端 | Gymnopedie No. 2 | Kevin MacLeod | CC BY 3.0 | 更安静的古典钢琴循环，适合长时间停留。 |
| 审查 | Gymnopedie No. 3 | Kevin MacLeod | CC BY 3.0 | 朴素的钢琴旋律，适合审查 diff、整理文件和低干扰工作。 |
| 团队概览、员工管理 | Carefree | Kevin MacLeod | CC BY 3.0 | 明亮但不尖锐的轻快纯音乐。 |
| 项目办公室、项目文件 | Easy Lemon | Kevin MacLeod | CC BY 3.0 | 轻松、干净的办公室背景音乐。 |

## 音乐来源和署名

播放器面板会在曲目说明下方显示作者、许可、来源链接和署名文本。当前使用的署名文本如下：

- `"Gymnopedie No. 1" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License`
- `"Gymnopedie No. 2" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License`
- `"Gymnopedie No. 3" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License`
- `"Carefree" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License`
- `"Easy Lemon" Kevin MacLeod (incompetech.com) Licensed under Creative Commons: By Attribution 3.0 License`

来源页：

- `https://commons.wikimedia.org/wiki/File:Gymnopedie_No._1_(ISRC_USUAN1100787).mp3`
- `https://commons.wikimedia.org/wiki/File:Gymnopedie_No._2_(ISRC_USUAN1100786).mp3`
- `https://commons.wikimedia.org/wiki/File:Gymnopedie_No._3_(ISRC_USUAN1100785).mp3`
- `https://commons.wikimedia.org/wiki/File:Carefree_(ISRC_USUAN1400037).mp3`
- `https://commons.wikimedia.org/wiki/File:Easy_Lemon_(ISRC_USUAN1200076).mp3`

## 接入规则

- `sessionView === 'office'` 时根据会话类型区分董事长办公室和项目办公室。
- 工作台根据 `TeamHomeTab` 区分概览、聊天、审查、终端和项目文件。
- 设置页、员工管理页和首次引导页优先级高于办公室/工作台。
- 右下角面板支持上一首、下一首、下拉选择和“跟随当前场景”。
- 音乐开关、音量、手动曲目和是否跟随场景存入 `localStorage`，刷新后保持用户选择。
- 点击页面空白处会收起音乐面板，避免遮挡游戏画面。

## 备用合成曲库

备用曲库仍保留以下项目内置原创曲目：夏日走廊、夜色圆舞曲、像素拉格、低声聊天、审查夜曲、终端固定音型、雨后文件夹、设置摇篮曲、员工相册。

这些曲子只学习公开资料里可描述的钢琴写法，例如电影配乐式“简洁可唱主题 + 基础和弦伴奏 + 少量重复动机”、圆舞曲三拍子、夜曲琶音和公版 ragtime 的切分节奏；不得照抄仍受版权保护的旋律或谱面。

## 交互音效

界面音效使用浏览器 Web Audio 实时合成，不提交额外音频文件。当前覆盖四类短音：

- 进入办公室：返回办公室、回到办公室、进入办公室。
- 打开入口：办公室 dock、团队列表、团队聊天、团队管理、配置模型、创建团队等入口。
- 切换分类：团队主页、员工详情、记忆、技能市场和模型配置等 tab。
- 普通选择：其他按钮或链接。

音效只响应鼠标左键用户操作，不响应输入框、文本域、下拉框、禁用按钮和背景音乐面板，避免打字或调音乐时产生额外声音。
