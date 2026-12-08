package middleware

import (
	"net/http"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/service"

	"github.com/gin-gonic/gin"
)

// ContextKeyUser 是认证中间件写入 gin 上下文的登录用户键。
const ContextKeyUser = "user"

// DataScope 解析当前登录用户的数据范围，并写进请求上下文供 GORM 插件过滤。
//
// 必须挂在 PermissionCheck 之后：它只读取 PermissionCheck 写入的登录用户，
// 不自己解析 token。公开路由没有登录用户时直接放行，登录流程的查询本来就不受范围约束。
//
// 遗漏这个中间件时，已登录请求不会带数据范围，插件会按拒绝处理
// （见 datascope.IsAuthenticated），不会静默查到全量数据。
func DataScope(dataScopeService *service.DataScopeService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		user, ok := CurrentUser(ctx)
		if !ok || user == nil {
			ctx.Next()
			return
		}

		reqCtx := ctx.Request.Context()
		// 解析时上下文里还没有范围，所以解析本身的查询不会触发插件过滤。
		scope, err := dataScopeService.Resolve(reqCtx, user)
		if err != nil {
			_ = ctx.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		ctx.Request = ctx.Request.WithContext(datascope.WithScope(reqCtx, scope))
		ctx.Next()
	}
}

// CurrentUser 返回认证中间件放进 gin 上下文的登录用户。
func CurrentUser(ctx *gin.Context) (*model.User, bool) {
	value, ok := ctx.Get(ContextKeyUser)
	if !ok {
		return nil, false
	}
	user, ok := value.(*model.User)
	return user, ok
}
