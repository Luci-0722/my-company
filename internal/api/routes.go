package api

import (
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
	s.registerStaticRoutes(mux)
	return withRequestLogging(withCORS(mux))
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
	mux.HandleFunc("GET /v1/permissions/summary", s.handlePermissionSummary)
	mux.HandleFunc("POST /v1/permissions/", s.handlePermissionAction)
	mux.HandleFunc("GET /api/permissions", s.handleListPermissions)
	mux.HandleFunc("GET /api/permissions/summary", s.handlePermissionSummary)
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
	mux.HandleFunc("GET /api/settings/web-search", s.handleWebSearchSettings)
	mux.HandleFunc("PUT /api/settings/web-search", s.handleSaveWebSearchSettings)
	mux.HandleFunc("POST /api/settings/web-search/test", s.handleTestWebSearchSettings)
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
	mux.HandleFunc("POST /api/reminders", s.handleCreateReminder)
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
	mux.HandleFunc("GET /api/cloud/node-binding", s.handleCloudNodeBindingStatus)
	mux.HandleFunc("POST /api/cloud/node-binding", s.handleCloudNodeBindingStart)
	mux.HandleFunc("POST /api/cloud/node-binding/poll", s.handleCloudNodeBindingPoll)
	mux.HandleFunc("GET /api/social/", s.handleSocial)
	mux.HandleFunc("POST /api/social/", s.handleSocial)
	mux.HandleFunc("PUT /api/social/", s.handleSocial)
	mux.HandleFunc("PATCH /api/social/", s.handleSocial)
	mux.HandleFunc("DELETE /api/social/", s.handleSocial)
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
