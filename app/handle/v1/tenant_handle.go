package v1

import (
	"strings"

	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

type TenantHandle struct {
	svc *service.TenantService
}

func NewTenantHandle(svc *service.TenantService) *TenantHandle {
	return &TenantHandle{svc: svc}
}

func (h *TenantHandle) ModuleName() (string, string) { return "tenant", "租户管理" }

func (h *TenantHandle) Create(ctx *gin.Context) {
	var req service.CreateTenantReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	item, err := h.svc.CreateTenant(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, item)
}

func (h *TenantHandle) Update(ctx *gin.Context) {
	var req service.UpdateTenantReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.Code = strings.TrimSpace(ctx.Param("id"))
	if err := h.svc.UpdateTenant(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantHandle) Delete(ctx *gin.Context) {
	code := strings.TrimSpace(ctx.Param("id"))
	if err := h.svc.DeleteTenant(ctx.Request.Context(), code); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantHandle) Detail(ctx *gin.Context) {
	code := strings.TrimSpace(ctx.Param("id"))
	item, err := h.svc.Detail(ctx.Request.Context(), code)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, item)
}

func (h *TenantHandle) Retrieve(ctx *gin.Context) {
	var req service.RetrieveTenantReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		router.BadRequest(ctx, "参数绑定失败")
		return
	}
	if !router.BindSort(ctx, tenantsOrder, req.PageReq) {
		return
	}

	count, list, err := h.svc.RetrieveTenants(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.PageSuccess(ctx, int(count), req.Page, req.PageSize, list)
}

func (h *TenantHandle) ChangeStatus(ctx *gin.Context) {
	var req service.TenantStatusReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.Code = strings.TrimSpace(ctx.Param("id"))
	if err := h.svc.ChangeStatus(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantHandle) ListMembers(ctx *gin.Context) {
	var req service.RetrieveTenantMembersReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		router.BadRequest(ctx, "参数绑定失败")
		return
	}
	req.TenantCode = strings.TrimSpace(ctx.Param("id"))
	count, list, err := h.svc.ListMembers(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.PageSuccess(ctx, int(count), req.Page, req.PageSize, list)
}

func (h *TenantHandle) UpsertMember(ctx *gin.Context) {
	var req service.TenantMemberReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	tenantCode := strings.TrimSpace(ctx.Param("id"))
	if err := h.svc.UpsertMember(ctx.Request.Context(), tenantCode, &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantHandle) RemoveMember(ctx *gin.Context) {
	tenantCode := strings.TrimSpace(ctx.Param("id"))
	userID := cast.ToUint(ctx.Param("userId"))
	if err := h.svc.RemoveMember(ctx.Request.Context(), tenantCode, userID); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (h *TenantHandle) SetAdmin(ctx *gin.Context) {
	var req service.SetTenantAdminReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	tenantCode := strings.TrimSpace(ctx.Param("id"))
	if err := h.svc.SetTenantAdmin(ctx.Request.Context(), tenantCode, &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}
