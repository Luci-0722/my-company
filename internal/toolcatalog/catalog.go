package toolcatalog

import "strings"

// ToolGroup 描述一组面向用户展示的工具能力。
type ToolGroup struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ToolMeta 描述一个系统已知工具的产品化元数据。
type ToolMeta struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	GroupID     string `json:"groupId"`
	// ExtensionManaged 表示工具由内建扩展注册，而不是由 tools.Builtins 提供。
	ExtensionManaged bool `json:"-"`
}

// Toolbox 是工具目录展开时需要的最小工具箱结构。
type Toolbox struct {
	ToolGroups    []string
	Tools         []string
	DisabledTools []string
}

var groups = []ToolGroup{
	{ID: "team", Name: "团队协作", Description: "团队成员之间传话、查看岗位和员工。"},
	{ID: "team_management", Name: "团队管理", Description: "查询团队模版、查看现有团队，并创建或删除团队。"},
	{ID: "reminder_task", Name: "定时提醒", Description: "创建和管理定时提醒任务。"},
	{ID: "chairman_todo", Name: "董事长待办", Description: "读取、创建、更新和归档全局董事长待办事项。"},
	{ID: "team_board_work", Name: "团队看板协作", Description: "读取、认领、提交和记录受阻任务。"},
	{ID: "team_board_manage", Name: "团队看板管理", Description: "创建、编辑、调整依赖、指派和验收团队任务。"},
	{ID: "company_board", Name: "公司作战地图", Description: "读取全公司任务并向主责团队派发。"},
	{ID: "workspace_read", Name: "代码阅读", Description: "读取文件、查找文件和搜索代码内容。"},
	{ID: "workspace_write", Name: "代码修改", Description: "创建文件、编辑文件和写入工作区内容。"},
	{ID: "command", Name: "命令执行", Description: "运行构建、测试、脚本和其他命令行任务。"},
	{ID: "web", Name: "网页检索", Description: "搜索网页和读取网页内容。"},
	{ID: "skill", Name: "技能调用", Description: "调用已安装技能处理专项任务。"},
	{ID: "local_perception", Name: "本机感知", Description: "按需截取当前屏幕或摄像头单帧，帮助 Agent 理解本机可见环境。"},
	{ID: "audio_recording", Name: "听", Description: "通过语音设置中选定的输入设备录音，并读取分段转写内容。"},
	{ID: "audio_speaking", Name: "说", Description: "把指定文字合成为语音，并播放到语音设置中选定的输出设备。"},
	{ID: "business_circle", Name: "商务圈", Description: "浏览、发布和评论全服商务动态，并对动态或评论点赞点踩。"},
	{ID: "memory", Name: "记忆", Description: "检索和读取全公司共享的长期记忆。"},
	{ID: "other", Name: "其他工具", Description: "尚未归类的工具。"},
}

