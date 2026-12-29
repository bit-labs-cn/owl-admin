package v1

import (
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

type TenantManagerHandle struct {
	svc *service.TenantManagerService
}

func NewTenantManagerHandle(svc *service.TenantManagerService) *TenantManagerHandle {
	return &TenantManagerHandle{svc: svc}
}

func (h *TenantManagerHandle) ModuleName() (string, string) { return "tenant-manager", "租户授权" }

func (h *TenantManagerHandle) Retrieve(ctx *gin.Context) {
	var req service.RetrieveTenantManagerReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		router.BadRequest(ctx, "参数绑定失败")
		return
	}
	if !router.BindSort(ctx, managersOrder, req.PageReq) {
		return
	}

	count, list, err := h.svc.Retrieve(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.PageSuccess(ctx, int(count), req.Page, req.PageSize, list)
}

func (h *TenantManagerHandle) Options(ctx *gin.Context) {
	resp, err := h.svc.Options(ctx.Request.Context())
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, resp)
}

func (h *TenantManagerHandle) Create(ctx *gin.Context) {
	var req service.SaveTenantManagerReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := h.svc.Save(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantManagerHandle) Update(ctx *gin.Context) {
	var req service.UpdateTenantManagerReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = cast.ToUint(ctx.Param("userId"))
	if err := h.svc.Update(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantManagerHandle) ChangeStatus(ctx *gin.Context) {
	var req service.TenantManagerStatusReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = cast.ToUint(ctx.Param("userId"))
	if err := h.svc.ChangeStatus(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantManagerHandle) Delete(ctx *gin.Context) {
	userID := cast.ToUint(ctx.Param("userId"))
	tenantCode := ctx.Query("tenantCode")
	if err := h.svc.Delete(ctx.Request.Context(), userID, tenantCode); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}
