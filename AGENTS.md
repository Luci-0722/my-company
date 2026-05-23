注释和文档使用中文。

## 开发约束

- 不做兼容性迁移代码；按新架构直接实现新代码。
- 不为旧配置、旧字段或旧行为添加自动迁移、兼容别名或兜底转换，除非用户明确要求。
- 每次完成一个独立修改后都需要提交一次，不要把多个已完成修改长期堆在工作区。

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
