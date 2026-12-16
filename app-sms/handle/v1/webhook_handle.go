package v1

import (
	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"time"
)

type WebhookHandle struct {
	msgRepo repository.MessageRepositoryInterface
}

var _ router.Handler = (*WebhookHandle)(nil)

func NewWebhookHandle(msgRepo repository.MessageRepositoryInterface) *WebhookHandle {
	return &WebhookHandle{msgRepo: msgRepo}
}

func (h *WebhookHandle) ModuleName() (string, string) {
	return "SmsWebhook", "短信回调"
}

// Receive 接收服务商回调
func (h *WebhookHandle) Receive(ctx *gin.Context) {
	var req struct {
		ProviderMsgID string `json:"msgId" form:"msgId" binding:"required"`
		Status        string `json:"status" form:"status" binding:"required"`
	}
	if err := ctx.ShouldBind(&req); err != nil {
		router.Fail(ctx, err)
		return
	}

	internalStatus := mapWebhookStatus(req.Status)
	var deliveredAt *time.Time
	if internalStatus == model.MessageStatusDelivered {
		now := time.Now()
		deliveredAt = &now
	}

	if err := h.msgRepo.WithContext(ctx.Request.Context()).UpdateStatusByProviderMsgID(
		req.ProviderMsgID, internalStatus, deliveredAt,
	); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"ok": true})
}

func mapWebhookStatus(status string) string {
	switch status {
	case "delivered", "DELIVRD", "success", "OK":
		return model.MessageStatusDelivered
	case "sent", "SENDING":
		return model.MessageStatusSent
	case "failed", "UNDELIV", "EXPIRED", "REJECTED":
		return model.MessageStatusFailed
	default:
		return model.MessageStatusUnknown
	}
}
