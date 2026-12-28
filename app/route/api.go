package route

import (
	"time"

	"bit-labs.cn/owl"
	v1 "bit-labs.cn/owl-admin/app/handle/v1"
	middleware2 "bit-labs.cn/owl-admin/app/middleware"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/captcha"
	"bit-labs.cn/owl/provider/router"
	"bit-labs.cn/owl/provider/router/middleware"
	"bit-labs.cn/owl/provider/storage"
	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
)

var (
	userMenu, roleMenu, menuMenu, apiMenu, deptMenu, dictMenu, positionMenu, userGroupMenu, tenantMenu, tenantManagerMenu, appVersionMenu, legalMenu, settingMenu, passwordToolMenu, serverMonitorMenu *router.Menu
	eventWorkbenchMenu, eventLogMenu                                                                                                                                                                   *router.Menu
	schedulerMenu                                                                                                                                                                                      *router.Menu
	loginLogMenu, operationLogMenu                                                                                                                                                                     *router.Menu
	oauthClientMenu, oauthGrantMenu, ssoSessionMenu                                                                                                                                                    *router.Menu
)

// IdentityMenuName 是「统一身份」目录的根菜单 Name。
const IdentityMenuName = "UnifiedIdentity"

// WithoutIdentityMenus 递归去掉「统一身份」目录。非统一身份认证中心的业务系统注册菜单时使用。
func WithoutIdentityMenus(menus []*router.Menu) []*router.Menu {
	filtered, _ := stripIdentityMenus(menus)
	return filtered
}

func stripIdentityMenus(menus []*router.Menu) ([]*router.Menu, bool) {
	filtered := make([]*router.Menu, 0, len(menus))
	removed := false
	for _, menu := range menus {
		if menu == nil {
			continue
		}
		if menu.Name == IdentityMenuName {
			removed = true
			continue
		}
		cloned := menu.Clone()
		if len(cloned.Children) > 0 {
			next, childRemoved := stripIdentityMenus(cloned.Children)
			cloned.Children = next
			if childRemoved {
				removed = true
				if cloned.MenuType == router.MenuTypeDir && len(cloned.Children) == 0 {
					continue
				}
			}
		}
		filtered = append(filtered, cloned)
	}
	return filtered, removed
}

func InitMenu() []*router.Menu {
	return []*router.Menu{
		{
			Path: "/system",
			Name: "System",
			Meta: router.Meta{
				Title:      "系统管理",
				Icon:       "ep:setting",
				ShowParent: true,
				ShowLink:   true,
			},
			MenuType: router.MenuTypeDir,
			Children: []*router.Menu{
				{
					Path: "/system/identity",
					Name: IdentityMenuName,
					Meta: router.Meta{
						Title:      "统一身份",
						Icon:       "ri:shield-user-line",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						oauthClientMenu,
						oauthGrantMenu,
						ssoSessionMenu,
					},
				},
				{
					Path: "/system/rbac",
					Name: "SystemRbac",
					Meta: router.Meta{
						Title:      "用户权限",
						Icon:       "ep:user",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						userMenu,
						roleMenu,
						userGroupMenu,
						deptMenu,
						positionMenu,
					},
				},
				{
					Path: "/tenant",
					Name: "Tenant",
					Meta: router.Meta{
						Title:      "租户管理",
						Icon:       "ep:office-building",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						tenantMenu,
						tenantManagerMenu,
					},
				},
				{
					Path: "/system/base",
					Name: "SystemBase",
					Meta: router.Meta{
						Title:      "基础配置",
						Icon:       "ep:operation",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						menuMenu,
						apiMenu,
						dictMenu,
						appVersionMenu,
						legalMenu,
						settingMenu,
						schedulerMenu,
					},
				},
				{
					Path: "/system/logs",
					Name: "SystemLogs",
					Meta: router.Meta{
						Title:      "日志管理",
						Icon:       "ep:monitor",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						loginLogMenu,
						operationLogMenu,
					},
				},
				{
					Path: "/system/event",
					Name: "EventBus",
					Meta: router.Meta{
						Title:      "事件总线",
						Icon:       "ep:connection",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						eventWorkbenchMenu,
						eventLogMenu,
					},
				},
				{
					Path: "/system/tools",
					Name: "SystemToolbox",
					Meta: router.Meta{
						Title:      "系统工具",
						Icon:       "ri:tools-line",
						ShowParent: true,
						ShowLink:   true,
					},
					MenuType: router.MenuTypeDir,
					Children: []*router.Menu{
						passwordToolMenu,
						serverMonitorMenu,
						{
							Path: "/system/tools/codec/index",
							Name: "SystemCodecTool",
							Meta: router.Meta{
								Title:      "编码转换",
								Icon:       "ep:edit",
								ShowParent: true,
								ShowLink:   true,
							},
							MenuType: router.MenuTypeMenu,
						},
					},
				},
			},
		},
	}
}

func InitApi(app foundation.Application, appName string) {
	err := app.Invoke(func(
		engine *gin.Engine,
		enforcer *casbin.SyncedEnforcer,
		jwtSvc *jwt.JWTService,
		logService *service.LogService,
		dataScopeSvc *service.DataScopeService,
	) {
		gv1 := middleware2.ProtectedV1Group(engine, enforcer, jwtSvc, dataScopeSvc, logService)
		owl.PanicIf(registerOAuthProtocolRoutes(app, engine))
		owl.PanicIf(registerUserAndRBACRoutes(app, gv1, appName))
		owl.PanicIf(registerSystemCatalogRoutes(app, gv1, appName))
		owl.PanicIf(registerObservabilityRoutes(app, gv1, appName))
		owl.PanicIf(registerTenantAndOAuthAdminRoutes(app, gv1, appName))
	})
	owl.PanicIf(err)
}

