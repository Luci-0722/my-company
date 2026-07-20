package api

import (
	"fmt"
	"net/http"
)

// Routes 返回 API 路由。
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	s.registerCoreRoutes(mux)
	s.registerPermissionRoutes(mux)
	s.registerSettingsRoutes(mux)
	s.registerChannelRoutes(mux)
	s.registerCompatConversationRoutes(mux)
	s.registerMobileRoutes(mux)
	s.registerStaticRoutes(mux)
	return withRequestLogging(withCORS(mux))
}

// MobileRoutes 返回仅包含手机秘书 API 和头像白名单的远程入口。
func (s *Server) MobileRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/mobile/secretary", s.handleMobileSecretary)
	mux.HandleFunc("POST /api/mobile/secretary/messages", s.handleMobileSecretaryMessage)
	for style := 1; style <= 8; style++ {
		path := fmt.Sprintf("/assets/office-sprites/characters/style-%02d/standing/character-style-%02d-standing.png", style, style)
		mux.HandleFunc("GET "+path, s.handleMobileSecretaryAvatar)
	}
	for style := 1; style <= 7; style++ {
		path := fmt.Sprintf("/assets/office-sprites/characters/assistant-%02d/standing/character-assistant-%02d-standing.png", style, style)
		mux.HandleFunc("GET "+path, s.handleMobileSecretaryAvatar)
	}
	return withRequestLogging(withCORS(s.mobileAccess(mux)))
}

// registerMobileRoutes 注册受保护的移动端秘书 API。
func (s *Server) registerMobileRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/mobile/secretary", s.mobileAccess(http.HandlerFunc(s.handleMobileSecretary)))
	mux.Handle("POST /api/mobile/secretary/messages", s.mobileAccess(http.HandlerFunc(s.handleMobileSecretaryMessage)))
}

// registerCoreRoutes 注册新 Go runtime 的基础 API。
func (s *Server) registerCoreRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /v1/conversations", s.handleListConversations)
	mux.HandleFunc("GET /v1/employees", s.handleListEmployees)
	mux.HandleFunc("GET /v1/employees/", s.handleEmployeeAction)
	mux.HandleFunc("PATCH /v1/employees/", s.handleEmployeeAction)
	mux.HandleFunc("DELETE /v1/employees/", s.handleEmployeeAction)
	mux.HandleFunc("GET /v1/message-notices", s.handleListMessageNotices)
	mux.HandleFunc("GET /v1/message-notices/summary", s.handleMessageNoticeSummary)
	mux.HandleFunc("POST /v1/message-notices/read", s.handleMarkMessageNoticesRead)
	mux.HandleFunc("POST /v1/conversations", s.handleCreateConversation)
	mux.HandleFunc("GET /v1/conversations/", s.handleConversationAction)
	mux.HandleFunc("POST /v1/conversations/", s.handleConversationAction)
	mux.HandleFunc("POST /v1/runs", s.handleCreateRun)
	mux.HandleFunc("POST /v1/runs/", s.handleRunAction)
	mux.HandleFunc("GET /v1/runs/", s.handleRunAction)
}

// registerPermissionRoutes 注册权限审批 API。
func (s *Server) registerPermissionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/permissions", s.handleListPermissions)
	mux.HandleFunc("POST /v1/permissions/", s.handlePermissionAction)
	mux.HandleFunc("GET /api/permissions", s.handleListPermissions)
	mux.HandleFunc("POST /api/permissions/", s.handleCompatPermissionAction)
}

