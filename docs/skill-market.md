# 技能市场

技能市场用于从 ClawHub 采购 Agent Skill，并写入 NoCode 运行时已经支持的技能目录。

## 采购范围

- 项目级采购：写入当前项目的 `.nocode/skills/<skill-slug>`。只有使用该项目目录的员工能发现和调用这些技能。
- 公司级采购：写入用户主目录的 `~/.nocode/skills/<skill-slug>`。所有项目和员工都会自动拥有这些技能。

## 前端入口

设置页左侧在“团队模版”下方提供“技能市场”入口。页面默认展示 ClawHub 热门技能，也可以按关键字搜索。点击技能卡片上的“采购”后会打开确认弹窗，用户可以选择“采购到项目”或“采购到公司”。页面也提供“导入技能”入口，可上传本地 zip 包并选择导入到公司或项目。

技能市场页同时展示已有技能：

- 公司级：读取用户目录下的技能，对应 `~/.nocode/skills`。
- 项目级：按已有项目分组读取项目目录下的技能，对应 `<项目>/.nocode/skills`。
- 系统内置：展示随应用内置的技能，便于用户区分哪些技能不是采购得到的。

已有技能支持删除公司级和项目级技能。删除会移除对应的技能目录；系统内置技能由应用提供，不在页面上提供删除操作。

## 后端接口

- `GET /api/skill-market`：读取 ClawHub 热门技能。
- `GET /api/skill-market?query=<keyword>`：搜索 ClawHub 技能。
- `POST /api/skill-market/purchase`：采购技能到项目或公司目录。
- `POST /api/skills/import`：上传技能 zip 包并导入到项目或公司目录，使用 `multipart/form-data`，字段为 `file`、`scope`、`workspace_path`。
- `DELETE /api/skills`：删除公司级或项目级技能。

技能市场后端会实时请求 ClawHub HTTP API，不依赖用户机器安装 `node`、`npm` 或 `npx`。列表和搜索接口读取 ClawHub 当前数据，采购接口会实时下载技能 zip 包，校验压缩包路径安全和根目录 `SKILL.md` 后写入 `.nocode/skills`。所有 ClawHub 请求都会使用应用内“代理设置”中配置的公司网络代理；未配置时再使用系统环境变量代理。

手动导入使用上传 zip 包根目录 `SKILL.md` frontmatter 中的 `name` 作为技能目录名，不使用 zip 文件名推断。导入时会校验 `name` 是否为合法技能标识；如果目标目录已存在，接口会拒绝导入，不会自动覆盖已有技能。