func registerOAuthProtocolRoutes(app foundation.Application, engine *gin.Engine) error {
	return app.Invoke(func(oauthServerHandle *v1.OAuthServerHandle) {
		// 标准 OAuth 2.0 / OIDC 协议端点（直接输出 RFC 标准响应，不经过业务包装中间件）
		engine.GET("/.well-known/openid-configuration", oauthServerHandle.Discovery)
		engine.GET("/.well-known/jwks.json", oauthServerHandle.JWKS)
		oauthGroup := engine.Group("/api/v1/oauth")
		{
			oauthGroup.GET("/authorize", oauthServerHandle.Authorize)
			oauthGroup.POST("/authorize", oauthServerHandle.AuthorizeConfirm)
			oauthGroup.GET("/switch-account", oauthServerHandle.SwitchAccount)
			oauthGroup.POST("/token", oauthServerHandle.Token)
			oauthGroup.GET("/userinfo", oauthServerHandle.UserInfo)
			oauthGroup.POST("/userinfo", oauthServerHandle.UserInfo)
			oauthGroup.POST("/revoke", oauthServerHandle.Revoke)
			oauthGroup.POST("/introspect", oauthServerHandle.Introspect)
			oauthGroup.GET("/logout", oauthServerHandle.Logout)
			oauthGroup.POST("/logout", oauthServerHandle.Logout)
		}
	})
}

