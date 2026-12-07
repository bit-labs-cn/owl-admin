package v1

import (
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

type MessageHandle struct{ svc *service.MessageService }

var _ router.Handler = (*MessageHandle)(nil)

func NewMessageHandle(svc *service.MessageService) *MessageHandle {
	return &MessageHandle{svc: svc}
}

func (h *MessageHandle) ModuleName() (string, string) {
	return "SmsMessage", "短信日志"
}

// Detail 消息详情
func (h *MessageHandle) Detail(ctx *gin.Context) {
	m, err := h.svc.Detail(ctx.Request.Context(), cast.ToUint(ctx.Param("id")))
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, m)
}

// List 发送日志分页列表
func (h *MessageHandle) List(ctx *gin.Context) {
	var req service.RetrieveMessageReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	total, list, err := h.svc.Retrieve(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.PageSuccess(ctx, int(total), req.Page, req.PageSize, list)
}

// Delete 删除发送日志
func (h *MessageHandle) Delete(ctx *gin.Context) {
	id := cast.ToUint(ctx.Param("id"))
	if err := h.svc.Delete(ctx.Request.Context(), id); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"id": id})
}

// Resend 重新发送短信
func (h *MessageHandle) Resend(ctx *gin.Context) {
	id := cast.ToUint(ctx.Param("id"))
	msg, err := h.svc.Resend(ctx.Request.Context(), id)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, msg)
}