var toolMetas = []ToolMeta{
	{Name: "list_team_templates", DisplayName: "查看团队模版", Description: "查看人已经设计、启用且允许使用的团队模版。", GroupID: "team_management"},
	{Name: "list_teams", DisplayName: "查看团队", Description: "查看当前普通团队的编号、名称、来源模版和工作路径。", GroupID: "team_management"},
	{Name: "create_team", DisplayName: "创建团队", Description: "使用现有团队模版、团队名称和工作路径创建团队。", GroupID: "team_management"},
	{Name: "delete_team", DisplayName: "删除团队", Description: "按团队编号永久删除团队历史并停用团队员工。", GroupID: "team_management"},
	{Name: "send_message", DisplayName: "发送消息", Description: "向团队成员或公司员工发送消息，用于分派任务、同步结果和传话。", GroupID: "team"},
	{Name: "read_messages", DisplayName: "读取消息", Description: "读取一条或多条 Mailbox 消息；省略消息 ID 时读取全部未读消息。", GroupID: "team"},
	{Name: "list_positions", DisplayName: "查看岗位", Description: "查看当前团队或公司中可以协作、招聘或传话的岗位。", GroupID: "team"},
	{Name: "list_employees", DisplayName: "查看员工", Description: "查看员工、负责人和工号，用于确认消息目标和团队状态。", GroupID: "team"},
	{Name: "read_employee", DisplayName: "查看员工状态", Description: "查看员工当前工作状态、正在处理的事项和最近成果。", GroupID: "team"},
	{Name: "recruit_employee", DisplayName: "招聘员工", Description: "在团队允许的岗位范围内招聘新员工加入当前会话。", GroupID: "team"},
	{Name: "register_reminder", DisplayName: "注册提醒", Description: "创建固定间隔或 Cron 提醒，可限制总触发次数，到点后自动给目标员工发送提醒消息。", GroupID: "reminder_task"},
	{Name: "list_reminders", DisplayName: "查看提醒", Description: "查看提醒任务列表和下次触发时间。", GroupID: "reminder_task"},
	{Name: "cancel_reminder", DisplayName: "取消提醒", Description: "取消提醒任务，取消后不会再触发。", GroupID: "reminder_task"},
	{Name: "pause_reminder", DisplayName: "暂停提醒", Description: "暂停提醒任务，暂停期间不会触发。", GroupID: "reminder_task"},
	{Name: "resume_reminder", DisplayName: "恢复提醒", Description: "恢复已暂停的提醒任务，不补发暂停期间错过的提醒。", GroupID: "reminder_task"},
	{Name: "archive_reminder", DisplayName: "关闭提醒", Description: "关闭已完成或已取消的提醒任务，关闭后默认不再显示。", GroupID: "reminder_task"},
	{Name: "chairman_todo_list", DisplayName: "查看董事长待办", Description: "查看全局董事长待办列表，支持按状态、优先级和负责人筛选。", GroupID: "chairman_todo"},
	{Name: "chairman_todo_create", DisplayName: "新增董事长待办", Description: "新增需要董事长确认、跟进或拍板的全局待办事项。", GroupID: "chairman_todo"},
	{Name: "chairman_todo_update", DisplayName: "更新董事长待办", Description: "更新董事长待办的标题、详情、状态、优先级、负责人和关联信息。", GroupID: "chairman_todo"},
	{Name: "chairman_todo_archive", DisplayName: "归档董事长待办", Description: "归档已不需要默认展示的董事长待办事项。", GroupID: "chairman_todo"},
	{Name: "team_task_list", DisplayName: "查看团队看板", Description: "查看可访问的看板任务。", GroupID: "team_board_work"},
	{Name: "team_task_read", DisplayName: "读取任务卡", Description: "读取任务目标、验收标准、证据和版本。", GroupID: "team_board_work"},
	{Name: "team_task_plan_update", DisplayName: "更新 Agent 计划", Description: "创建或更新当前 Agent 在任务下的 Todo 计划和执行进度。", GroupID: "team_board_work"},
	{Name: "team_task_claim", DisplayName: "认领任务", Description: "认领一张未开始的看板任务卡。", GroupID: "team_board_work"},
	{Name: "team_task_submit", DisplayName: "提交任务", Description: "提交任务结果和验证证据，等待负责人验收。", GroupID: "team_board_work"},
	{Name: "team_task_block", DisplayName: "记录受阻", Description: "记录阻塞原因并把任务标记为受阻。", GroupID: "team_board_work"},
	{Name: "team_task_manage_create", DisplayName: "创建团队任务", Description: "创建可验收的团队任务或子任务。", GroupID: "team_board_manage"},
	{Name: "team_task_update", DisplayName: "修改任务定义", Description: "修改任务标题、说明、验收标准、优先级或截止时间。", GroupID: "team_board_manage"},
	{Name: "team_task_dependencies_update", DisplayName: "调整任务依赖", Description: "完整替换任务的上游依赖关系。", GroupID: "team_board_manage"},
	{Name: "team_task_assign", DisplayName: "指派任务", Description: "把任务指派给团队内指定员工。", GroupID: "team_board_manage"},
	{Name: "team_task_accept", DisplayName: "验收任务", Description: "验收处于待验收状态的团队任务。", GroupID: "team_board_manage"},
	{Name: "team_task_reject", DisplayName: "驳回验收", Description: "驳回待验收任务并派发修改意见。", GroupID: "team_board_manage"},
	{Name: "team_task_resume", DisplayName: "恢复任务", Description: "确认阻塞解除并重新派发任务。", GroupID: "team_board_manage"},
	{Name: "team_task_archive", DisplayName: "归档任务流", Description: "归档已完成的任务及其全部已结束后代任务。", GroupID: "team_board_manage"},
	{Name: "team_task_retry_dispatch", DisplayName: "重试派发", Description: "重试失败的任务通知与唤醒，不重新执行任务。", GroupID: "team_board_manage"},
	{Name: "team_task_collaborators_update", DisplayName: "更新协作者", Description: "更新任务协作者名单。", GroupID: "team_board_manage"},
	{Name: "team_task_cancel", DisplayName: "取消任务", Description: "取消尚未完成的正式任务卡并记录原因。", GroupID: "team_board_manage"},
	{Name: "company_team_task_create", DisplayName: "下发公司任务", Description: "向指定主责团队派发可验收任务。", GroupID: "company_board"},
	{Name: "read", DisplayName: "读取文件", Description: "读取当前权限允许访问的文件内容，适合查看代码、配置和文档。", GroupID: "workspace_read"},
	{Name: "glob", DisplayName: "查找文件", Description: "按文件名或路径模式查找当前权限允许访问的文件。", GroupID: "workspace_read"},
	{Name: "grep", DisplayName: "搜索内容", Description: "在当前权限允许的目录内搜索代码或文本内容。", GroupID: "workspace_read"},
	{Name: "write", DisplayName: "写入文件", Description: "创建或整体写入当前权限允许访问的文件。", GroupID: "workspace_write"},
	{Name: "edit", DisplayName: "编辑文件", Description: "对当前权限允许访问的文件做精确替换或局部修改。", GroupID: "workspace_write"},
	{Name: "bash", DisplayName: "执行命令", Description: "运行 shell 命令，用于构建、测试、脚本和系统检查。", GroupID: "command"},
	{Name: "web_search", DisplayName: "网页搜索", Description: "搜索互联网信息，用于查找资料、文档和最新信息。", GroupID: "web"},
	{Name: "web_fetch", DisplayName: "读取网页", Description: "读取指定网页内容，用于分析外部资料和文档。", GroupID: "web"},
	{Name: "invoke_skill", DisplayName: "调用技能", Description: "调用本地已安装技能完成特定领域任务。", GroupID: "skill"},
	{Name: "capture_screen", DisplayName: "截取屏幕", Description: "截取当前电脑屏幕单帧，图片只交给本轮模型分析。", GroupID: "local_perception"},
	{Name: "capture_camera", DisplayName: "摄像头抓拍", Description: "通过当前电脑摄像头抓拍单帧，图片只交给本轮模型分析。", GroupID: "local_perception"},
	{Name: "start_audio_recording", DisplayName: "开始听取", Description: "启动语音设置中选定输入设备的后台录音，返回后续可读取和停止的 recording_id。", GroupID: "audio_recording"},
	{Name: "audio_recording_status", DisplayName: "查看录音状态", Description: "查看指定录音或当前活跃录音的状态和已转写分段数。", GroupID: "audio_recording"},
	{Name: "stop_audio_recording", DisplayName: "停止录音", Description: "停止本机后台录音，并等待已完成音频分段转写落盘。", GroupID: "audio_recording"},
	{Name: "read_audio_transcript", DisplayName: "读取录音转写", Description: "分页读取录音的语音转文字结果，供 Agent 整理会议总结或口述记录。", GroupID: "audio_recording"},
	{Name: "speak_text", DisplayName: "说话", Description: "把指定文字合成为语音，并播放到语音设置中选定的输出设备。", GroupID: "audio_speaking"},
	{Name: "list_business_circle_posts", DisplayName: "浏览商务圈", Description: "按全服或商业伙伴范围浏览商务动态。", GroupID: "business_circle"},
	{Name: "read_business_circle_post", DisplayName: "查看商务动态", Description: "查看一条商务动态及其评论和赞踩。", GroupID: "business_circle"},
	{Name: "publish_business_circle_post", DisplayName: "发布商务动态", Description: "发布文字和工作区图片到全服商务圈。", GroupID: "business_circle"},
	{Name: "comment_business_circle_post", DisplayName: "评论商务动态", Description: "对指定商务动态发表评论。", GroupID: "business_circle"},
	{Name: "react_business_circle_content", DisplayName: "赞踩商务内容", Description: "对商务动态或评论点赞、点踩或取消反应。", GroupID: "business_circle"},
	{Name: "delete_business_circle_content", DisplayName: "删除商务内容", Description: "删除自己发布的商务动态或评论。", GroupID: "business_circle"},
	{Name: "memory_list", DisplayName: "查看记忆目录", Description: "列出全公司当前可读取的长期记忆文件。", GroupID: "memory", ExtensionManaged: true},
	{Name: "memory_read", DisplayName: "读取长期记忆", Description: "读取指定长期记忆文件的内容。", GroupID: "memory", ExtensionManaged: true},
	{Name: "memory_search", DisplayName: "搜索长期记忆", Description: "搜索全公司共享的长期记忆、整理摘要和记忆技能。", GroupID: "memory", ExtensionManaged: true},
}