func registerUserAndRBACRoutes(app foundation.Application, gv1 *gin.RouterGroup, appName string) error {
	return app.Invoke(func(
		userHandle *v1.UserHandle,
		roleHandle *v1.RoleHandle,
		userGroupHandle *v1.UserGroupHandle,
		menuHandle *v1.MenuHandle,
		deptHandle *v1.DeptHandle,
		fileHandle *storage.FileHandle,
		logHandle *v1.LogHandle,
		oauthServerHandle *v1.OAuthServerHandle,
		oauthClientHandle *v1.OAuthClientHandle,
		oauthGrantHandle *v1.OAuthGrantHandle,
		captchaSvc *captcha.Service,
		userSvc *service.UserService,
		trustedDeviceRepo repository.TrustedDeviceRepositoryInterface,
	) {

		// file
		{
			r := router.NewRouteInfoBuilder(appName, fileHandle, gv1, router.MenuOption{
				ComponentName: "SystemFile",
				Path:          "/system/file/index",
				Icon:          "ep:upload",
			})
			r.Post("/files/upload", router.AccessAuthenticated, fileHandle.Upload).Name("上传文件").WithoutOperateLog().Build()
		}

		// user
		{
			r := router.NewRouteInfoBuilder(appName, userHandle, gv1, router.MenuOption{
				ComponentName: "SystemUser",
				Path:          "/system/user/index",
				Icon:          "ep:user",
			})

			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Use(middleware2.LoginCaptchaGuard(userSvc, trustedDeviceRepo, captchaSvc)).
				Post("/users/login", router.AccessPublic, userHandle.Login).Name("用户登录").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Use(captcha.GuardAlways(captchaSvc)).
				Post("/users/login/send-code", router.AccessPublic, userHandle.SendLoginCode).Name("发送登录验证码").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/users/login/code", router.AccessPublic, userHandle.LoginByEmailCode).Name("邮箱验证码登录").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/users/mfa/verify", router.AccessPublic, userHandle.VerifyMFA).Name("校验双因素认证").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/users/tenant/select", router.AccessPublic, userHandle.SelectTenant).Name("选择租户登录").WithoutOperateLog().Build()
			r.Post("/users/me/mfa", router.AccessAuthenticated, userHandle.BeginMFA).Name("开始开启双因素认证").WithoutOperateLog().Build()
			r.Post("/users/me/mfa/confirm", router.AccessAuthenticated, userHandle.ConfirmMFA).Name("确认开启双因素认证").Build()
			r.Post("/users/me/mfa/disable", router.AccessAuthenticated, userHandle.DisableMFA).Name("关闭双因素认证").Build()
			r.Get("/users/login/accounts", router.AccessPublic, userHandle.LoginAccounts).Name("选择登录账号").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second, 2)).Post("/users/login/account", router.AccessPublic, userHandle.LoginWithAccount).Name("使用已登录账号").WithoutOperateLog().Build()
			r.Post("/users/me/logout", router.AccessAuthenticated, userHandle.LogoutAccount).Name("退出当前账号").WithoutOperateLog().Build()
			r.Post("/users/logout", router.AccessPublic, userHandle.Logout).Name("退出登录").WithoutOperateLog().Build()

			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Use(captcha.GuardAlways(captchaSvc)).
				Post("/users/register/send-code", router.AccessPublic, userHandle.SendRegisterCode).Name("发送注册验证码").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/users/register", router.AccessPublic, userHandle.Register).Name("邮箱注册").WithoutOperateLog().Build()

			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Use(captcha.GuardAlways(captchaSvc)).
				Post("/users/password/send-code", router.AccessPublic, userHandle.SendResetPasswordCode).Name("发送找回密码验证码").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/users/password/verify-code", router.AccessPublic, userHandle.VerifyResetPasswordCode).Name("校验找回密码验证码").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/users/password/reset", router.AccessPublic, userHandle.ResetPasswordByEmail).Name("邮箱重置密码").WithoutOperateLog().Build()

			r.Put("/users/me", router.AccessAuthenticated, userHandle.UpdateMe).Name("更新个人信息").Build()
			r.Put("/users/me/avatar", router.AccessAuthenticated, userHandle.ChangeMyAvatar).WithoutOperateLog().Name("修改我的头像").Build()
			r.Put("/users/me/password", router.AccessAuthenticated, userHandle.ChangePassword).Name("修改我的密码").Build()
			r.Get("/users/me/menus", router.AccessAuthenticated, userHandle.GetMyMenus).Name("我的菜单").Build()
			r.Get("/users/me/permissions", router.AccessAuthenticated, userHandle.GetMyPermissions).Name("我的权限").Build()
			r.Get("/users/me/tenants", router.AccessAuthenticated, userHandle.GetMyTenants).Name("我的租户列表").WithoutOperateLog().Build()
			r.Post("/users/me/switch-tenant", router.AccessAuthenticated, userHandle.SwitchTenant).Name("切换当前租户").Build()
			r.Get("/users/me", router.AccessAuthenticated, userHandle.Me).Name("我的信息").Build()
			r.Get("/users/me/identities", router.AccessAuthenticated, oauthClientHandle.MyIdentities).Name("我的绑定身份").WithoutOperateLog().Build()
			r.Delete("/users/me/identities/:provider", router.AccessAuthenticated, oauthClientHandle.UnbindIdentity).Name("解绑第三方身份").Build()
			r.Get("/users/me/authorizations", router.AccessAuthenticated, oauthGrantHandle.MyAuthorizations).Name("我的已授权应用").WithoutOperateLog().Build()
			r.Delete("/users/me/authorizations/:id", router.AccessAuthenticated, oauthGrantHandle.RevokeMyAuthorization).Name("撤销我的授权").Build()
			r.Get("/users/me/login-logs", router.AccessAuthenticated, logHandle.MyLoginLogs).Name("我的登录记录").WithoutOperateLog().Build()
			r.Get("/users/me/sessions", router.AccessAuthenticated, oauthGrantHandle.MySessions).Name("我的登录设备").WithoutOperateLog().Build()
			r.Delete("/users/me/sessions/:sid", router.AccessAuthenticated, oauthGrantHandle.RevokeMySession).Name("下线我的登录设备").Build()
			r.Post("/users/me/sessions/revoke-others", router.AccessAuthenticated, oauthGrantHandle.RevokeOtherSessions).Name("下线其他登录设备").Build()
			r.Post("/oauth/sso-session", router.AccessAuthenticated, oauthServerHandle.SyncSSOSession).Name("同步SSO会话").WithoutOperateLog().Build()

			r.Get("/users/import-template", router.AccessAuthorized, userHandle.ImportTemplate).Name("下载用户导入模板").WithoutOperateLog().Build()
			r.Post("/users/import", router.AccessAuthorized, userHandle.Import).Name("批量导入用户").WithoutOperateLog().Build()
			r.Post("/users/import-errors/export", router.AccessAuthorized, userHandle.ExportImportErrors).Name("导出用户导入失败明细").WithoutOperateLog().Build()

			r.Post("/users/batch-delete", router.AccessAuthorized, userHandle.BatchDelete).Name("批量删除用户").Build()
			r.Put("/users/batch-status", router.AccessAuthorized, userHandle.BatchChangeStatus).Name("批量修改用户状态").Build()
			r.Put("/users/batch-roles", router.AccessAuthorized, userHandle.BatchAssignRoles).Deps(
				[]router.Dep{
					{Handler: roleHandle, Method: roleHandle.RoleOptions},
				}...,
			).Name("批量分配用户角色").Build()
			r.Put("/users/batch-dept", router.AccessAuthorized, userHandle.BatchAssignDept).Deps(
				[]router.Dep{
					{Handler: deptHandle, Method: deptHandle.Retrieve},
				}...,
			).Name("批量设置用户部门").Build()

			r.Post("/users/members", router.AccessAuthorized, userHandle.AddMember).Name("添加已有用户到当前租户").Build()
			r.Post("/users", router.AccessAuthorized, userHandle.Create).Name("创建用户").Build()
			r.Delete("/users/:id", router.AccessAuthorized, userHandle.Delete).Name("删除用户").Build()

			r.Put("/users/:id", router.AccessAuthorized, userHandle.Update).Deps(
				[]router.Dep{
					{Handler: userHandle, Method: userHandle.Detail},
				}...,
			).Name("更新用户").Build()

			r.Put("/users/:id/status", router.AccessAuthorized, userHandle.ChangeStatus).Name("启用，禁用用户").Build()

			r.Get("/users/options", router.AccessAuthenticated, userHandle.Options).Name("用户下拉选项").WithoutOperateLog().Build()
			r.Get("/users/sources", router.AccessAuthenticated, userHandle.SourceOptions).Name("用户来源选项").WithoutOperateLog().Build()
			r.Get("/users", router.AccessAuthorized, userHandle.Retrieve).Deps(
				[]router.Dep{
					{Handler: deptHandle, Method: deptHandle.Retrieve},
				}...,
			).Name("分页获取用户").Build()

			r.Get("/users/:id", router.AccessAuthorized, userHandle.Detail).Name("获取用户详情").Build()
			r.Put("/users/:id/reset", router.AccessAuthorized, userHandle.ResetPassword).Name("重置用户密码").Build()
			r.Put("/users/:id/avatar", router.AccessAuthorized, userHandle.ChangeAvatar).WithoutOperateLog().Name("修改用户头像").Build()

			r.Post("/users/:id/roles", router.AccessAuthorized, userHandle.AssignRolesToUser).Deps(
				[]router.Dep{
					{Handler: userHandle, Method: userHandle.GetRoleIdsByUserId},
					{Handler: roleHandle, Method: roleHandle.RoleOptions},
				}...,
			).Name("分配角色给用户").Build()

			r.Get("/users/:id/roles", router.AccessAuthorized, userHandle.GetRoleIdsByUserId).Name("获取用户角色").Build()
			r.Get("/users/:id/identities", router.AccessAuthorized, userHandle.GetIdentitiesByUserID).Name("获取用户绑定第三方").WithoutOperateLog().Build()

			userMenu = r.GetMenu()
		}

		// role
		{
			r := router.NewRouteInfoBuilder(appName, roleHandle, gv1, router.MenuOption{
				ComponentName: "SystemRole",
				Path:          "/system/role/index",
				Icon:          "fa-solid:users",
			})

			r.Post("/roles", router.AccessAuthorized, roleHandle.Create).Name("创建角色").Build()
			r.Delete("/roles/:id", router.AccessAuthorized, roleHandle.Delete).Name("删除角色").Build()
			r.Put("/roles/:id", router.AccessAuthorized, roleHandle.Update).Name("更新角色").Build()
			r.Put("/roles/:id/status", router.AccessAuthorized, roleHandle.ChangeStatus).Name("禁用，启用角色").Build()

			r.Get("/roles", router.AccessAuthorized, roleHandle.Retrieve).Name("角色列表").Build()
			r.Get("/roles/:id", router.AccessAuthorized, roleHandle.Detail).Name("获取角色详情").Build()
			r.Get("/roles/:id/menu-ids", router.AccessAuthorized, roleHandle.GetRoleMenuIDs).Name("获取角色拥有的菜单").Build()
			r.Get("/roles/:id/users", router.AccessAuthorized, roleHandle.GetUsersByRoleID).Name("获取角色下的用户").Build()

			r.Get("/roles-options", router.AccessAuthenticated, roleHandle.RoleOptions).Name("所有角色(id,name)").Build()

			deps := []router.Dep{
				{Handler: roleHandle, Method: roleHandle.GetRoleMenuIDs},
				{Handler: menuHandle, Method: menuHandle.Assignable},
			}
			r.Put("/roles/:id/menus", router.AccessAuthorized, roleHandle.AssignMenusToRole).Deps(deps...).Name("分配菜单给角色").Build()
			r.Put("/roles/:id/data-scope", router.AccessAuthorized, roleHandle.SaveDataScope).Name("保存角色数据权限").Build()
			roleMenu = r.GetMenu()
		}

		// user-group
		{
			r := router.NewRouteInfoBuilder(appName, userGroupHandle, gv1, router.MenuOption{
				ComponentName: "SystemUserGroup",
				Path:          "/system/user-group/index",
				Icon:          "ri:group-line",
			})

			r.Post("/user-groups", router.AccessAuthorized, userGroupHandle.Create).Name("创建用户组").Build()
			r.Delete("/user-groups/:id", router.AccessAuthorized, userGroupHandle.Delete).Name("删除用户组").Build()
			r.Put("/user-groups/:id", router.AccessAuthorized, userGroupHandle.Update).Name("更新用户组").Build()
			r.Put("/user-groups/:id/status", router.AccessAuthorized, userGroupHandle.ChangeStatus).Name("启用，禁用用户组").Build()

			r.Get("/user-groups", router.AccessAuthorized, userGroupHandle.Retrieve).Name("用户组列表").Build()
			r.Get("/user-groups-options", router.AccessAuthenticated, userGroupHandle.Options).Name("所有用户组(id,name)").Build()
			r.Get("/user-groups/:id/users", router.AccessAuthorized, userGroupHandle.GetUsersByGroupID).Name("获取用户组下的用户").Build()
			r.Get("/user-groups/:id/user-ids", router.AccessAuthorized, userGroupHandle.GetUserIDsByGroupID).Name("获取用户组的用户ID列表").Build()
			r.Put("/user-groups/:id/users", router.AccessAuthorized, userGroupHandle.AssignUsersToGroup).Name("为用户组分配用户").Build()

			userGroupMenu = r.GetMenu()
		}
	})
}

