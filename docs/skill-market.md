# 技能市场

技能市场用于从 ClawHub 采购 Agent Skill，并写入 NoCode 运行时已经支持的技能目录。

## 采购范围

- 项目级采购：写入当前项目的 `.nocode/skills/<skill-slug>`。只有使用该项目目录的员工能发现和调用这些技能。
- 公司级采购：写入用户主目录的 `~/.nocode/skills/<skill-slug>`。所有项目和员工都会自动拥有这些技能。

## 前端入口

设置页左侧在“团队模版”下方提供“技能市场”入口。页面默认展示 ClawHub 热门技能，也可以按关键字搜索。点击技能卡片上的“采购”后会打开确认弹窗，用户可以选择“采购到项目”或“采购到公司”。

技能市场页同时展示已有技能：

- 公司级：读取用户目录下的技能，对应 `~/.nocode/skills`。
- 项目级：按已有项目分组读取项目目录下的技能，对应 `<项目>/.nocode/skills`。
- 系统内置：展示随应用内置的技能，便于用户区分哪些技能不是采购得到的。

已有技能支持删除公司级和项目级技能。删除会移除对应的技能目录；系统内置技能由应用提供，不在页面上提供删除操作。

## 后端接口

- `GET /api/skill-market`：读取 ClawHub 热门技能。
- `GET /api/skill-market?query=<keyword>`：搜索 ClawHub 技能。
- `POST /api/skill-market/purchase`：采购技能到项目或公司目录。
- `DELETE /api/skills`：删除公司级或项目级技能。

采购接口会调用 `npx clawhub@latest` 安装技能，但安装路径由 NoCode 后端控制，确保落到 `.nocode/skills` 下，供现有技能发现逻辑直接扫描。
