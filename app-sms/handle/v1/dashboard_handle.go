package v1

import (
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type DashboardHandle struct{ svc *service.DashboardService }

var _ router.Handler = (*DashboardHandle)(nil)

func NewDashboardHandle(svc *service.DashboardService) *DashboardHandle {
	return &DashboardHandle{svc: svc}
}

func (h *DashboardHandle) ModuleName() (string, string) {
	return "SmsDashboard", "短信看板"
}

// Summary 看板数据
func (h *DashboardHandle) Summary(ctx *gin.Context) {
	data, err := h.svc.Get(ctx.Request.Context())
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, data)
}