func registerSystemCatalogRoutes(app foundation.Application, gv1 *gin.RouterGroup, appName string) error {
	return app.Invoke(func(
		apiHandle *v1.ApiHandle,
		menuHandle *v1.MenuHandle,
		dictHandle *v1.DictHandle,
		areaHandle *v1.AreaHandle,
		deptHandle *v1.DeptHandle,
		userHandle *v1.UserHandle,
		positionHandle *v1.PositionHandle,
		appVersionHandle *v1.AppVersionHandle,
		legalHandle *v1.LegalHandle,
		settingHandle *v1.SettingHandle,
	) {

		// api(permission)
		{
			r := router.NewRouteInfoBuilder(appName, apiHandle, gv1, router.MenuOption{
				ComponentName: "SystemApi",
				Path:          "/system/api/index",
				Icon:          "ep:user",
			})
			r.Get("/api", router.AccessAuthorized, apiHandle.GetAll).Name("查询所有接口").Build()

			apiMenu = r.GetMenu()
		}

		// menu
		{
			r := router.NewRouteInfoBuilder(appName, menuHandle, gv1, router.MenuOption{
				ComponentName: "SystemMenu",
				Path:          "/system/menu/index",
				Icon:          "ep:menu",
			})

			r.Get("/menus/assignable", router.AccessAuthorized, menuHandle.Assignable).Name("查询可分配的菜单").Description("查询可分配的菜单（包含按钮）").Build()
			r.Get("/menus", router.AccessAuthorized, menuHandle.Menus).Name("菜单列表").Build()

			menuMenu = r.GetMenu()
		}

		// dictionary
		{
			r := router.NewRouteInfoBuilder(appName, dictHandle, gv1, router.MenuOption{
				ComponentName: "SystemDict",
				Path:          "/system/dict/index",
				Icon:          "ep:menu",
			})

			r.Get("/dict", router.AccessSuperAdmin, dictHandle.Retrieve).Name("字典列表").Build()
			r.Get("/dict/:id", router.AccessSuperAdmin, dictHandle.Detail).Name("字典详情").Build()
			r.Get("/dict/types/:type/items", router.AccessAuthenticated, dictHandle.GetItemsByType).Name("按类型获取字典项").Description("仅需登录，返回启用字典项").Build()
			r.Get("/dict/:id/item", router.AccessSuperAdmin, dictHandle.RetrieveItems).Name("获取字典项列表").Build()

			dictMenu = r.GetMenu()
		}

		// area
		{
			r := router.NewRouteInfoBuilder(appName, areaHandle, gv1, router.MenuOption{
				ComponentName: "SystemArea",
				Path:          "/system/area/index",
				Icon:          "ep:location",
			})
			r.Post("/areas/all", router.AccessAuthenticated, areaHandle.RetrieveAll).Name("查询省市区").Description("查询所有省市区数据（平铺，不构建树）").Build()
		}

		// dept
		{
			r := router.NewRouteInfoBuilder(appName, deptHandle, gv1, router.MenuOption{
				ComponentName: "Dept",
				Path:          "/system/dept/index",
				Icon:          "ep:menu",
			})

			r.Post("/dept", router.AccessAuthorized, deptHandle.Create).Name("新增部门").Build()
			r.Delete("/dept/:id", router.AccessAuthorized, deptHandle.Delete).Name("删除部门").Build()
			r.Put("/dept/:id", router.AccessAuthorized, deptHandle.Update).Name("更新部门").Build()
			r.Get("/dept", router.AccessAuthorized, deptHandle.Retrieve).Name("获取部门列表").Build()
			r.Get("/dept/:id/users", router.AccessAuthorized, userHandle.GetUsersByDeptID).Name("获取部门下的用户").Build()

			deptMenu = r.GetMenu()
		}

		// position
		{
			r := router.NewRouteInfoBuilder(appName, positionHandle, gv1, router.MenuOption{
				ComponentName: "SystemPosition",
				Path:          "/system/position/index",
				Icon:          "ep:user",
			})

			r.Post("/position", router.AccessAuthorized, positionHandle.Create).Name("创建岗位").Build()
			r.Delete("/position/:id", router.AccessAuthorized, positionHandle.Delete).Name("删除岗位").Build()
			r.Put("/position/:id", router.AccessAuthorized, positionHandle.Update).Name("更新岗位").Build()
			r.Put("/position/:id/status", router.AccessAuthorized, positionHandle.ChangeStatus).Name("修改岗位状态").Build()
			r.Get("/position", router.AccessAuthorized, positionHandle.Retrieve).Name("岗位列表").Build()
			r.Get("/position-options", router.AccessAuthenticated, positionHandle.Options).Name("所有岗位(id,name)").Build()

			positionMenu = r.GetMenu()
		}

		// app version (admin + public latest)
		{
			r := router.NewRouteInfoBuilder(appName, appVersionHandle, gv1, router.MenuOption{
				ComponentName: "SystemAppVersion",
				Path:          "/system/app-version/index",
				Icon:          "ep:upload",
			})
			r.Get("/app/upgrade", router.AccessPublic, appVersionHandle.Upgrade).Name("获取最新版本").Build()
			r.Post("/app-versions/upload", router.AccessAuthorized, appVersionHandle.Upload).Name("上传APP安装包").WithoutOperateLog().Build()
			r.Post("/app-versions", router.AccessAuthorized, appVersionHandle.Create).Name("创建APP版本").Build()
			r.Delete("/app-versions/:id", router.AccessAuthorized, appVersionHandle.Delete).Name("删除APP版本").Build()
			r.Put("/app-versions/:id", router.AccessAuthorized, appVersionHandle.Update).Name("更新APP版本").Build()
			r.Put("/app-versions/:id/status", router.AccessAuthorized, appVersionHandle.ChangeStatus).Name("修改APP版本状态").Build()
			r.Get("/app-versions", router.AccessAuthorized, appVersionHandle.Retrieve).Name("APP版本列表").Build()

			appVersionMenu = r.GetMenu()
		}

		// legal
		{
			r := router.NewRouteInfoBuilder(appName, legalHandle, gv1, router.MenuOption{
				ComponentName: "SystemLegal",
				Path:          "/system/legal/index",
				Icon:          "ep:document",
			})

			r.Get("/legal/scenes/:key", router.AccessPublic, legalHandle.PublicScene).Name("阅读场景").WithoutOperateLog().Build()
			r.Get("/legal/documents/:key/versions/:version", router.AccessPublic, legalHandle.PublicDocumentVersion).Name("历史正文").WithoutOperateLog().Build()
			r.Get("/legal/documents/:key", router.AccessPublic, legalHandle.PublicDocument).Name("当前正文").WithoutOperateLog().Build()
			r.Get("/legal/status", router.AccessAuthenticated, legalHandle.Status).Name("补签状态").WithoutOperateLog().Build()
			r.Post("/legal/acceptances", router.AccessAuthenticated, legalHandle.Accept).Name("提交同意").Build()

			r.Post("/legal/documents", router.AccessAuthorized, legalHandle.CreateDocument).Name("创建条款").Build()
			r.Put("/legal/documents/:id", router.AccessAuthorized, legalHandle.UpdateDocument).Name("更新条款").Build()
			r.Delete("/legal/documents/:id", router.AccessAuthorized, legalHandle.DeleteDocument).Name("删除条款").Build()
			r.Get("/legal/documents", router.AccessAuthorized, legalHandle.RetrieveDocuments).Name("条款列表").Build()
			r.Get("/legal/document-options", router.AccessAuthorized, legalHandle.DocumentOptions).Name("条款选项").WithoutOperateLog().Build()

			r.Post("/legal/versions", router.AccessAuthorized, legalHandle.CreateVersion).Name("创建版本草稿").Build()
			r.Put("/legal/versions/:id", router.AccessAuthorized, legalHandle.UpdateVersion).Name("更新版本草稿").Build()
			r.Delete("/legal/versions/:id", router.AccessAuthorized, legalHandle.DeleteVersion).Name("删除版本草稿").Build()
			r.Post("/legal/versions/:id/publish", router.AccessAuthorized, legalHandle.PublishVersion).Name("发布版本").Build()
			r.Get("/legal/versions", router.AccessAuthorized, legalHandle.RetrieveVersions).Name("版本列表").Build()

			r.Post("/legal/scenes", router.AccessAuthorized, legalHandle.CreateScene).Name("创建场景").Build()
			r.Put("/legal/scenes/:id", router.AccessAuthorized, legalHandle.UpdateScene).Name("更新场景").Build()
			r.Delete("/legal/scenes/:id", router.AccessAuthorized, legalHandle.DeleteScene).Name("删除场景").Build()
			r.Get("/legal/scenes", router.AccessAuthorized, legalHandle.RetrieveScenes).Name("场景列表").Build()
			r.Get("/legal/scene-options", router.AccessAuthorized, legalHandle.SceneOptions).Name("场景选项").WithoutOperateLog().Build()

			r.Get("/legal/events", router.AccessAuthorized, legalHandle.RetrieveEvents).Name("同意记录").WithoutOperateLog().Build()

			legalMenu = r.GetMenu()
		}

		{
			r := router.NewRouteInfoBuilder(appName, settingHandle, gv1, router.MenuOption{
				ComponentName: "SystemSetting",
				Path:          "/system/setting/index",
				Icon:          "ep:operation",
			})
			r.Get("/setting", router.AccessSuperAdmin, settingHandle.Retrieve).Name("读取系统配置").Build()
			r.Put("/setting", router.AccessSuperAdmin, settingHandle.Update).Name("保存系统配置").Build()
			r.Get("/setting/public", router.AccessPublic, settingHandle.Public).Name("公开系统配置").WithoutOperateLog().Build()
			settingMenu = r.GetMenu()
		}
	})
}

