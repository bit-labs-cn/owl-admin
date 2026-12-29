package v1

import (
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl/provider/db/pagesort"
	"bit-labs.cn/owl/provider/event"
	"bit-labs.cn/owl/provider/scheduler"
)

// 当前列表允许的公开字段。普通列从模型解析，派生列按实际结果名映射。
var (
	usersOrder         = pagesort.Model[model.User]("nickname", "sex", "phone", "source", "status", "createdAt")
	rolesOrder         = pagesort.Model[model.Role]("name", "status", "remark", "createdAt").Map("dataScopeName", "data_scope")
	groupsOrder        = pagesort.Model[model.UserGroup]("name", "sort", "status", "remark", "createdAt")
	positionsOrder     = pagesort.Model[model.Position]("name", "remark", "status", "createdAt")
	dictsOrder         = pagesort.Model[model.Dict]("name", "type", "status", "desc", "sort")
	versionsOrder      = pagesort.Model[model.AppVersion]("version", "versionName", "apkType", "apkUrl", "content", "status", "createTime")
	tenantsOrder       = pagesort.Model[model.Tenant]("code", "name", "contactName", "contactPhone", "status", "remark", "createdAt")
	managersOrder      = pagesort.Result("admin_tenant_manager", "user_id", "username", "nickname", "phone", "status", "updatedAt")
	loginsOrder        = pagesort.Model[model.LoginLog]("userName", "ip", "userAgent", "loginTime")
	operationsOrder    = pagesort.Model[model.OperationLog]("userName", "userType", "method", "path", "apiName", "costMs", "userAgent", "ip", "status", "createdAt")
	outboxOrder        = pagesort.Model[event.OutboxEvent]("eventType", "eventId", "source", "subject", "priority", "status", "retryCount", "createdAt", "publishedAt")
	inboxOrder         = pagesort.Model[event.InboxEvent]("eventId", "consumerGroup", "status", "processedAt", "createdAt", "errorMsg")
	jobsOrder          = pagesort.Model[scheduler.Job]("name", "ownerApp", "cron", "lastRunAt", "runCount", "status")
	runsOrder          = pagesort.Model[scheduler.Run]("jobName", "triggerType", "status", "plannedAt", "startedAt", "durationMs", "attempt", "errorMsg")
	documentsOrder     = pagesort.Model[model.LegalDocument]("name", "key", "status").Map("kindLabel", "kind")
	legalVersionsOrder = pagesort.Model[model.LegalVersion]("version", "title", "publishedAt").Map("statusLabel", "status").Map("changeLabel", "change_class")
	scenesOrder        = pagesort.Model[model.LegalScene]("name", "key").Map("kindLabel", "kind")
	eventsOrder        = pagesort.Model[model.LegalEvent]("documentName", "version", "createdAt").Map("actionLabel", "action").Map("sceneName", "scene_name")
)
