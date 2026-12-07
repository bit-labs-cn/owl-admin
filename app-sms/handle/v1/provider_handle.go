package v1

import (
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

type ProviderHandle struct{ svc *service.ProviderService }

var _ router.Handler = (*ProviderHandle)(nil)

func NewProviderHandle(svc *service.ProviderService) *ProviderHandle {
	return &ProviderHandle{svc: svc}
}

func (h *ProviderHandle) ModuleName() (string, string) {
	return "SmsProvider", "短信服务商"
}

// Create 创建服务商
func (h *ProviderHandle) Create(ctx *gin.Context) {
	var req service.CreateProviderReq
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

// Update 更新服务商
func (h *ProviderHandle) Update(ctx *gin.Context) {
	var req service.UpdateProviderReq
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

// Delete 删除服务商
func (h *ProviderHandle) Delete(ctx *gin.Context) {
	id := cast.ToUint(ctx.Param("id"))
	if err := h.svc.Delete(ctx.Request.Context(), id); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, gin.H{"id": id})
}

// Types 已注册服务商类型及配置 schema
func (h *ProviderHandle) Types(ctx *gin.Context) {
	router.Success(ctx, gin.H{"list": h.svc.ListProviderTypes()})
}

// Detail 服务商详情
func (h *ProviderHandle) Detail(ctx *gin.Context) {
	m, err := h.svc.Detail(ctx.Request.Context(), cast.ToUint(ctx.Param("id")))
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, m)
}

// List 服务商分页列表
func (h *ProviderHandle) List(ctx *gin.Context) {
	var req service.RetrieveProviderReq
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
