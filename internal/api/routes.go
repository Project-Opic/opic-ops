// Package api —— Gin 路由注册(gopherforge internal/api 模式:公开组 + 登录组 + 权限中间件按路由挂载)。
//
// 路由表与重构前(hertz router/v1)逐条一致,API 契约不变。
package api

import (
	"github.com/gin-gonic/gin"

	"gitcode.com/opic-ontology/opic-techbase/internal/api/adminconsole"
	"gitcode.com/opic-ontology/opic-techbase/internal/api/auth"
	"gitcode.com/opic-ontology/opic-techbase/internal/api/business"
	k8sapi "gitcode.com/opic-ontology/opic-techbase/internal/api/k8s"
	fs3api "gitcode.com/opic-ontology/opic-techbase/internal/api/fs3"
	"gitcode.com/opic-ontology/opic-techbase/internal/api/flow"
	"gitcode.com/opic-ontology/opic-techbase/internal/api/meta"
	"gitcode.com/opic-ontology/opic-techbase/internal/api/system"
	"gitcode.com/opic-ontology/opic-techbase/internal/middleware"
)

// SetupRoutes 挂载 /api 路由。
func SetupRoutes(r *gin.Engine) {
	api := r.Group("/api")

	// ---- 公开路由(认证入口) ----
	pub := api.Group("")
	{
		pub.POST("/auth/login", auth.Login)
		pub.GET("/auth/mode", auth.AuthMode)
		pub.GET("/auth/captcha", auth.Captcha)
		pub.GET("/auth/login-url", auth.ZitadelLoginURL)
		pub.GET("/auth/callback", auth.ZitadelCallback)
		// 用户工作台 SSO（OPIC-SSO-01：Casdoor）
		pub.GET("/auth/casdoor/login-url", auth.CasdoorLoginURL)
		pub.GET("/auth/casdoor/callback", auth.CasdoorCallback)
	}

	// ---- 登录路由组 ----
	authed := api.Group("", middleware.LoginRequired())
	{
		// 认证
		authed.POST("/auth/logout", auth.Logout)
		authed.GET("/auth/info", auth.Info)

		// 元数据(登录即可)
		authed.GET("/meta/dictionaries", meta.Dictionaries)
		authed.GET("/meta/customer-status", meta.CustomerStatus)
		authed.POST("/assistant/chat", business.AssistantChat)
		authed.GET("/assistant/models", business.AssistantModels)
		authed.GET("/meta/rules", meta.Rules)

		// 客户申请(登录即可;业务校验在服务层)
		authed.GET("/customer", business.CustomerList)
		authed.GET("/customer/:id", business.CustomerGet)
		authed.POST("/customer/draft", business.CustomerCreateDraft)
		authed.PUT("/customer/:id/draft", business.CustomerUpdateDraft)
		authed.POST("/customer/:id/submit", business.CustomerSubmit)
		authed.POST("/customer/:id/withdraw", business.CustomerWithdraw)

		// 审批中心(登录即可;归属校验在服务层)
		authed.GET("/workbench/todo", business.WorkbenchTodo)
		authed.GET("/workbench/done", business.WorkbenchDone)
		authed.GET("/workbench/requested", business.WorkbenchRequested)
		authed.POST("/workbench/todo/:id/approve", business.WorkbenchApprove)
		authed.POST("/workbench/todo/:id/reject", business.WorkbenchReject)
		authed.POST("/workbench/todo/:id/return", business.WorkbenchReturn)

		// 流程查询(登录即可)
		authed.GET("/flow/definitions", flow.DefinitionList)
		authed.GET("/flow/definitions/:id", flow.DefinitionGet)
		authed.GET("/flow/definitions/:id/graph", flow.DefinitionGraph)
		authed.GET("/flow/instances", flow.InstanceList)
		authed.GET("/flow/instances/:id", flow.InstanceGet)
		authed.GET("/flow/tasks", flow.TaskList)

		// ---- 管理控制台补齐(gopherforge 基准):日志审计/在线用户/公告/错误码/系统监控 ----
		admin := api.Group("/admin", middleware.LoginRequired(), middleware.OperationAudit())
		{
			g := admin.Group("", middleware.RequirePermission("system:manage"))
			adminconsole.RegisterTemporalFlow(g)
			g.GET("/llm-config", adminconsole.LLMConfigGet)
			g.PUT("/llm-config", adminconsole.LLMConfigSave)
			// AI 模型设置:多供应商账号管理
			g.GET("/ai/catalog", adminconsole.AICatalog)
			g.GET("/ai/accounts", adminconsole.AIAccountList)
			g.POST("/ai/accounts", adminconsole.AIAccountCreate)
			g.PUT("/ai/accounts/:id", adminconsole.AIAccountUpdate)
			g.DELETE("/ai/accounts/:id", adminconsole.AIAccountDelete)
			g.POST("/ai/accounts/:id/test", adminconsole.AIAccountTest)
			g.GET("/ai/upstream-models", adminconsole.AIUpstreamModels)
			// 表单态(未保存账号)发现模型:密钥走请求体,不得进 URL
			g.POST("/ai/upstream-models", adminconsole.AIUpstreamModels)
			g.GET("/isolation", adminconsole.IsolationInfo)
			g.GET("/logs/operation", adminconsole.OperationLogs)
			g.GET("/logs/login", adminconsole.LoginLogs)
			g.GET("/logs/login/region", adminconsole.LoginRegionStats)
			g.GET("/logs/login/geo", adminconsole.LoginGeoStats)
			g.GET("/logs/audit", adminconsole.AuditLogs)
			g.GET("/online-users", adminconsole.OnlineUsers)
			g.GET("/notice", adminconsole.NoticeList)
			g.POST("/notice", adminconsole.NoticeSave)
			g.PUT("/notice/:id", adminconsole.NoticeSave)
			g.DELETE("/notice/:id", adminconsole.NoticeDelete)
			g.GET("/errcodes", adminconsole.ErrCodes)
			g.GET("/system-stats", adminconsole.SystemStats)

			// ---- 系统管理补全:部门/岗位/字典/设置/通知模板/站内信/短信 ----
			g.GET("/depts", adminconsole.DeptList)
			g.POST("/depts", adminconsole.DeptSave)
			g.PUT("/depts/:id", adminconsole.DeptSave)
			g.DELETE("/depts/:id", adminconsole.DeptDelete)

			g.GET("/posts", adminconsole.PostList)
			g.POST("/posts", adminconsole.PostSave)
			g.PUT("/posts/:id", adminconsole.PostSave)
			g.DELETE("/posts/:id", adminconsole.PostDelete)

			g.GET("/dicts", adminconsole.DictTypeList)
			g.POST("/dicts", adminconsole.DictTypeSave)
			g.PUT("/dicts/:id", adminconsole.DictTypeSave)
			g.DELETE("/dicts/:id", adminconsole.DictTypeDelete)
			g.GET("/dicts/:code/items", adminconsole.DictItemList)
			g.POST("/dict-items", adminconsole.DictItemSave)
			g.PUT("/dict-items/:id", adminconsole.DictItemSave)
			g.DELETE("/dict-items/:id", adminconsole.DictItemDelete)

			g.GET("/settings", adminconsole.SettingList)
			g.PUT("/settings", adminconsole.SettingSave)

			// ---- 系统管理:租户与租户套餐 ----
			g.GET("/tenants", adminconsole.TenantList)
			g.POST("/tenants", adminconsole.TenantSave)
			g.PUT("/tenants/:id", adminconsole.TenantSave)
			g.DELETE("/tenants/:id", adminconsole.TenantDelete)
			g.GET("/tenants/:id/users", adminconsole.TenantUsers)
			g.POST("/tenants/:id/users", adminconsole.TenantBindUsers)
			g.DELETE("/tenants/:id/users/:userId", adminconsole.TenantUnbindUser)
			g.GET("/tenant-stats", adminconsole.TenantStats)
			g.GET("/tenant-packages", adminconsole.TenantPackageList)
			g.GET("/tenant-package-options", adminconsole.TenantPackageOptions)
			g.POST("/tenant-packages", adminconsole.TenantPackageSave)
			g.PUT("/tenant-packages/:id", adminconsole.TenantPackageSave)
			g.DELETE("/tenant-packages/:id", adminconsole.TenantPackageDelete)

			g.GET("/notify-templates", adminconsole.NotifyTemplateList)
			g.POST("/notify-templates", adminconsole.NotifyTemplateSave)
			g.PUT("/notify-templates/:id", adminconsole.NotifyTemplateSave)
			g.DELETE("/notify-templates/:id", adminconsole.NotifyTemplateDelete)

			g.GET("/inbox", adminconsole.InboxList)
			g.POST("/inbox", adminconsole.InboxSend)
			g.PUT("/inbox/read-all", adminconsole.InboxReadAll)
			g.PUT("/inbox/:id/read", adminconsole.InboxRead)

			g.GET("/sms", adminconsole.SmsLogList)
			g.POST("/sms", adminconsole.SmsSend)

			// ---- 系统监控:服务器/数据库/Redis/指标/告警/定时任务/链路 ----
			g.GET("/monitor/server", adminconsole.ServerInfo)
			g.GET("/monitor/database", adminconsole.DBInfo)
			g.GET("/monitor/redis", adminconsole.RedisInfo)
			g.GET("/monitor/metrics", adminconsole.MetricNames)
			g.GET("/monitor/trend", adminconsole.MetricTrend)
			g.GET("/monitor/overview", adminconsole.MonitorOverview)
			g.GET("/monitor/temporal", adminconsole.TemporalMonitor)
			g.GET("/monitor/nats", adminconsole.NatsMonitor)

			g.GET("/alerts/rules", adminconsole.AlertRuleList)
			g.POST("/alerts/rules", adminconsole.AlertRuleSave)
			g.PUT("/alerts/rules/:id", adminconsole.AlertRuleSave)
			g.DELETE("/alerts/rules/:id", adminconsole.AlertRuleDelete)
			g.GET("/alerts/events", adminconsole.AlertEvents)
			g.GET("/alerts/summary", adminconsole.AlertSummary)
			g.POST("/alerts/evaluate", adminconsole.AlertEvaluate)

			g.GET("/jobs", adminconsole.JobList)
			g.POST("/jobs", adminconsole.JobSave)
			g.PUT("/jobs/:id", adminconsole.JobSave)
			g.DELETE("/jobs/:id", adminconsole.JobDelete)
			g.POST("/jobs/:id/run", adminconsole.JobRun)
			g.GET("/jobs/runs", adminconsole.JobRuns)

			g.GET("/traces", adminconsole.Traces)
			g.GET("/traces/summary", adminconsole.TraceSummary)

			// ---- 智能客服:技能组/站点/会话/敏感词/待补充知识/工单/统计 ----
			g.GET("/cs/skill-groups", adminconsole.SkillGroupList)
			g.POST("/cs/skill-groups", adminconsole.SkillGroupSave)
			g.PUT("/cs/skill-groups/:id", adminconsole.SkillGroupSave)
			g.DELETE("/cs/skill-groups/:id", adminconsole.SkillGroupDelete)

			g.GET("/cs/sites", adminconsole.SiteList)
			g.POST("/cs/sites", adminconsole.SiteSave)
			g.PUT("/cs/sites/:id", adminconsole.SiteSave)
			g.DELETE("/cs/sites/:id", adminconsole.SiteDelete)

			g.GET("/cs/conversations", adminconsole.ConversationList)
			g.GET("/cs/conversations/:id", adminconsole.ConversationGet)
			g.POST("/cs/conversations/:id/reply", adminconsole.ConversationReply)
			g.POST("/cs/conversations/:id/assign", adminconsole.ConversationAssign)
			g.POST("/cs/conversations/:id/close", adminconsole.ConversationClose)
			g.POST("/cs/conversations/:id/rate", adminconsole.ConversationRate)
			g.GET("/cs/low-ratings", adminconsole.LowRatingList)

			g.GET("/cs/sensitive-words", adminconsole.SensitiveWordList)
			g.POST("/cs/sensitive-words", adminconsole.SensitiveWordSave)
			g.PUT("/cs/sensitive-words/:id", adminconsole.SensitiveWordSave)
			g.DELETE("/cs/sensitive-words/:id", adminconsole.SensitiveWordDelete)
			g.POST("/cs/sensitive-words/check", adminconsole.SensitiveCheck)

			g.GET("/cs/kb-misses", adminconsole.KbMissList)
			g.PUT("/cs/kb-misses/:id", adminconsole.KbMissSave)
			g.DELETE("/cs/kb-misses/:id", adminconsole.KbMissDelete)

			g.GET("/cs/tickets", adminconsole.TicketList)
			g.POST("/cs/tickets", adminconsole.TicketSave)
			g.PUT("/cs/tickets/:id", adminconsole.TicketSave)
			g.DELETE("/cs/tickets/:id", adminconsole.TicketDelete)
			g.GET("/cs/stats", adminconsole.CsStats)

			// ---- AI 与智能体:知识库/智能体/用量/配额 ----
			g.GET("/ai/kb", adminconsole.KbDocList)
			g.GET("/ai/kb/search", adminconsole.KbSearch)
			g.GET("/ai/kb/:id", adminconsole.KbDocGet)
			g.POST("/ai/kb", adminconsole.KbDocSave)
			g.PUT("/ai/kb/:id", adminconsole.KbDocSave)
			g.DELETE("/ai/kb/:id", adminconsole.KbDocDelete)

			g.GET("/ai/agents", adminconsole.AgentList)
			g.GET("/ai/agents/runs", adminconsole.AgentRuns)
			g.POST("/ai/agents", adminconsole.AgentSave)
			g.PUT("/ai/agents/:id", adminconsole.AgentSave)
			g.DELETE("/ai/agents/:id", adminconsole.AgentDelete)
			g.POST("/ai/agents/:id/run", adminconsole.AgentRun)

			g.GET("/ai/usage", adminconsole.AIUsage)
			g.GET("/ai/quotas", adminconsole.AIQuotaList)
			g.POST("/ai/quotas", adminconsole.AIQuotaSave)
			g.PUT("/ai/quotas/:id", adminconsole.AIQuotaSave)
			g.DELETE("/ai/quotas/:id", adminconsole.AIQuotaDelete)
			g.POST("/ai/quotas/:id/reset", adminconsole.AIQuotaReset)
		}

		// 系统查询(登录即可)
		authed.GET("/users", system.UserList)
		authed.GET("/users/options", system.UserOptions)
		authed.GET("/roles", system.RoleList)
		authed.GET("/permissions", system.PermissionList)
		authed.GET("/permissions/all", system.PermissionAll)
		authed.GET("/resources", system.ResourceList)
		authed.GET("/resources/tree", system.ResourceTree)

		// ---- 写操作:按权限码挂载中间件 ----
		perm := func(code string, handler gin.HandlerFunc) []gin.HandlerFunc {
			return []gin.HandlerFunc{middleware.RequirePermission(code), handler}
		}
		// audited 同 perm,并追加操作审计(角色/权限/用户及其绑定等授予面写操作;
		// 与 /api/admin 组的 OperationAudit 同源,失败请求不落审计)
		audited := func(code string, handler gin.HandlerFunc) []gin.HandlerFunc {
			return []gin.HandlerFunc{middleware.RequirePermission(code), middleware.OperationAudit(), handler}
		}

		// 用户管理
		authed.POST("/users", audited("system:user:add", system.UserCreate)...)
		authed.PUT("/users/:id", audited("system:user:edit", system.UserUpdate)...)
		authed.DELETE("/users/:id", audited("system:user:delete", system.UserDelete)...)
		authed.PUT("/users/:id/roles", audited("system:user:assign-role", system.UserAssignRoles)...)
		authed.PUT("/users/:id/reset-pwd", audited("system:user:reset-pwd", system.UserResetPwd)...)

		// 角色管理
		authed.POST("/roles", audited("system:role:add", system.RoleCreate)...)
		authed.PUT("/roles/:id", audited("system:role:edit", system.RoleUpdate)...)
		authed.DELETE("/roles/:id", audited("system:role:delete", system.RoleDelete)...)
		authed.PUT("/roles/:id/permissions", audited("system:role:assign", system.RoleAssignPermissions)...)
		authed.PUT("/roles/:id/resources", audited("system:role:assign", system.RoleAssignResources)...)

		// 权限管理
		authed.POST("/permissions", audited("system:permission:add", system.PermissionCreate)...)
		authed.PUT("/permissions/:id", audited("system:permission:edit", system.PermissionUpdate)...)
		authed.DELETE("/permissions/:id", audited("system:permission:delete", system.PermissionDelete)...)

		// 资源管理
		authed.POST("/resources", audited("system:resource:add", system.ResourceCreate)...)
		authed.PUT("/resources/:id", audited("system:resource:edit", system.ResourceUpdate)...)
		authed.DELETE("/resources/:id", audited("system:resource:delete", system.ResourceDelete)...)

		// 流程管理写操作
		authed.POST("/flow/definitions", perm("flow:definition:add", flow.DefinitionCreate)...)
		authed.PUT("/flow/definitions/:id", perm("flow:definition:edit", flow.DefinitionUpdate)...)
		authed.POST("/flow/definitions/:id/publish", perm("flow:definition:publish", flow.DefinitionPublish)...)
		authed.PUT("/flow/instances/:id/terminate", perm("flow:instance:terminate", flow.InstanceTerminate)...)
		authed.PUT("/flow/tasks/:id/transfer", perm("flow:task:transfer", flow.TaskTransfer)...)
		authed.PUT("/flow/tasks/:id/urge", perm("flow:task:urge", flow.TaskUrge)...)
	}

	// K8s 域：/api/v1 与底座 /api 并存，底座既有路由行为不变（A 层回归等价）。
	v1 := r.Group("/api/v1")
	k8sapi.Register(v1)
	k8sapi.RegisterTerminalRoutes(v1)
	fs3api.Register(v1)
}
