package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/tenant"

	"bit-labs.cn/owl/provider/router"
	"bit-labs.cn/owl/utils"
	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

func PermissionCheck(enforcer *casbin.SyncedEnforcer, jwtService *jwt.JWTService) gin.HandlerFunc {
	return func(ctx *gin.Context) {

		url := ctx.Request.URL.Path
		method := ctx.Request.Method

		routes := router.GetAllRoutes()

		var findRoute bool
		for _, api := range routes {
			if api.Method == method && utils.UrlIsEq(url, api.Path) {
				findRoute = true
				accessLevel := api.AccessLevel
				if accessLevel == router.AccessPublic {
					if publicTenantLogin(url) {
						code := strings.TrimSpace(ctx.GetHeader("X-Tenant-Code"))
						if code == "" {
							code = strings.TrimSpace(ctx.Query("tenant"))
						}
						if code != "" {
							id, err := jwtService.ResolveTenant(ctx.Request.Context(), code)
							if err != nil {
								_ = ctx.AbortWithError(http.StatusBadRequest, errors.New("请选择有效的租户"))
								return
							}
							ctx.Request = ctx.Request.WithContext(tenant.WithID(ctx.Request.Context(), id))
						} else if allowGlobalAuthRoute(url) {
							ctx.Request = ctx.Request.WithContext(tenant.WithGlobalUser(ctx.Request.Context()))
						} else {
							_ = ctx.AbortWithError(http.StatusBadRequest, errors.New("请选择有效的租户"))
							return
						}
					}
					ctx.Next()
					return
				}
				if accessLevel == router.AccessSuperAdmin || accessLevel == router.AccessAuthorized || accessLevel == router.AccessAuthenticated {

					token := ctx.Request.Header.Get("Authorization")

					user, err := jwtService.ParseToken(strings.Replace(token, "Bearer ", "", -1))
					if err != nil {
						_ = ctx.AbortWithError(http.StatusUnauthorized, errors.New("未授权的访问"))
						return
					}
					if user.IsSuperAdmin && user.TenantID == "" {
						cloned := *user
						cloned.IsTenantAdmin = false
						user = &cloned
					} else {
						active, _, err := jwtService.LookupTenant(ctx.Request.Context(), user.TenantID)
						if err != nil {
							_ = ctx.AbortWithError(http.StatusInternalServerError, err)
							return
						}
						if !active {
							_ = ctx.AbortWithError(http.StatusForbidden, errors.New("未授权的访问"))
							return
						}
						if user.IsSuperAdmin {
							cloned := *user
							cloned.IsTenantAdmin = false
							cloned.IsDelegatedAdmin = false
							user = &cloned
						} else {
							memberActive, isTenantAdmin, isDelegated, err := jwtService.ResolveTenantAccess(ctx.Request.Context(), user.TenantID, user.ID)
							if err != nil {
								_ = ctx.AbortWithError(http.StatusInternalServerError, err)
								return
							}
							if !memberActive {
								_ = ctx.AbortWithError(http.StatusForbidden, errors.New("未授权的访问"))
								return
							}
							cloned := *user
							cloned.IsTenantAdmin = isTenantAdmin
							cloned.IsDelegatedAdmin = isDelegated
							user = &cloned
							if platformRoute(url, method) {
								_ = ctx.AbortWithError(http.StatusForbidden, errors.New("未授权的访问"))
								return
							}
						}
					}

					ctx.Set(ContextKeyUser, user)
					reqCtx := ctx.Request.Context()
					if user.TenantID != "" {
						reqCtx = tenant.WithID(reqCtx, user.TenantID)
					} else if user.IsSuperAdmin {
						reqCtx = tenant.WithGlobalUser(reqCtx)
					}
					if user.IsSuperAdmin {
						reqCtx = tenant.WithPlatformAdmin(reqCtx)
					}
					reqCtx = context.WithValue(reqCtx, datascope.ContextKeyUserID, user.ID)
					reqCtx = context.WithValue(reqCtx, "username", user.Username)
					reqCtx = context.WithValue(reqCtx, "nickname", user.Nickname)
					reqCtx = context.WithValue(reqCtx, "roles", user.Roles)
					ctx.Request = ctx.Request.WithContext(reqCtx)

					if user.IsSuperAdmin && user.TenantID == "" && !platformModeAllowedRoute(url, method) {
						ctx.AbortWithStatusJSON(http.StatusOK, gin.H{
							"code":    "TENANT_REQUIRED",
							"success": false,
							"msg":     "当前处于平台全局模式，请先在顶部切换进入目标租户",
						})
						return
					}

					if user.IsSuperAdmin || user.IsTenantAdmin {
						ctx.Next()
						return
					}
					// 只有超管才能访问
					if accessLevel == router.AccessSuperAdmin && !user.IsSuperAdmin && !user.IsTenantAdmin {
						_ = ctx.AbortWithError(http.StatusForbidden, errors.New("未授权的访问"))
						return
					}

					// 需要登录，token 有效则认为已经登录
					if accessLevel == router.AccessAuthenticated {
						ctx.Next()
						return
					}

					// 需要授权
					if accessLevel == router.AccessAuthorized {
						permissionKey := api.Permission
						if err := enforcer.LoadPolicy(); err != nil {
							_ = ctx.AbortWithError(http.StatusInternalServerError, err)
							return
						}
						args := []any{cast.ToString(user.ID), permissionKey, user.TenantID}
						can, err := enforcer.Enforce(args...)
						if err != nil {
							_ = ctx.AbortWithError(http.StatusInternalServerError, err)
							return
						}
						if !can {
							_ = ctx.AbortWithError(http.StatusForbidden, errors.New("未授权的访问"))
							return
						}
					}
				}
			}
		}
		if !findRoute {
			_ = ctx.AbortWithError(http.StatusNotFound, errors.New("未找到匹配的路由"))
		}
	}
}

