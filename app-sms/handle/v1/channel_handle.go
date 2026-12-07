package v1

import (
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

type ChannelHandle struct{ svc *service.ChannelService }

var _ router.Handler = (*ChannelHandle)(nil)

func NewChannelHandle(svc *service.ChannelService) *ChannelHandle {
	return &ChannelHandle{svc: svc}
}

func (h *ChannelHandle) ModuleName() (string, string) {
	return "SmsChannel", "短信通道"
}

func (h *ChannelHandle) Create(ctx *gin.Context) {
	var req service.CreateChannelReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	m, err := h.svc.Create(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"id": m.ID})
}

func (h *ChannelHandle) Update(ctx *gin.Context) {
	var req service.UpdateChannelReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.ID = cast.ToUint(ctx.Param("id"))
	if err := h.svc.Update(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"id": req.ID})
}

func (h *ChannelHandle) Delete(ctx *gin.Context) {
	id := cast.ToUint(ctx.Param("id"))
	if err := h.svc.Delete(ctx.Request.Context(), id); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"id": id})
}

func (h *ChannelHandle) Detail(ctx *gin.Context) {
	m, err := h.svc.Detail(ctx.Request.Context(), cast.ToUint(ctx.Param("id")))
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, m)
}

func (h *ChannelHandle) List(ctx *gin.Context) {
	var req service.RetrieveChannelReq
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
