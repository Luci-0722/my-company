注释和文档使用中文。

## 开发约束

- 不做兼容性迁移代码；按新架构直接实现新代码。
- 不为旧配置、旧字段或旧行为添加自动迁移、兼容别名或兜底转换，除非用户明确要求。
- 每次完成一个独立修改后都需要提交一次，不要把多个已完成修改长期堆在工作区。

## 游戏内错误提示

- 游戏内用户可见的全局错误提示必须使用可关闭弹窗展示，不能直接显示成页面顶部或角落的错误横条。
- 弹窗内容必须使用面向用户的中文文案，不要把 `Error:` 前缀、后端内部错误名、绝对路径或调试细节原样展示给玩家。

## 像素办公室角色资产规范

- 角色、工位和老板席必须保持高质量像素插画风格，参考 `web/public/assets/office-sprites/office-character-style-reference.png`。
- 不要用程序色块直接拼人物，也不要在旧人物贴图上简单改色、叠眼镜、耳机等配饰来冒充不同角色。
- 新角色应优先通过独立绘制/生成的人物插图体现差异，包括发型轮廓、年龄感、性别气质、服装和表情；配饰只有在位置能稳定贴合时才使用。
- 员工角色要接近示例图里的可爱办公室像素小人：柔和边缘、细节丰富、头身比例统一、坐在办公桌前。
- “你/老板”必须使用区别于普通员工的独立老板形象和老板桌，不能复用普通员工工位后只加文字或牌子。
- 后续新增角色资产不要再生成多人合图后裁剪；每次只生成一张独立角色/工位 PNG，推荐 512x512 或 640x640 透明画布，主体居中，四周至少保留 30px 透明安全边距。
- 每张角色图入库前必须做边界校验：非透明像素不能贴到画布四边；如果头发、桌子、电脑主机或阴影距离边缘过近，重新生成或重绘，不要靠硬裁边修补。
- 状态图也按单张资产生成，例如 idle、thinking、working、sleeping 分别是独立 PNG；不要在已有人物脸上程序化涂抹眼睛或叠状态配饰来替代状态图。
- 禁止用“清理最左/最右若干像素”这种硬裁方式处理角色图，因为它容易削掉头发、桌边或电脑主机；只能移除明确孤立的杂点或重新生成标准单图。
- 同一角色形象的所有状态图必须保持同一个人，包括性别、发型、年龄感、服装和桌面摆件；状态变化只能改变姿态/表情/动作，不能换成通用人物图。
- 如果某个角色暂时缺少真实状态图，前端只能回落到该角色自己的 idle 图并叠加状态特效，不能回落到其他角色或通用状态图。
- 前端代码里的角色贴图必须按 `appearance + state` 选择，例如 `style-01-sleeping`；不要在状态判断里直接引用 `workstation-sleeping` 这类通用人物状态图。
- 不要用程序脚本在角色脸上画闭眼线、腮红线、汗滴或其他表情补丁；这种补丁很容易破坏脸部。缺少真实状态姿态时，保持原始人物图，只在 Phaser 场景层叠加 Zz、音符、气泡等非侵入特效。

## 发版本流程

发布版本前按下面顺序执行，除非用户明确要求跳过某一步：

1. 确认版本号
   - 检查 `web/package.json` 的 `version` 是否需要更新。
   - 如果用户要求发指定版本，先同步相关版本号，再继续构建。

2. 安装和构建前端
   - 首次或依赖变化时运行：
     ```bash
     npm --prefix web ci
     ```
   - 每次发布前都运行：
     ```bash
     npm --prefix web run build
     ```
   - `web/dist/` 是构建产物，默认不提交。

3. 运行后端测试
   - 优先使用 PATH 中的 `go`：
     ```bash
     go test ./...
     ```
   - 如果当前环境找不到 `go`，本机可使用：
     ```bash
     /Users/lucheng/sdk/go1.26.3/bin/go test ./...
     ```

4. 编译发布产物
   - 先确保前端已经构建完成，因为 Go 程序会内嵌 `web/dist`。
   - 本机命令行的 `nocode` 指向 `dist/darwin-arm64/nocode`，需要在命令行验证最新版本时，编译到这个位置，不要只编译到项目根目录的 `nocode`。
   - Windows x64：
     ```bash
     GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/windows-amd64/nocode.exe ./cmd/nocode
     ```
   - macOS Apple Silicon：
     ```bash
     GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/darwin-arm64/nocode ./cmd/nocode
     ```
   - 如果 PATH 中没有 `go`，把上面命令里的 `go` 替换为 `/Users/lucheng/sdk/go1.26.3/bin/go`。

5. 发布前检查
   - 再次确认 `go test ./...` 和 `npm --prefix web run build` 均通过。
   - 确认生成文件存在：
     ```text
     dist/windows-amd64/nocode.exe
     dist/darwin-arm64/nocode
     ```
   - 不要把 `dist/`、`web/dist/`、`web/node_modules/` 加入提交，除非用户明确要求。
