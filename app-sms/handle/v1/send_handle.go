package v1

import (
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type SendHandle struct{ svc *service.SendService }

var _ router.Handler = (*SendHandle)(nil)

func NewSendHandle(svc *service.SendService) *SendHandle {
	return &SendHandle{svc: svc}
}

func (h *SendHandle) ModuleName() (string, string) {
	return "SmsSend", "短信发送"
}

// Send 发送短信
func (h *SendHandle) Send(ctx *gin.Context) {
	var req service.SendReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.IP = ctx.ClientIP()
	msg, err := h.svc.Send(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, msg)
}

// BatchSend 批量发送短信
func (h *SendHandle) BatchSend(ctx *gin.Context) {
	var req service.BatchSendReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.IP = ctx.ClientIP()
	msgs, err := h.svc.BatchSend(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, msgs)
}
