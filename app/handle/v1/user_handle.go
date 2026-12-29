package v1

import (
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/ssocookie"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

var _ router.Handler = (*UserHandle)(nil)
var _ router.CrudHandler = (*UserHandle)(nil)

type UserHandle struct {
	userSvc     *service.UserService
	roleSvc     *service.RoleService
	menuRepo    *router.MenuRepository
	oauthSvc    *service.OAuthServerService
	identitySvc *service.UserIdentityService
}

func (i *UserHandle) SetOAuthServerService(s *service.OAuthServerService) {
	i.oauthSvc = s
}

func (i *UserHandle) ModuleName() (string, string) {
	return "user", "用户管理"
}

func NewUserHandle(
	userService *service.UserService,
	roleService *service.RoleService,
	manager *router.MenuRepository,
	identitySvc *service.UserIdentityService,
) *UserHandle {
	return &UserHandle{
		userSvc:     userService,
		roleSvc:     roleService,
		menuRepo:    manager,
		identitySvc: identitySvc,
	}
}

// @Summary		创建用户
// @Description	创建一个新的用户账户
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.CreateUserReq	true	"用户创建请求"
// @Success		200		{object}	router.Resp				"操作成功"
// @Failure		400		{object}	router.Resp				"参数错误"
// @Failure		500		{object}	router.Resp				"服务器内部错误"
// @Router			/api/v1/users [POST]
func (i *UserHandle) Create(ctx *gin.Context) {
	req := new(service.CreateUserReq)
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}

	err := i.userSvc.CreateUser(ctx.Request.Context(), req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		删除用户
// @Description	根据用户ID删除用户
// @Tags			用户管理
// @Produce		json
// @Param			id	path		int			true	"用户ID"
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/users/{id} [DELETE]
func (i *UserHandle) Delete(ctx *gin.Context) {

	id := cast.ToUint(ctx.Param("id"))
	err := i.userSvc.DeleteUser(ctx.Request.Context(), id)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) Detail(ctx *gin.Context) {
	user, err := i.userSvc.GetUserDetail(ctx.Request.Context(), cast.ToUint(ctx.Param("id")))
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, user)
}

// GetUsersByDeptID 按部门列出成员，包含下级部门，并套数据范围。
func (i *UserHandle) GetUsersByDeptID(ctx *gin.Context) {
	page := cast.ToInt(ctx.DefaultQuery("page", "1"))
	pageSize := cast.ToInt(ctx.DefaultQuery("pageSize", "10"))

	count, list, err := i.userSvc.RetrieveUsersByDeptID(ctx.Request.Context(), cast.ToUint(ctx.Param("id")), page, pageSize)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.PageSuccess(ctx, count, page, pageSize, list)
}

// @Summary		更新用户
// @Description	根据用户ID更新用户信息
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			id		path		int						true	"用户ID"
// @Param			request	body		service.UpdateUserReq	true	"用户更新请求"
// @Success		200		{object}	router.Resp				"操作成功"
// @Failure		400		{object}	router.Resp				"参数错误"
// @Failure		500		{object}	router.Resp				"服务器内部错误"
// @Router			/api/v1/users/{id} [PUT]
func (i *UserHandle) Update(ctx *gin.Context) {

	req := new(service.UpdateUserReq)
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	id := cast.ToUint(ctx.Param("id"))
	req.ID = id

	err := i.userSvc.UpdateUser(ctx.Request.Context(), req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		修改用户状态
// @Description	启用或禁用指定用户
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			id		path		int				true	"用户ID"
// @Param			request	body		db.ChangeStatus	true	"状态修改请求"
// @Success		200		{object}	router.Resp		"操作成功"
// @Failure		400		{object}	router.Resp		"参数错误"
// @Failure		500		{object}	router.Resp		"服务器内部错误"
// @Router			/api/v1/users/{id}/status [PUT]
func (i *UserHandle) ChangeStatus(ctx *gin.Context) {
	req := new(db.ChangeStatus)
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	id := cast.ToUint(ctx.Param("id"))
	req.ID = id

	err := i.userSvc.ChangeUserStatus(ctx.Request.Context(), req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		获取用户列表
// @Description	分页获取用户列表
// @Tags			用户管理
// @Produce		json
// @Param			page		query		int				false	"页码"
// @Param			pageSize	query		int				false	"每页数量"
// @Param			keyword		query		string			false	"综合关键词（登录名、昵称模糊）"
// @Param			username		query		string			false	"用户名模糊"
// @Param			source		query		string			false	"来源，本地用户传 local"
// @Success		200			{object}	router.PageResp	"操作成功"
// @Failure		500			{object}	router.Resp		"服务器内部错误"
// @Router			/api/v1/users [GET]
func (i *UserHandle) Retrieve(ctx *gin.Context) {
	var req service.RetrieveUserReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		router.BadRequest(ctx, "参数绑定失败")
		return
	}
	if !router.BindSort(ctx, usersOrder, req.PageReq) {
		return
	}

	count, list, err := i.userSvc.RetrieveUsers(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.PageSuccess(ctx, count, req.Page, req.PageSize, list)
}

// @Summary		用户下拉选项
// @Description	返回当前租户下启用状态的轻量用户列表（仅需登录）
// @Tags			用户管理
// @Produce		json
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/users/options [GET]
func (i *UserHandle) Options(ctx *gin.Context) {
	list, err := i.userSvc.ListUserOptions(ctx.Request.Context())
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, list)
}

// @Summary		用户来源选项
// @Description	返回已有用户的来源，供列表筛选
// @Tags			用户管理
// @Produce		json
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/users/sources [GET]
func (i *UserHandle) SourceOptions(ctx *gin.Context) {
	list, err := i.userSvc.ListUserSourceOptions(ctx.Request.Context())
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, list)
}

// @Summary		分配角色给用户
// @Description	为指定用户分配角色
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			id		path		int							true	"用户ID"
// @Param			request	body		service.AssignRoleToUser	true	"分配角色请求"
// @Success		200		{object}	router.Resp					"操作成功"
// @Failure		400		{object}	router.Resp					"参数错误"
// @Failure		500		{object}	router.Resp					"服务器内部错误"
// @Router			/api/v1/users/{id}/roles [POST]
func (i *UserHandle) AssignRolesToUser(ctx *gin.Context) {
	req := new(service.AssignRoleToUser)
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = cast.ToUint(ctx.Param("id"))
	if err := i.userSvc.AssignRoleToUser(ctx.Request.Context(), req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		获取用户角色ID列表
// @Description	查询指定用户的角色ID列表
// @Tags			用户管理
// @Produce		json
// @Param			id	path		int			true	"用户ID"
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/users/{id}/roles [GET]
func (i *UserHandle) GetRoleIdsByUserId(ctx *gin.Context) {

	userID := cast.ToUint(ctx.Param("id"))
	ids, err := i.userSvc.GetUserRoleIDs(ctx.Request.Context(), userID)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, ids)
}

type userIdentityResp struct {
	model.UserIdentity
	RawJSON string `json:"raw_json"`
}

// @Summary		获取用户绑定的第三方身份
// @Description	查询指定用户已绑定的第三方账号列表
// @Tags			用户管理
// @Produce		json
// @Param			id	path		int			true	"用户ID"
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/users/{id}/identities [GET]
func (i *UserHandle) GetIdentitiesByUserID(ctx *gin.Context) {
	userID := cast.ToUint(ctx.Param("id"))
	list, err := i.identitySvc.ListByUserID(ctx.Request.Context(), userID)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	resp := make([]userIdentityResp, 0, len(list))
	for _, item := range list {
		resp = append(resp, userIdentityResp{
			UserIdentity: item,
			RawJSON:      item.RawJSON,
		})
	}
	router.Success(ctx, resp)
}

// @Summary		分配菜单/权限给用户
// @Description	为指定用户分配菜单/权限（按角色关联）
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			id		path		int							true	"用户ID"
// @Param			request	body		service.AssignRoleToUser	true	"分配请求"
// @Success		200		{object}	router.Resp					"操作成功"
// @Failure		400		{object}	router.Resp					"参数错误"
// @Failure		500		{object}	router.Resp					"服务器内部错误"
// @Router			/api/v1/users/{id}/menus [POST]
func (i *UserHandle) AssignMenuToUser(ctx *gin.Context) {
	req := new(service.AssignRoleToUser)
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = cast.ToUint(ctx.Param("id"))
	if err := i.userSvc.AssignRoleToUser(ctx.Request.Context(), req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		获取当前用户菜单
// @Description	根据用户角色返回可见菜单列表。app 为空时返回全部；多个子系统用逗号分隔，如 app=user,sms。
// @Tags			用户管理
// @Produce		json
// @Param			app	query		string		false	"子系统名称，多个用逗号分隔"
// @Success		200	{object}	router.Resp	"操作成功"
// @Router			/api/v1/users/me/menus [GET]
func (i *UserHandle) GetMyMenus(ctx *gin.Context) {
	app := strings.Join(ctx.QueryArray("app"), ",")
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	var menus []*router.Menu
	switch {
	case current.IsSuperAdmin && current.TenantID == "":
		menus = tenant.FilterMenusForPlatformMode(i.menuRepo.GetMenuWithoutBtn())
	case current.IsSuperAdmin:
		menus = i.menuRepo.GetMenuWithoutBtn()
	case current.IsTenantAdmin:
		menus = tenant.FilterMenusForTenant(i.menuRepo.GetMenuWithoutBtn(), false)
	default:
		menus = i.userSvc.GetUserMenus(ctx.Request.Context(), current.ID, false)
	}
	router.Success(ctx, router.FilterMenusBySubApp(menus, app))
}

// @Summary		获取当前用户权限
// @Description	返回当前登录用户的权限标识列表
// @Tags			用户管理
// @Produce		json
// @Success		200	{object}	router.Resp{Data=[]string}	"操作成功"
// @Router			/api/v1/users/me/permissions [GET]
func (i *UserHandle) GetMyPermissions(ctx *gin.Context) {
	user, _ := ctx.Get("user")
	u := user.(*model.User)

	permissions, err := i.userSvc.GetMyPermissions(ctx.Request.Context(), u.ID, u.IsSuperAdmin, u.IsTenantAdmin)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, permissions)
}

// @Summary		修改我的密码
// @Description	用户自行修改密码
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.ChangePasswordReq	true	"修改密码请求"
// @Success		200		{object}	router.Resp					"操作成功"
// @Failure		400		{object}	router.Resp					"参数错误"
// @Failure		500		{object}	router.Resp					"服务器内部错误"
// @Router			/api/v1/users/me/password [PUT]
func (i *UserHandle) ChangePassword(ctx *gin.Context) {
	var req service.ChangePasswordReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	uVal, _ := ctx.Get("user")
	user := uVal.(*model.User)
	req.UserID = user.ID
	reqCtx := ctx.Request.Context()
	if user.IsSuperAdmin || user.IsDelegatedAdmin {
		reqCtx = tenant.WithGlobalUser(reqCtx)
	}
	if err := i.userSvc.ChangeUserPassword(reqCtx, &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		重置用户密码（仅超管）
// @Description	仅超管可用，直接重置指定用户密码
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			id		path		int							true	"用户ID"
// @Param			request	body		service.ResetPasswordReq	true	"重置密码请求"
// @Success		200		{object}	router.Resp					"操作成功"
// @Failure		400		{object}	router.Resp					"参数错误"
// @Failure		500		{object}	router.Resp					"服务器内部错误"
// @Router			/api/v1/users/{id}/reset [PUT]
func (i *UserHandle) ResetPassword(ctx *gin.Context) {
	var req service.ResetPasswordReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}

	req.UserID = cast.ToUint(ctx.Param("id"))
	if err := i.userSvc.ResetUserPassword(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		修改用户头像
// @Description	管理员修改指定用户头像
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			id		path		int	true	"用户ID"
// @Param			request	body		service.ChangeAvatarReq	true	"头像请求（avatar 为图片 URL）"
// @Success		200		{object}	router.Resp				"操作成功"
// @Router			/api/v1/users/{id}/avatar [PUT]
func (i *UserHandle) ChangeAvatar(ctx *gin.Context) {
	var req service.ChangeAvatarReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = cast.ToUint(ctx.Param("id"))
	if err := i.userSvc.ChangeUserAvatar(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		用户登录
// @Description	使用用户名与密码进行登录
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.LoginReq	true	"登录请求"
// @Success		200		{object}	router.Resp			"登录成功"
// @Failure		400		{object}	router.Resp			"参数错误"
// @Failure		500		{object}	router.Resp			"服务器内部错误"
// @Router			/api/v1/users/login [POST]
func (i *UserHandle) Login(ctx *gin.Context) {
	var req service.LoginReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}

	login, err := i.userSvc.Login(ctx.Request.Context(), &req, &service.LoginContext{
		IP:        ctx.ClientIP(),
		UserAgent: ctx.GetHeader("User-Agent"),
	})
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	i.attachSSOSession(ctx, login)
	router.Success(ctx, login)
}

func (i *UserHandle) Logout(ctx *gin.Context) {
	if i.oauthSvc != nil {
		if sid, err := ctx.Cookie(service.SSOSessionCookieName); err == nil && sid != "" {
			_ = i.oauthSvc.LogoutSSOSession(ctx.Request.Context(), i.oauthSvc.Issuer(requestOrigin(ctx)), sid)
		}
	}
	clearSSOSessionCookie(ctx, i.oauthSvc)
	router.Success(ctx, nil)
}

// @Summary		发送注册验证码
// @Description	向邮箱发送注册验证码
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.SendRegisterCodeReq	true	"发送验证码请求"
// @Success		200		{object}	router.Resp					"操作成功"
// @Failure		400		{object}	router.Resp					"参数错误"
// @Router			/api/v1/users/register/send-code [POST]
func (i *UserHandle) SendRegisterCode(ctx *gin.Context) {
	var req service.SendRegisterCodeReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.SendRegisterCode(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

// @Summary		邮箱注册
// @Description	使用邮箱验证码完成注册
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.EmailRegisterReq	true	"注册请求"
// @Success		200		{object}	router.Resp				"操作成功"
// @Failure		400		{object}	router.Resp				"参数错误"
// @Router			/api/v1/users/register [POST]
func (i *UserHandle) Register(ctx *gin.Context) {
	var req service.EmailRegisterReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.RegisterByEmail(ctx.Request.Context(), &req, ctx.ClientIP()); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) SendResetPasswordCode(ctx *gin.Context) {
	var req service.SendResetPasswordCodeReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.SendResetPasswordCode(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) VerifyResetPasswordCode(ctx *gin.Context) {
	var req service.VerifyResetPasswordCodeReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.VerifyResetPasswordCode(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) ResetPasswordByEmail(ctx *gin.Context) {
	var req service.ResetPasswordByEmailReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.ResetPasswordByEmail(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) SendLoginCode(ctx *gin.Context) {
	var req service.SendLoginCodeReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.SendLoginCode(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) LoginByEmailCode(ctx *gin.Context) {
	var req service.EmailCodeLoginReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	login, err := i.userSvc.LoginByEmailCode(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	i.attachSSOSession(ctx, login)
	router.Success(ctx, login)
}

func (i *UserHandle) VerifyMFA(ctx *gin.Context) {
	var req service.VerifyMFAReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	login, err := i.userSvc.VerifyMFA(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	i.attachSSOSession(ctx, login)
	router.Success(ctx, login)
}

func (i *UserHandle) SelectTenant(ctx *gin.Context) {
	var req service.SelectTenantReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	login, err := i.userSvc.SelectLoginTenant(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	i.attachSSOSession(ctx, login)
	router.Success(ctx, login)
}

func (i *UserHandle) GetMyTenants(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	resp, err := i.userSvc.GetMyTenants(ctx.Request.Context(), current.ID)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, resp)
}

func (i *UserHandle) SwitchTenant(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	var req service.SwitchTenantReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	login, err := i.userSvc.SwitchTenant(ctx.Request.Context(), current.ID, &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	i.attachSSOSession(ctx, login)
	router.Success(ctx, login)
}

func (i *UserHandle) AddMember(ctx *gin.Context) {
	var req service.AddTenantMemberReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.AddMemberToCurrentTenant(ctx.Request.Context(), &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) BeginMFA(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	view, err := i.userSvc.BeginMFA(ctx.Request.Context(), current.ID)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, view)
}

func (i *UserHandle) ConfirmMFA(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	var req service.ConfirmMFAReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	result, err := i.userSvc.ConfirmMFA(ctx.Request.Context(), current.ID, req.Code)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, result)
}

func (i *UserHandle) DisableMFA(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	var req service.DisableMFAReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	if err := i.userSvc.DisableMFA(ctx.Request.Context(), current.ID, req.Code); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}

func (i *UserHandle) attachSSOSession(ctx *gin.Context, login *service.LoginResp) {
	if i.oauthSvc == nil || login == nil || login.AccessToken == "" || login.User == nil || login.ID == 0 {
		return
	}
	ttl := 24 * time.Hour
	cookieMaxAge := 0
	if login.RememberMe {
		ttl = 30 * 24 * time.Hour
		cookieMaxAge = 30 * 24 * 3600
	}
	sid, err := i.oauthSvc.CreateSSOSessionWithTTL(tenant.WithID(ctx.Request.Context(), login.TenantID), login.ID, ctx.ClientIP(), ctx.GetHeader("User-Agent"), ttl)
	if err != nil {
		return
	}
	ssocookie.Set(ctx, i.oauthSvc, login.TenantID, login.ID, sid, cookieMaxAge)
}

// @Summary		获取当前用户信息
// @Description	从数据库返回当前登录用户的完整信息（含头像）
// @Tags			用户管理
// @Produce		json
// @Success		200	{object}	router.Resp{Data=model.User}	"操作成功"
// @Router			/api/v1/users/me [GET]
func (i *UserHandle) Me(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	reqCtx := ctx.Request.Context()
	if current.IsSuperAdmin || current.IsDelegatedAdmin {
		reqCtx = tenant.WithGlobalUser(reqCtx)
	}
	user, err := i.userSvc.GetMe(reqCtx, current.ID)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	user.TenantID = current.TenantID
	user.IsTenantAdmin = current.IsTenantAdmin
	user.IsDelegatedAdmin = current.IsDelegatedAdmin
	router.Success(ctx, user)
}

// @Summary		更新当前用户个人资料
// @Description	当前登录用户更新自己的昵称、邮箱、手机号、性别、简介
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.UpdateMyProfileReq	true	"个人资料"
// @Success		200		{object}	router.Resp{Data=model.User}	"操作成功"
// @Router			/api/v1/users/me [PUT]
func (i *UserHandle) UpdateMe(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	if current.IsSuperAdmin || current.ID == 0 {
		router.Fail(ctx, errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "内置平台管理员不支持修改个人资料"))
		return
	}
	var req service.UpdateMyProfileReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = current.ID
	reqCtx := ctx.Request.Context()
	if current.IsDelegatedAdmin {
		reqCtx = tenant.WithGlobalUser(reqCtx)
	}
	user, err := i.userSvc.UpdateMyProfile(reqCtx, &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, user)
}

// @Summary		修改当前用户头像
// @Description	当前登录用户修改自己的头像
// @Tags			用户管理
// @Accept			json
// @Produce		json
// @Param			request	body		service.ChangeAvatarReq	true	"头像请求"
// @Success		200		{object}	router.Resp				"操作成功"
// @Router			/api/v1/users/me/avatar [PUT]
func (i *UserHandle) ChangeMyAvatar(ctx *gin.Context) {
	value, _ := ctx.Get("user")
	current := value.(*model.User)
	if current.IsSuperAdmin || current.ID == 0 {
		router.Fail(ctx, errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "内置平台管理员不支持修改头像"))
		return
	}
	var req service.ChangeAvatarReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		router.Fail(ctx, err)
		return
	}
	req.UserID = current.ID
	reqCtx := ctx.Request.Context()
	if current.IsDelegatedAdmin {
		reqCtx = tenant.WithGlobalUser(reqCtx)
	}
	if err := i.userSvc.ChangeUserAvatar(reqCtx, &req); err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, nil)
}