func registerObservabilityRoutes(app foundation.Application, gv1 *gin.RouterGroup, appName string) error {
	return app.Invoke(func(
		logHandle *v1.LogHandle,
		eventHandle *v1.EventHandle,
		schedulerHandle *v1.SchedulerHandle,
		passwordToolHandle *v1.PasswordToolHandle,
		serverMonitorHandle *v1.ServerMonitorHandle,
	) {
		// monitor
		{
			rLogin := router.NewRouteInfoBuilder(appName, logHandle, gv1, router.MenuOption{
				ComponentName: "SystemLoginLog",
				Path:          "/system/login-log/index",
				Icon:          "material-symbols-light:login-outline-rounded",
			})
			rLogin.Post("/monitor/login-logs", router.AccessAuthorized, logHandle.LoginLogs).Name("登录日志").WithoutOperateLog().Build()
			loginLogMenu = rLogin.GetMenu()

			rOper := router.NewRouteInfoBuilder(appName, logHandle, gv1, router.MenuOption{
				ComponentName: "SystemMonitorOperationLog",
				Path:          "/system/operation-log/index",
				Icon:          "twemoji:hammer-and-wrench",
			})
			rOper.Post("/monitor/operation-logs", router.AccessAuthorized, logHandle.OperationLogs).Name("操作日志").WithoutOperateLog().Build()
			operationLogMenu = rOper.GetMenu()
		}

		// event bus workbench
		{
			r := router.NewRouteInfoBuilder(appName, eventHandle, gv1, router.MenuOption{
				ComponentName: "EventBusWorkbench",
				Path:          "/system/event/workbench/index",
				Icon:          "ep:data-line",
			})
			r.Get("/events/workbench", router.AccessAuthorized, eventHandle.Workbench).Name("事件总线工作台").WithoutOperateLog().Build()
			eventWorkbenchMenu = r.GetMenu()
			eventWorkbenchMenu.Meta.Title = "工作台"
		}

		// event bus log
		{
			r := router.NewRouteInfoBuilder(appName, eventHandle, gv1, router.MenuOption{
				ComponentName: "EventBusLog",
				Path:          "/system/event/log/index",
				Icon:          "ep:list",
			})
			r.Get("/events/outbox", router.AccessAuthorized, eventHandle.RetrieveOutbox).Name("发件箱列表").WithoutOperateLog().Build()
			r.Get("/events/outbox/:id", router.AccessAuthorized, eventHandle.OutboxDetail).Name("发件箱详情").WithoutOperateLog().Build()
			r.Post("/events/outbox/:id/retry", router.AccessAuthorized, eventHandle.RetryOutbox).Name("重投发件箱事件").Build()
			r.Post("/events/cleanup", router.AccessAuthorized, eventHandle.Cleanup).Name("清理事件历史").Build()
			r.Post("/events/consumers/cleanup", router.AccessAuthorized, eventHandle.CleanupConsumers).Name("清理僵尸消费者").Build()
			r.Get("/events/inbox", router.AccessAuthorized, eventHandle.RetrieveInbox).Name("收件箱列表").WithoutOperateLog().Build()
			r.Get("/events/inbox/:id", router.AccessAuthorized, eventHandle.InboxDetail).Name("收件箱详情").WithoutOperateLog().Build()
			eventLogMenu = r.GetMenu()
			eventLogMenu.Meta.Title = "事件记录"
		}

		// scheduler
		{
			r := router.NewRouteInfoBuilder(appName, schedulerHandle, gv1, router.MenuOption{
				ComponentName: "SystemScheduler",
				Path:          "/system/scheduler/index",
				Icon:          "ep:timer",
			})
			r.Get("/scheduler/jobs", router.AccessAuthorized, schedulerHandle.RetrieveJobs).Name("定时任务列表").WithoutOperateLog().Build()
			r.Get("/scheduler/jobs/:id", router.AccessSuperAdmin, schedulerHandle.JobDetail).Name("定时任务详情").WithoutOperateLog().Build()
			r.Post("/scheduler/jobs", router.AccessSuperAdmin, schedulerHandle.CreateJob).Name("新建定时任务").Build()
			r.Put("/scheduler/jobs/:id", router.AccessSuperAdmin, schedulerHandle.UpdateJob).Name("修改定时任务").Build()
			r.Delete("/scheduler/jobs/:id", router.AccessSuperAdmin, schedulerHandle.DeleteJob).Name("删除定时任务").Build()
			r.Put("/scheduler/jobs/:id/status", router.AccessAuthorized, schedulerHandle.ChangeStatus).Name("启停定时任务").Build()
			r.Post("/scheduler/jobs/:id/trigger", router.AccessAuthorized, schedulerHandle.TriggerJob).Name("手动触发定时任务").Build()
			r.Get("/scheduler/actions", router.AccessSuperAdmin, schedulerHandle.RetrieveActions).Name("可调用方法目录").WithoutOperateLog().Build()
			r.Post("/scheduler/actions/:code/options", router.AccessSuperAdmin, schedulerHandle.ActionOptions).Name("可调用方法候选").WithoutOperateLog().Build()
			r.Get("/scheduler/runs", router.AccessAuthorized, schedulerHandle.RetrieveRuns).Name("执行记录列表").WithoutOperateLog().Build()
			r.Get("/scheduler/runs/:id", router.AccessAuthorized, schedulerHandle.RunDetail).Name("执行记录详情").WithoutOperateLog().Build()
			r.Post("/scheduler/runs/:id/retry", router.AccessAuthorized, schedulerHandle.RetryRun).Name("重试执行记录").Build()
			r.Post("/scheduler/runs/:id/cancel", router.AccessAuthorized, schedulerHandle.CancelRun).Name("取消执行记录").Build()
			r.Post("/scheduler/runs/cleanup", router.AccessAuthorized, schedulerHandle.CleanupRuns).Name("清理执行记录").Build()
			r.Post("/scheduler/cron/preview", router.AccessAuthorized, schedulerHandle.PreviewCron).Name("预览Cron执行时间").WithoutOperateLog().Build()
			r.Get("/scheduler/stats", router.AccessAuthorized, schedulerHandle.Stats).Name("定时任务汇总").WithoutOperateLog().Build()
			schedulerMenu = r.GetMenu()
			schedulerMenu.Meta.Title = "定时任务"
		}

		{
			r := router.NewRouteInfoBuilder(appName, passwordToolHandle, gv1, router.MenuOption{
				ComponentName: "SystemPasswordTool",
				Path:          "/system/tools/password/index",
				Icon:          "ep:key",
			})
			r.Post("/tools/passwords", router.AccessAuthorized, passwordToolHandle.Generate).Name("生成密码").WithoutOperateLog().Build()
			r.Post("/tools/password-hashes", router.AccessAuthorized, passwordToolHandle.Hash).Name("计算密文").WithoutOperateLog().Build()
			passwordToolMenu = r.GetMenu()
		}

		{
			r := router.NewRouteInfoBuilder(appName, serverMonitorHandle, gv1, router.MenuOption{
				ComponentName: "SystemServerMonitor",
				Path:          "/system/tools/server/index",
				Icon:          "ep:odometer",
			})
			r.Get("/tools/server", router.AccessAuthorized, serverMonitorHandle.Snapshot).Name("运行概况").WithoutOperateLog().Build()
			serverMonitorMenu = r.GetMenu()
		}
	})
}

