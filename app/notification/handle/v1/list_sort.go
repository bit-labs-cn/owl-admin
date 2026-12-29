package v1

import (
	"bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl/provider/db/pagesort"
)

// 当前列表允许的公开字段。普通列从模型解析，派生列按实际结果名映射。
var (
	announcementsOrder = pagesort.Model[model.NotifyAnnouncement]("title", "level", "displayMode", "targetScope", "status", "startAt", "endAt")
	typesOrder         = pagesort.Model[model.NotifyType]("name", "code", "kind", "status")
	templatesOrder     = pagesort.Model[model.NotifyTemplate]("typeCode", "title", "link")
	deliveriesOrder    = pagesort.Result("notification_delivery", "message_id", "title", "kind", "successCount", "failedCount", "channelCount", "senderName")
	schedulesOrder     = pagesort.Result("notification_schedule", "id", "title", "kind", "planAt", "audienceSummary", "status")
	messagesOrder      = pagesort.Result("notification_recipient", "id", "title", "typeName", "kind", "readStatus", "todoStatus", "dueAt", "createdAt")
	adminMessagesOrder = pagesort.Result("notification_message", "id", "title", "kind", "typeName", "readCount", "todoPending", "deliveryFailed", "senderName", "createdAt")
)
