# 人物形象资产清单

> 由 `web/scripts/qa-character-assets.mjs` 自动生成。

## 口径

- 每个形象必须有 1 张精致图：`character-bases/<appearance>.png`。
- 每个形象必须有角色动作精灵：`standing / idle / working / drowsy / scolded / walk-n / walk-s / walk-w`。
- `walk-e` 继续复用 `walk-w` 镜像，不单独存帧。
- 普通员工 `style-*` 额外要求工位坐姿状态：`idle / working / thinking / sleeping / loafing / coffee / daze / tidying`。
- `portrait:copied-standing` 只约束本轮新增的董事长和秘书形象；普通员工旧形象当前按已有资产接受。

## 总览

| 形象 | 角色 | 精致图 | 角色动作 | 工位状态 | 备注 |
| --- | --- | --- | --- | --- | --- |
| assistant-01 | executive_assistant | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| assistant-02 | executive_assistant | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| assistant-03 | executive_assistant | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| assistant-04 | executive_assistant | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| assistant-05 | executive_assistant | independent | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| assistant-06 | executive_assistant | independent | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| assistant-07 | executive_assistant | independent | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| chairman-01 | chairman | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| chairman-02 | chairman | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| chairman-03 | chairman | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| chairman-04 | chairman | independent | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| chairman-05 | chairman | independent | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| chairman-06 | chairman | independent | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | - | OK |
| style-01 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-02 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-03 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-04 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-05 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-06 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-07 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
| style-08 | employee | copied-standing | standing:1<br>idle:4<br>working:4<br>drowsy:4<br>scolded:4<br>walk-s:6<br>walk-w:6<br>walk-n:6 | idle:1<br>working:5<br>thinking:1<br>sleeping:5<br>loafing:5<br>coffee:4<br>daze:4<br>tidying:4 | OK |