func registerTenantAndOAuthAdminRoutes(app foundation.Application, gv1 *gin.RouterGroup, appName string) error {
	return app.Invoke(func(
		tenantHandle *v1.TenantHandle,
		tenantManagerHandle *v1.TenantManagerHandle,
		oauthClientHandle *v1.OAuthClientHandle,
		oauthGrantHandle *v1.OAuthGrantHandle,
		oauthPendingHandle *v1.OAuthPendingHandle,
		captchaSvc *captcha.Service,
	) {

		// tenant
		{
			r := router.NewRouteInfoBuilder(appName, tenantHandle, gv1, router.MenuOption{
				ComponentName: "SystemTenant",
				Path:          "/system/tenant/index",
				Icon:          "ep:office-building",
			})
			r.Post("/tenants", router.AccessSuperAdmin, tenantHandle.Create).Name("创建租户").Build()
			r.Put("/tenants/:id", router.AccessSuperAdmin, tenantHandle.Update).Name("更新租户").Build()
			r.Delete("/tenants/:id", router.AccessSuperAdmin, tenantHandle.Delete).Name("删除租户").Build()
			r.Put("/tenants/:id/status", router.AccessSuperAdmin, tenantHandle.ChangeStatus).Name("启停租户").Build()
			r.Get("/tenants", router.AccessSuperAdmin, tenantHandle.Retrieve).Name("租户列表").Build()
			r.Get("/tenants/:id", router.AccessSuperAdmin, tenantHandle.Detail).Name("租户详情").Build()
			r.Get("/tenants/:id/users", router.AccessSuperAdmin, tenantHandle.ListMembers).Name("租户成员列表").WithoutOperateLog().Build()
			r.Post("/tenants/:id/users", router.AccessSuperAdmin, tenantHandle.UpsertMember).Name("添加或更新租户成员").Build()
			r.Delete("/tenants/:id/users/:userId", router.AccessSuperAdmin, tenantHandle.RemoveMember).Name("移除租户成员").Build()
			r.Put("/tenants/:id/admin", router.AccessSuperAdmin, tenantHandle.SetAdmin).Name("指定租户超级管理员").Build()
			tenantMenu = r.GetMenu()
			tenantMenu.Meta.Title = "租户列表"
		}

		// tenant-manager (跨租户组织授权管理)
		{
			r := router.NewRouteInfoBuilder(appName, tenantManagerHandle, gv1, router.MenuOption{
				ComponentName: "TenantManager",
				Path:          "/tenant/manager/index",
				Icon:          "ri:shield-user-line",
			})
			r.Get("/tenant-managers", router.AccessSuperAdmin, tenantManagerHandle.Retrieve).Name("组织授权列表").WithoutOperateLog().Build()
			r.Get("/tenant-managers/options", router.AccessSuperAdmin, tenantManagerHandle.Options).Name("组织授权选项").WithoutOperateLog().Build()
			r.Post("/tenant-managers", router.AccessSuperAdmin, tenantManagerHandle.Create).Name("创建或分配组织管理权限").Build()
			r.Put("/tenant-managers/:userId", router.AccessSuperAdmin, tenantManagerHandle.Update).Name("更新用户可管理组织").Build()
			r.Put("/tenant-managers/:userId/status", router.AccessSuperAdmin, tenantManagerHandle.ChangeStatus).Name("启停组织管理权限").Build()
			r.Delete("/tenant-managers/:userId", router.AccessSuperAdmin, tenantManagerHandle.Delete).Name("撤销组织管理权限").Build()
			tenantManagerMenu = r.GetMenu()
			tenantManagerMenu.Meta.Title = "租户授权"
		}

		// OAuth 2.0 客户端应用管理
		{
			r := router.NewRouteInfoBuilder(appName, oauthClientHandle, gv1, router.MenuOption{
				ComponentName: "SystemOAuthClient",
				Path:          "/system/oauth-client/index",
				Icon:          "ep:connection",
			})
			r.Get("/oauth-clients", router.AccessAuthorized, oauthClientHandle.Retrieve).Name("OAuth应用列表").WithoutOperateLog().Build()
			r.Post("/oauth-clients", router.AccessAuthorized, oauthClientHandle.Create).Name("创建OAuth应用").Build()
			r.Put("/oauth-clients/:id", router.AccessAuthorized, oauthClientHandle.Update).Name("更新OAuth应用").Build()
			r.Delete("/oauth-clients/:id", router.AccessAuthorized, oauthClientHandle.Delete).Name("删除OAuth应用").Build()
			r.Post("/oauth-clients/:id/reset-secret", router.AccessAuthorized, oauthClientHandle.ResetSecret).Name("重置OAuth密钥").Build()
			r.Post("/oauth-clients/:id/revoke-all", router.AccessAuthorized, oauthGrantHandle.RevokeAllByClient).Name("撤销应用全部授权").Build()
			oauthClientMenu = r.GetMenu()
		}

		// OAuth 2.0 授权记录与撤销
		{
			r := router.NewRouteInfoBuilder(appName, oauthGrantHandle, gv1, router.MenuOption{
				ComponentName: "SystemOAuthGrant",
				Path:          "/system/oauth-grant/index",
				Icon:          "ri:key-2-line",
			})
			r.Get("/oauth-grants", router.AccessAuthorized, oauthGrantHandle.Retrieve).Name("授权记录列表").WithoutOperateLog().Build()
			r.Delete("/oauth-grants/revoked", router.AccessAuthorized, oauthGrantHandle.ClearRevoked).Name("清除失效授权记录").Build()
			r.Post("/oauth-grants/:id/revoke", router.AccessAuthorized, oauthGrantHandle.Revoke).Name("撤销OAuth授权").Build()
			oauthGrantMenu = r.GetMenu()
		}

		// 统一认证 SSO 在线会话
		{
			r := router.NewRouteInfoBuilder(appName, oauthGrantHandle, gv1, router.MenuOption{
				ComponentName: "SystemSSOSession",
				Path:          "/system/sso-session/index",
				Icon:          "ri:computer-line",
			})
			r.Get("/sso-sessions", router.AccessAuthorized, oauthGrantHandle.ListSSOSessions).Name("SSO在线会话列表").WithoutOperateLog().Build()
			r.Delete("/sso-sessions/:sid", router.AccessAuthorized, oauthGrantHandle.RevokeSSOSession).Name("强制下线SSO会话").Build()
			r.Post("/sso-sessions/revoke-all", router.AccessAuthorized, oauthGrantHandle.RevokeAllSSOSessions).Name("一键全部下线SSO会话").Build()
			ssoSessionMenu = r.GetMenu()
			// 与 OAuth 授权记录共用处理器，模块名相同，菜单标题必须显式区分。
			ssoSessionMenu.Meta.Title = "SSO在线会话"
		}

		// 第三方登录未绑定时的关联/建号引导接口
		{
			r := router.NewRouteInfoBuilder(appName, oauthPendingHandle, gv1, router.MenuOption{})
			r.Get("/oauth/pending/:token", router.AccessPublic, oauthPendingHandle.GetPending).Name("获取待绑定第三方信息").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Use(captcha.GuardAlways(captchaSvc)).
				Post("/oauth/pending/send-bind-code", router.AccessPublic, oauthPendingHandle.SendBindCode).Name("发送第三方绑定验证码").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/oauth/pending/bind", router.AccessPublic, oauthPendingHandle.BindExisting).Name("验证并绑定已有账号").WithoutOperateLog().Build()
			r.Use(middleware.RateLimiter(time.Second*1, 2)).
				Post("/oauth/pending/create", router.AccessPublic, oauthPendingHandle.CreateNew).Name("创建独立新账号").WithoutOperateLog().Build()
		}
	})
}
