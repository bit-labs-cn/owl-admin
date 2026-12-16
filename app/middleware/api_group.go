package middleware

import (
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/service"
	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
)

// ProtectedV1Group 构造挂载权限校验、数据范围过滤与操作日志的 /api/v1 路由组。
func ProtectedV1Group(
	engine *gin.Engine,
	enforcer *casbin.SyncedEnforcer,
	jwtSvc *jwt.JWTService,
	dataScopeSvc *service.DataScopeService,
	logService *service.LogService,
) *gin.RouterGroup {
	gv1 := engine.Group("/api/v1", PermissionCheck(enforcer, jwtSvc), DataScope(dataScopeSvc))
	gv1.Use(OperationLog(logService))
	return gv1
}
