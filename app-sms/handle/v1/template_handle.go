package v1

import (
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

type TemplateHandle struct{ svc *service.TemplateService }

var _ router.Handler = (*TemplateHandle)(nil)

func NewTemplateHandle(svc *service.TemplateService) *TemplateHandle {
	return &TemplateHandle{svc: svc}
}

func (h *TemplateHandle) ModuleName() (string, string) {
	return "SmsTemplate", "短信模板"
}

func (h *TemplateHandle) Create(ctx *gin.Context) {
	var req service.CreateTemplateReq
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

func (h *TemplateHandle) Update(ctx *gin.Context) {
	var req service.UpdateTemplateReq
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

func (h *TemplateHandle) Delete(ctx *gin.Context) {
	id := cast.ToUint(ctx.Param("id"))
	if err := h.svc.Delete(ctx.Request.Context(), id); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"id": id})
}

func (h *TemplateHandle) Detail(ctx *gin.Context) {
	m, err := h.svc.Detail(ctx.Request.Context(), cast.ToUint(ctx.Param("id")))
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, m)
}

func (h *TemplateHandle) List(ctx *gin.Context) {
	var req service.RetrieveTemplateReq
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