// registerSettingsRoutes 注册旧前端兼容设置 API。
func (s *Server) registerSettingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings/model", s.handleCompatModelSettings)
	mux.HandleFunc("PUT /api/settings/model", s.handleCompatSaveModelSettings)
	mux.HandleFunc("GET /api/settings/transcription", s.handleCompatTranscriptionSettings)
	mux.HandleFunc("PUT /api/settings/transcription", s.handleCompatSaveTranscriptionSettings)
	mux.HandleFunc("GET /api/settings/speech", s.handleCompatTextToSpeechSettings)
	mux.HandleFunc("PUT /api/settings/speech", s.handleCompatSaveTextToSpeechSettings)
	mux.HandleFunc("GET /api/audio/devices", s.handleAudioDevices)
	mux.HandleFunc("GET /api/settings/audio-routing", s.handleAudioRoutingSettings)
	mux.HandleFunc("PUT /api/settings/audio-routing", s.handleSaveAudioRoutingSettings)
	mux.HandleFunc("GET /api/settings/company", s.handleCompanySettings)
	mux.HandleFunc("PUT /api/settings/company", s.handleSaveCompanySettings)
	mux.HandleFunc("PATCH /api/settings/company/name", s.handleUpdateCompanyName)
	mux.HandleFunc("PATCH /api/settings/company/owner/appearance", s.handleUpdateCompanyOwnerAppearance)
	mux.HandleFunc("POST /api/settings/company/assistant/generate", s.handleGenerateAssistant)
	mux.HandleFunc("DELETE /api/settings/model/providers/", s.handleCompatDeleteModelProvider)
	mux.HandleFunc("GET /api/settings/proxy", s.handleCompatProxySettings)
	mux.HandleFunc("PUT /api/settings/proxy", s.handleCompatSaveProxySettings)
	mux.HandleFunc("GET /api/settings/mcp", s.handleCompatMcpSettings)
	mux.HandleFunc("PUT /api/settings/mcp", s.handleCompatSaveMcpSettings)
	mux.HandleFunc("GET /api/settings/agents", s.handleAgentSettings)
	mux.HandleFunc("GET /api/settings/agents/defaults", s.handleDefaultAgentSettings)
	mux.HandleFunc("PUT /api/settings/agents", s.handleSaveAgentSettings)
	mux.HandleFunc("GET /api/settings/teams", s.handleTeamSettings)
	mux.HandleFunc("GET /api/settings/teams/defaults", s.handleDefaultTeamSettings)
	mux.HandleFunc("PUT /api/settings/teams", s.handleSaveTeamSettings)
	mux.HandleFunc("GET /api/tools", s.handleToolOptions)
	mux.HandleFunc("GET /api/employees", s.handleListEmployees)
	mux.HandleFunc("GET /api/employees/", s.handleEmployeeAction)
	mux.HandleFunc("PATCH /api/employees/", s.handleEmployeeAction)
	mux.HandleFunc("DELETE /api/employees/", s.handleEmployeeAction)
	mux.HandleFunc("GET /api/message-notices", s.handleListMessageNotices)
	mux.HandleFunc("GET /api/message-notices/summary", s.handleMessageNoticeSummary)
	mux.HandleFunc("POST /api/message-notices/read", s.handleMarkMessageNoticesRead)
	mux.HandleFunc("GET /api/chairman-todos", s.handleListChairmanTodos)
	mux.HandleFunc("POST /api/chairman-todos", s.handleCreateChairmanTodo)
	mux.HandleFunc("PATCH /api/chairman-todos/", s.handleChairmanTodoAction)
	mux.HandleFunc("DELETE /api/chairman-todos/", s.handleChairmanTodoAction)
	mux.HandleFunc("GET /api/reminders", s.handleListReminders)
	mux.HandleFunc("POST /api/reminders/", s.handleReminderAction)
	mux.HandleFunc("GET /api/desktop-pet/overview", s.handleDesktopPetOverview)
	mux.HandleFunc("POST /api/desktop-pet/open", s.handleDesktopPetOpen)
	mux.HandleFunc("POST /api/desktop-pet/reply", s.handleDesktopPetReply)
	mux.HandleFunc("GET /api/desktop-pet/events", s.handleDesktopPetEvents)
	mux.HandleFunc("POST /api/audio/transcriptions", s.handleAudioTranscription)
	mux.HandleFunc("POST /api/settings/models/fetch", s.handleCompatFetchModels)
	mux.HandleFunc("GET /api/settings/models", s.handleCompatListModels)
	mux.HandleFunc("GET /api/skills", s.handleCompatSkills)
	mux.HandleFunc("DELETE /api/skills", s.handleDeleteSkill)
	mux.HandleFunc("POST /api/skills/import", s.handleImportSkill)
	mux.HandleFunc("GET /api/skill-market", s.handleSkillMarket)
	mux.HandleFunc("POST /api/skill-market/purchase", s.handlePurchaseSkill)
	mux.HandleFunc("GET /api/workspace-options", s.handleCompatWorkspaceOptions)
	mux.HandleFunc("POST /api/workspace-options/pick-directory", s.handleCompatPickWorkspace)
	mux.HandleFunc("GET /api/project-status", s.handleCompatProjectStatus)
	mux.HandleFunc("GET /api/project-files", s.handleCompatProjectFiles)
	mux.HandleFunc("POST /api/project-files", s.handleCompatCreateProjectFile)
	mux.HandleFunc("PUT /api/project-files", s.handleCompatSaveProjectFile)
	mux.HandleFunc("DELETE /api/project-files", s.handleCompatDeleteProjectFile)
	mux.HandleFunc("POST /api/project-terminal/run", s.handleCompatProjectTerminalRun)
	mux.HandleFunc("POST /api/project-terminal/stream", s.handleCompatProjectTerminalStream)
}

// registerChannelRoutes 注册渠道相关兼容 API。
func (s *Server) registerChannelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/channels", s.handleCompatChannels)
	mux.HandleFunc("POST /api/channels/weixin/connect", s.handleCompatWeixin)
	mux.HandleFunc("POST /api/channels/weixin/disconnect", s.handleCompatWeixin)
	mux.HandleFunc("POST /api/channels/weixin/poll-login", s.handleCompatWeixinPoll)
	mux.HandleFunc("GET /api/channels/settings", s.handleCompatChannelSettings)
	mux.HandleFunc("PUT /api/channels/settings", s.handleCompatSaveChannelSettings)
	mux.HandleFunc("GET /api/mobile/pairing", s.handleMobilePairing)
	mux.HandleFunc("GET /api/cloud/node-binding", s.handleCloudNodeBindingStatus)
	mux.HandleFunc("POST /api/cloud/node-binding", s.handleCloudNodeBindingStart)
	mux.HandleFunc("POST /api/cloud/node-binding/poll", s.handleCloudNodeBindingPoll)
}

// registerCompatConversationRoutes 注册旧前端会话和 run API。
func (s *Server) registerCompatConversationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/conversations", s.handleCompatListConversations)
	mux.HandleFunc("POST /api/conversations", s.handleCompatCreateConversation)
	mux.HandleFunc("GET /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("POST /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("PATCH /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("DELETE /api/conversations/", s.handleCompatConversationAction)
	mux.HandleFunc("GET /api/runs/", s.handleCompatRunAction)
	mux.HandleFunc("POST /api/runs/", s.handleCompatRunAction)
}