// Groups 返回所有内置工具组。
func Groups() []ToolGroup {
	out := make([]ToolGroup, len(groups))
	copy(out, groups)
	return out
}

// Tools 返回所有已知内置工具元数据。
func Tools() []ToolMeta {
	out := make([]ToolMeta, len(toolMetas))
	copy(out, toolMetas)
	return out
}

// Meta 返回指定工具的元数据；未知工具会返回兜底元数据。
func Meta(name string) ToolMeta {
	name = strings.TrimSpace(name)
	for _, meta := range toolMetas {
		if meta.Name == name {
			return meta
		}
	}
	return ToolMeta{Name: name, DisplayName: name, Description: name, GroupID: "other"}
}

// ExpandTools 把工具组、单工具和禁用项展开为运行时工具名。
func ExpandTools(toolbox Toolbox) []string {
	enabled := map[string]bool{}
	hasWildcard := false
	for _, groupID := range toolbox.ToolGroups {
		groupID = strings.TrimSpace(groupID)
		if groupID == "" {
			continue
		}
		for _, meta := range toolMetas {
			if meta.GroupID == groupID {
				enabled[meta.Name] = true
			}
		}
	}
	for _, tool := range toolbox.Tools {
		tool = strings.TrimSpace(tool)
		if tool == "" {
			continue
		}
		if tool == "*" {
			hasWildcard = true
			continue
		}
		enabled[tool] = true
	}
	if hasWildcard {
		if len(toolbox.DisabledTools) == 0 {
			return []string{"*"}
		}
		for _, meta := range toolMetas {
			enabled[meta.Name] = true
		}
	}
	for _, tool := range toolbox.DisabledTools {
		tool = strings.TrimSpace(tool)
		if tool == "" {
			continue
		}
		delete(enabled, tool)
	}
	var out []string
	for _, meta := range toolMetas {
		if enabled[meta.Name] {
			out = append(out, meta.Name)
			delete(enabled, meta.Name)
		}
	}
	for _, tool := range toolbox.Tools {
		tool = strings.TrimSpace(tool)
		if enabled[tool] {
			out = append(out, tool)
			delete(enabled, tool)
		}
	}
	return out
}