func publicTenantLogin(path string) bool {
	return allowGlobalAuthRoute(path) || path == "/api/v1/users/register" || strings.HasPrefix(path, "/api/v1/users/register/")
}

// OAuth 回调与待绑定操作在选择租户之前解析登录身份，与密码登录共用身份查询上下文。
func oauthLoginRoute(path string) bool {
	if key, ok := strings.CutPrefix(path, "/api/v1/oauth/pending/"); ok {
		return key != "" && !strings.Contains(key, "/")
	}
	provider, ok := strings.CutPrefix(path, "/oauth2/")
	if !ok {
		return false
	}
	provider, ok = strings.CutSuffix(provider, "/callback")
	return ok && provider != "" && !strings.Contains(provider, "/")
}

func allowGlobalAuthRoute(path string) bool {
	return oauthLoginRoute(path) || path == "/api/v1/users/login" || strings.HasPrefix(path, "/api/v1/users/login/") ||
		path == "/api/v1/users/mfa/verify" ||
		path == "/api/v1/users/tenant/select" ||
		strings.HasPrefix(path, "/api/v1/users/password/")
}

func platformRoute(path, method string) bool {
	for _, prefix := range []string{
		"/api/v1/tenants",
		"/api/v1/tenant-managers",
		"/api/v1/api",
		"/api/v1/scheduler",
		"/api/v1/events",
		"/api/v1/event",
		"/api/v1/setting",
		"/api/v1/tools/server",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	if strings.HasPrefix(path, "/api/v1/dict") && !strings.HasPrefix(path, "/api/v1/dict/types/") {
		return true
	}
	if method == http.MethodGet || method == http.MethodHead || path == "/api/v1/notify/templates/preview" {
		return false
	}
	for _, prefix := range []string{"/api/v1/legal/documents", "/api/v1/legal/versions", "/api/v1/legal/scenes", "/api/v1/app-versions", "/api/v1/notify/types", "/api/v1/notify/templates"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func platformModeAllowedRoute(path, method string) bool {
	if platformRoute(path, method) {
		return true
	}
	if method == http.MethodGet || method == http.MethodHead {
		if path == "/api/v1/users" || path == "/api/v1/notify/my/counts" || path == "/api/v1/notify/my/inbox" || path == "/api/v1/notify/my/announcements" {
			return true
		}
	}
	for _, prefix := range []string{
		"/api/v1/users/me",
		"/api/v1/users/logout",
		"/api/v1/users/sources",
		"/api/v1/oauth/sso-session",
		"/api/v1/menus",
		"/api/v1/areas",
		"/api/v1/monitor/login-logs",
		"/api/v1/monitor/operation-logs",
		"/api/v1/tools/passwords",
		"/api/v1/tools/password-hashes",
		"/api/v1/files",
		"/api/v1/storage",
		"/api/v1/legal/documents",
		"/api/v1/legal/versions",
		"/api/v1/legal/scenes",
		"/api/v1/legal/document-options",
		"/api/v1/legal/scene-options",
		"/api/v1/app-versions",
		"/api/v1/notify/types",
		"/api/v1/notify/type-options",
		"/api/v1/notify/templates",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}
