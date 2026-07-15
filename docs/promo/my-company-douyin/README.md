# My Company 抖音宣传片

本目录保存宣传片旁白脚本和经过裁切的真实操作录屏。成片规格为 1080×1920、30fps、H.264/AAC，主体画面来自浏览器实录，手机端画面使用截图推进动画。

`clips/` 中包含办公室角色走动、团队总览切换、岗位配置、团队模板和技能市场等录屏片段，保证宣传片可以重复渲染，不依赖本地临时录制目录。

## 生成旁白

旁白生成器直接读取当前项目使用的 `~/.nocode/config.yaml`，复用语音设置中的阿里百炼模型、音色、语言和朗读指令，不会打印 API Key。

```bash
go run ./scripts/generate_douyin_narration.go
```

旁白默认生成到被 Git 忽略的 `tmp/douyin-promo/voice/`。

## 渲染成片

```bash
bash ./scripts/render_douyin_promo.sh
```

默认会把百炼旁白加速到 `1.15x`，并按短视频响度做归一化。最终视频与封面输出到：

```text
docs/promo/my-company-douyin.mp4
docs/promo/my-company-douyin-cover.png
```
