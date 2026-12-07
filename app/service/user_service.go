package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/cast"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	errContract "bit-labs.cn/owl/contract/errors"
	contractEvent "bit-labs.cn/owl/contract/event"
	mailerContract "bit-labs.cn/owl/contract/mailer"
	"bit-labs.cn/owl/provider/captcha"
	"bit-labs.cn/owl/provider/conf"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/mailer"
	owlredis "bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	"bit-labs.cn/owl/utils"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/golang-module/carbon"
	"github.com/jinzhu/copier"
	"gorm.io/gorm"
)

var (
	ErrLogin = errors.New("用户名或密码错误")
)

const (
	CodeUserExists        = "USER_EXISTS"
	CodeUserNotFound      = "USER_NOT_FOUND"
	CodeEmailCodeInvalid  = "EMAIL_CODE_INVALID"
	CodeEmailCodeTooOften = "EMAIL_CODE_TOO_OFTEN"
	CodeEmailSendFailed   = "EMAIL_SEND_FAILED"
	CodeRegisterDisabled  = "REGISTER_DISABLED"

	registerCodeKeyPrefix  = "register:code:"
	registerCooldownPrefix = "register:cooldown:"
	registerCodeLength     = 6
	registerCodeTTL        = 10 * time.Minute
)

func UserExists() *errContract.BizError {
	return errContract.NewBizError(CodeUserExists, "用户已存在")
}

func UserNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeUserNotFound, "用户不存在")
}

func EmailCodeInvalid() *errContract.BizError {
	return errContract.NewBizError(CodeEmailCodeInvalid, "邮箱验证码错误或已过期")
}

func EmailCodeTooOften() *errContract.BizError {
	return errContract.NewBizError(CodeEmailCodeTooOften, "发送过于频繁，请稍后再试")
}

func EmailSendFailed() *errContract.BizError {
	return errContract.NewBizError(CodeEmailSendFailed, "邮件发送失败")
}

func RegisterDisabled() *errContract.BizError {
	return errContract.NewBizError(CodeRegisterDisabled, "注册已关闭")
}

type UserBatchFields struct {
	Username string `json:"username" validate:"required,min=2,max=32" label:"用户名"` // 用户名
	NickName string `json:"nickName" validate:"omitempty,max=32" label:"昵称"`       // 昵称
	Email    string `json:"email" validate:"omitempty,email" label:"邮箱"`           // 邮箱
	Phone    string `json:"phone" validate:"omitempty,numeric" label:"手机号"`        // 手机号
	Remark   string `json:"remark" validate:"omitempty,max=255" label:"备注"`        // 备注
	Status   int    `json:"status" validate:"omitempty,oneof=1 2 3" label:"状态"`    // 状态(1启用,2禁用,3待审核)
	Sex      int    `json:"sex" validate:"omitempty,oneof=1 2 3" label:"性别"`       // 性别(1男,2女,3未知)
	Source   string `json:"source" validate:"omitempty,max=32" label:"来源"`         // 来源
	SourceID string `json:"sourceId" validate:"omitempty,max=64" label:"来源ID"`     // 来源ID
	DeptID   string `json:"parentId" validate:"omitempty" label:"归属部门"`            // 归属部门ID
}

// CreateUserReq 创建用户
type CreateUserReq struct {
	UserBatchFields
	Password  string `json:"password" validate:"required,min=6,max=64" label:"密码"` // 密码
	SourceRaw string `json:"-"`                                                    // 第三方登录原始信息，仅服务内部写入
}

type UpdateUserReq struct {
	ID uint `json:"id,string,omitempty"` // 用户ID
	UserBatchFields
}

type RetrieveUserReq struct {
	router.PageReq
	// Keyword 综合搜索：登录名、昵称同时模糊匹配（与 UsernameLike 互斥，优先 Keyword）
	Keyword      string `json:"keyword" form:"keyword" validate:"omitempty,max=64" label:"关键词"`
	UsernameLike string `json:"username" form:"username" validate:"omitempty,max=64" label:"用户名"` // 用户名模糊
	PhoneLike    string `json:"phone" form:"phone" validate:"omitempty,max=32" label:"手机号"`       // 手机号模糊
	Status       int    `json:"status" form:"status" validate:"omitempty,oneof=1 2" label:"状态"`   // 状态
	DeptID       string `json:"deptId" form:"deptId" validate:"omitempty"`                        // 部门筛选
	Source       string `json:"source" form:"source" validate:"omitempty,max=32" label:"来源"`      // 来源。后台添加传 local
}

// UserSourceOption 来源下拉中的一项。
type UserSourceOption struct {
	Value  string `json:"value"`  // 查询参数
	Stored string `json:"stored"` // 用户记录上的 source
	Label  string `json:"label"`
}

type LoginReq struct {
	Username string          `json:"username" validate:"required" label:"用户名"` // 用户名
	Password string          `json:"password" validate:"required" label:"密码"`  // 密码
	DeviceID string          `json:"deviceId" validate:"omitempty,max=64" label:"设备指纹"`
	Captcha  *captcha.Answer `json:"captcha" validate:"omitempty" label:"验证码"`
}

// LoginContext 登录请求上下文（由 handle 注入）
type LoginContext struct {
	IP        string
	UserAgent string
}

// LoginSuccessEvent 用户登录成功事件载荷
type LoginSuccessEvent struct {
	// Ctx 仅用于进程内透传，不参与序列化：事件经消息总线跨进程投递，消费端用 handler 的 ctx
	Ctx          context.Context `json:"-"`
	UserID       uint
	Username     string
	IsSuperAdmin bool
	IP           string
	UserAgent    string
	LoginTime    string
}

// SendRegisterCodeReq 发送注册验证码
type SendRegisterCodeReq struct {
	Email   string          `json:"email" validate:"required,email" label:"邮箱"`
	Captcha *captcha.Answer `json:"captcha" validate:"omitempty" label:"图形验证码"`
}

// EmailRegisterReq 邮箱注册
type EmailRegisterReq struct {
	Email    string          `json:"email" validate:"required,email" label:"邮箱"`
	Code     string          `json:"code" validate:"required,len=6" label:"验证码"`
	Password string          `json:"password" validate:"required,min=6,max=64" label:"密码"`
	NickName string          `json:"nickName" validate:"omitempty,max=32" label:"昵称"`
	Captcha  *captcha.Answer `json:"captcha" validate:"omitempty" label:"图形验证码"`
}

type LoginResp struct {
	*model.User
	AccessToken string `json:"accessToken,omitempty"` // 访问令牌
}

type ChangePasswordReq struct {
	UserID      uint   `json:"userId,string"`                                            // 用户ID
	OldPassword string `json:"oldPassword" validate:"required,min=6,max=64" label:"旧密码"` // 旧密码
	NewPassword string `json:"newPassword" validate:"required,min=6,max=64" label:"新密码"` // 新密码
}

// ResetPasswordReq 超管重置用户密码
type ResetPasswordReq struct {
	UserID      uint   `json:"userId,string" validate:"required" label:"用户ID"`           // 用户ID
	NewPassword string `json:"newPassword" validate:"required,min=6,max=64" label:"新密码"` // 新密码
}

type AssignPermissionReq struct {
	PermissionIds []uint `json:"permissionIds"`             // 权限ID列表
	UserId        uint   `json:"userId" binding:"required"` // 用户ID
}

// AssignMenuToUser 分配菜单给用户
type AssignMenuToUser struct {
	UserID  uint     `json:"userId,string"` // 用户id
	MenuIDs []string `json:"menuIds"`       // 菜单列表
}

type AssignRolesReq struct {
	UserID  uint   `json:"userId,string"` // 用户id
	RoleIDs []uint `json:"roleIds"`       // 角色ids
}

type UserService struct {
	db         *gorm.DB
	menuManger *router.MenuRepository
	jwtSvc     *jwt.JWTService
	db.BaseRepository[model.User]
	roleSvc           *RoleService
	userRepo          repository.UserRepositoryInterface
	deptRepo          repository.DeptRepositoryInterface
	roleRepo          repository.RoleRepositoryInterface
	trustedDeviceRepo repository.TrustedDeviceRepositoryInterface
	eventBus          contractEvent.EventBus
	configure         *conf.Configure
	locker            owlredis.LockerFactory
	validate          *validatorv10.Validate
	redisClient       redis.UniversalClient
	mailer            *mailer.MailerManager
	settings          *SettingService
	dataScope         *DataScopeService
}

func NewUserService(
	roleSvc *RoleService,
	userRepo repository.UserRepositoryInterface,
	deptRepo repository.DeptRepositoryInterface,
	roleRepo repository.RoleRepositoryInterface,
	trustedDeviceRepo repository.TrustedDeviceRepositoryInterface,
	tx *gorm.DB,
	eventBus contractEvent.EventBus,
	configure *conf.Configure,
	jwtSvc *jwt.JWTService,
	menuManager *router.MenuRepository,
	locker owlredis.LockerFactory,
	validate *validatorv10.Validate,
	redisClient redis.UniversalClient,
	mailerMgr *mailer.MailerManager,
	settings *SettingService,
	dataScope *DataScopeService,
) *UserService {
	return &UserService{
		db:                tx,
		roleSvc:           roleSvc,
		userRepo:          userRepo,
		deptRepo:          deptRepo,
		roleRepo:          roleRepo,
		trustedDeviceRepo: trustedDeviceRepo,
		BaseRepository:    db.NewBaseRepository[model.User](tx),
		eventBus:          eventBus,
		configure:         configure,
		jwtSvc:            jwtSvc,
		menuManger:        menuManager,
		locker:            locker,
		validate:          validate,
		redisClient:       redisClient,
		mailer:            mailerMgr,
		settings:          settings,
		dataScope:         dataScope,
	}
}

// Login 用户登录
func (i *UserService) Login(ctx context.Context, req *LoginReq, loginCtx *LoginContext) (resp *LoginResp, err error) {
	if err := i.validate.Struct(req); err != nil {
		return nil, err
	}

	user, err := i.GetUserByName(ctx, req.Username)
	if err != nil {
		return nil, err
	}

	ip := ""
	ua := ""
	if loginCtx != nil {
		ip = loginCtx.IP
		ua = loginCtx.UserAgent
	}

	if ok := utils.BcryptCheck(req.Password, user.Password); !ok {
		return nil, ErrLogin
	}

	token, err := i.jwtSvc.GenerateToken(user)
	if err != nil {
		return nil, err
	}

	if req.DeviceID != "" {
		i.recordTrustedDevice(ctx, user.ID, req.DeviceID, ip, ua, captcha.VerifiedFromContext(ctx))
	}

	loginEvt, err := contractEvent.NewEvent(event.UserLoginSuccess, &LoginSuccessEvent{
		Ctx:          ctx,
		UserID:       user.ID,
		Username:     user.Username,
		IsSuperAdmin: user.IsSuperAdmin,
		IP:           ip,
		UserAgent:    ua,
		LoginTime:    carbon.Now().ToDateTimeString(),
	}, contractEvent.WithPriority(contractEvent.PriorityHigh))
	if err != nil {
		return nil, err
	}
	// 登录成功事件与登录本身一起落库：写不进发件箱就不放行登录，避免登录日志永远缺失。
	if err = i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return i.eventBus.PublishTx(ctx, tx, loginEvt)
	}); err != nil {
		return nil, err
	}

	return &LoginResp{
		User:        user,
		AccessToken: token,
	}, nil
}

// recordTrustedDevice 登录成功后更新可信设备记录
func (i *UserService) recordTrustedDevice(ctx context.Context, userID uint, deviceID, ip, ua string, captchaVerified bool) {
	now := time.Now()
	record := &model.TrustedDevice{
		UserID:      userID,
		DeviceID:    deviceID,
		LastIP:      ip,
		LastUA:      ua,
		LastLoginAt: now,
	}

	if captchaVerified {
		record.VerifiedAt = now
	} else {
		existing, err := i.trustedDeviceRepo.WithContext(ctx).FindByUserAndDevice(userID, deviceID)
		if err == nil {
			record.VerifiedAt = existing.VerifiedAt
		} else {
			record.VerifiedAt = now
		}
	}

	_ = i.trustedDeviceRepo.WithContext(ctx).Upsert(record)
}

// LoginByThirdParty 第三方用户登录。sourceRaw 非空时覆盖该用户保存的原始资料。
func (i *UserService) LoginByThirdParty(ctx context.Context, username, provider, sourceID, sourceRaw string) (resp *LoginResp, err error) {

	thirdProvider, err := i.userRepo.WithContext(ctx).GetByNameAndThirdProvider(username, provider, sourceID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sourceRaw) != "" {
		if err = i.userRepo.WithContext(ctx).UpdateSourceRaw(thirdProvider.ID, sourceRaw); err != nil {
			return nil, err
		}
		thirdProvider.SourceRaw = sourceRaw
	}

	token, err := i.jwtSvc.GenerateToken(&thirdProvider)
	return &LoginResp{
		User:        &thirdProvider,
		AccessToken: token,
	}, err
}

// GetUserByName 根据用户名查找用户
func (i *UserService) GetUserByName(ctx context.Context, name string) (*model.User, error) {

	var adminLoginReq LoginReq
	err := i.configure.GetConfig("app.admin", &adminLoginReq)
	if err != nil {
		return nil, err
	}

	// 查找用户，优先从配置里面找admin
	var user model.User
	if name == adminLoginReq.Username {
		user = model.NewSuperUser()
		user.Password = adminLoginReq.Password
	} else {
		// 从数据库查找用户
		user, err = i.userRepo.WithContext(ctx).GetByName(name)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrLogin
		}
	}

	return &user, nil
}

// GetMe 从数据库加载当前用户完整信息（含头像）
func (i *UserService) GetMe(ctx context.Context, userID uint) (*model.User, error) {
	return i.userRepo.WithContext(ctx).FindById(userID)
}

// GetMyPermissions 获取当前用户的权限标识列表
func (i *UserService) GetMyPermissions(ctx context.Context, userID uint, isSuperAdmin bool) ([]string, error) {
	if isSuperAdmin {
		return []string{"*:*:*"}, nil
	}

	user, err := i.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return nil, err
	}

	roleIDs := user.GetRoleIDs()
	menuIDs := i.roleSvc.GetRolesMenuIDs(ctx, roleIDs...)
	return i.menuManger.GetPermissionsByMenuIDs(menuIDs...), nil
}

// GetUserMenus 获取用户菜单
func (i *UserService) GetUserMenus(ctx context.Context, userID uint) []*router.Menu {

	user, err := i.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return nil
	}

	menuIDs := i.roleSvc.GetRolesMenuIDs(ctx, user.GetRoleIDs()...)

	menus := i.menuManger.GetMenuByMenuIDs(menuIDs...)
	return menus
}

// AssignRoleToUser 分配角色给用户
func (i *UserService) AssignRoleToUser(ctx context.Context, req *AssignRoleToUser) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	if err := i.ensureUsersInScope(ctx, req.UserID); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:assign-roles:" + cast.ToString(req.UserID)); err != nil {
		return err
	}
	defer l.Unlock()

	roles := db.GetModelsByIDs[model.Role](req.RoleIDs)

	user, err := i.userRepo.WithContext(ctx).FindById(req.UserID)
	if err != nil {
		return err
	}

	user.SetRoles(roles)

	assignEvt, err := contractEvent.NewEvent(event.AssignRoleToUser, req, contractEvent.WithPriority(contractEvent.PriorityHigh))
	if err != nil {
		return err
	}

	// 用户角色与「角色变更」事件同事务：提交后 Cansbin 授权必定被同步，不会出现角色改了权限没跟上。
	return i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := repository.NewUserRepository(tx).Save(user); err != nil {
			return err
		}
		return i.eventBus.PublishTx(ctx, tx, assignEvt)
	})
}

// GetUserRoleIDs 获取用户的角色IDs
func (i *UserService) GetUserRoleIDs(ctx context.Context, id uint) ([]string, error) {
	if err := i.ensureUsersInScope(ctx, id); err != nil {
		return nil, err
	}

	user, err := i.userRepo.WithContext(ctx).FindById(id)
	if err != nil {
		return nil, err
	}

	return user.GetRoleIDs(), nil
}

// ChangeUserPassword 修改用户密码
func (i *UserService) ChangeUserPassword(ctx context.Context, req *ChangePasswordReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:change-pwd:" + cast.ToString(req.UserID)); err != nil {
		return err
	}
	defer l.Unlock()

	user, err := i.userRepo.WithContext(ctx).FindById(req.UserID)
	if err != nil {
		return err
	}

	err = user.ChangePassword(req.OldPassword, req.NewPassword)
	if err != nil {
		return err
	}
	return i.userRepo.WithContext(ctx).Save(user)
}

// ResetUserPassword 超管重置用户密码（不校验旧密码）
func (i *UserService) ResetUserPassword(ctx context.Context, req *ResetPasswordReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	if err := i.ensureUsersInScope(ctx, req.UserID); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:reset-pwd:" + cast.ToString(req.UserID)); err != nil {
		return err
	}
	defer l.Unlock()

	user, err := i.userRepo.WithContext(ctx).FindById(req.UserID)
	if err != nil {
		return err
	}
	user.SetPassword(req.NewPassword)

	return i.userRepo.WithContext(ctx).Save(user)
}

type ChangeAvatarReq struct {
	UserID uint   `json:"userId,string" validate:"required" label:"用户ID"`
	Avatar string `json:"avatar" validate:"required,url" label:"头像"`
}

// ChangeUserAvatar 修改用户头像
func (i *UserService) ChangeUserAvatar(ctx context.Context, req *ChangeAvatarReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	if err := i.ensureUsersInScope(ctx, req.UserID); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:avatar:" + cast.ToString(req.UserID)); err != nil {
		return err
	}
	defer l.Unlock()

	user, err := i.userRepo.WithContext(ctx).FindById(req.UserID)
	if err != nil {
		return err
	}
	user.SetAvatar(req.Avatar)

	return i.userRepo.WithContext(ctx).Save(user)
}

// RetrieveUsers 获取用户列表
func (i *UserService) RetrieveUsers(ctx context.Context, req *RetrieveUserReq) (count int, list []model.User, err error) {
	if err = i.validate.Struct(req); err != nil {
		return 0, nil, err
	}

	scope, scoped, err := i.userDataScope(ctx)
	if err != nil {
		return 0, nil, err
	}

	deptID := req.DeptID
	req.DeptID = ""

	kw := strings.TrimSpace(req.Keyword)
	type userListFilter struct {
		router.PageReq
		UsernameLike string
		PhoneLike    string
		Status       int
		DeptID       string
	}
	flt := userListFilter{
		PageReq:      req.PageReq,
		UsernameLike: req.UsernameLike,
		PhoneLike:    req.PhoneLike,
		Status:       req.Status,
		DeptID:       req.DeptID,
	}
	if kw != "" {
		// 由 Keyword 统一匹配登录名+昵称，避免仅 username 时搜不到“显示名”
		flt.UsernameLike = ""
	}

	c, u, e := i.userRepo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		if kw != "" {
			like := "%" + kw + "%"
			tx.Where("(admin_user.username LIKE ? OR admin_user.nickname LIKE ?)", like, like)
		}
		db.AppendWhereFromStruct(tx, &flt)
		tx.Preload("Roles")
		tx.Preload("Depts")
		applyUserSourceFilter(tx, req.Source)
		tx.Order("created_at desc")

		if deptID != "" {
			deptIDs := i.getDescendantDeptIDs(ctx, cast.ToUint(deptID))
			tx.Where("admin_user.id IN (?)",
				i.db.Table("admin_user_dept").Select("user_id").Where("dept_id IN ?", deptIDs))
		}
		if scoped {
			scope.ApplyUsers(tx)
		}
	})

	req.DeptID = deptID
	return cast.ToInt(c), u, e
}

// ListUserSourceOptions 返回已有用户的来源，供列表下拉筛选。
func (i *UserService) ListUserSourceOptions(ctx context.Context) ([]UserSourceOption, error) {
	sources, err := i.userRepo.WithContext(ctx).ListSources()
	if err != nil {
		return nil, err
	}
	return listUserSourceOptions(sources), nil
}

func listUserSourceOptions(sources []string) []UserSourceOption {
	seen := map[string]struct{}{}
	opts := make([]UserSourceOption, 0, len(sources))
	for _, source := range sources {
		value := model.UserSourceQueryValue(source)
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		opts = append(opts, UserSourceOption{
			Value:  value,
			Stored: source,
			Label:  model.UserSourceLabel(source),
		})
	}
	sort.Slice(opts, func(i, j int) bool {
		ri, rj := sourceOptionRank(opts[i].Stored), sourceOptionRank(opts[j].Stored)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(opts[i].Label) < strings.ToLower(opts[j].Label)
	})
	return opts
}

func sourceOptionRank(stored string) int {
	switch strings.TrimSpace(stored) {
	case model.UserSourceLocal:
		return 0
	case model.UserSourcePhoneRegister:
		return 1
	case model.UserSourceEmailRegister:
		return 2
	default:
		return 3
	}
}

func applyUserSourceFilter(tx *gorm.DB, query string) {
	stored, ok := model.ParseUserSourceQuery(strings.TrimSpace(query))
	if !ok {
		return
	}
	if stored == model.UserSourceLocal {
		tx.Where("(admin_user.source = ? OR admin_user.source IS NULL)", model.UserSourceLocal)
		return
	}
	tx.Where("admin_user.source = ?", stored)
}

// getDescendantDeptIDs 收集指定部门及所有子孙部门的 ID 集合
func (i *UserService) getDescendantDeptIDs(ctx context.Context, deptID uint) []uint {
	var allDepts []model.Dept
	if err := i.db.WithContext(ctx).Select("id, parent_id").Find(&allDepts).Error; err != nil {
		return []uint{deptID}
	}

	childrenMap := make(map[uint][]uint)
	for _, d := range allDepts {
		childrenMap[uint(d.ParentId)] = append(childrenMap[uint(d.ParentId)], d.ID)
	}

	result := []uint{deptID}
	queue := []uint{deptID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, childID := range childrenMap[current] {
			result = append(result, childID)
			queue = append(queue, childID)
		}
	}
	return result
}

// GetUserDetail 读取单个用户，校验目标用户是否在当前登录用户的数据范围内。
func (i *UserService) GetUserDetail(ctx context.Context, id uint) (*model.User, error) {
	if err := i.ensureUsersInScope(ctx, id); err != nil {
		return nil, err
	}
	return i.userRepo.WithContext(ctx).FindById(id)
}

// RetrieveUsersByDeptID 按部门获取用户列表，包含下级部门。
func (i *UserService) RetrieveUsersByDeptID(ctx context.Context, deptID uint, page, pageSize int) (count int, list []model.User, err error) {
	if deptID == 0 {
		return 0, []model.User{}, nil
	}
	scope, scoped, err := i.userDataScope(ctx)
	if err != nil {
		return 0, nil, err
	}
	if scoped && !scope.Unrestricted && !scope.AllowsDept(deptID) {
		return 0, []model.User{}, nil
	}

	deptIDs := i.getDescendantDeptIDs(ctx, deptID)
	c, u, e := i.userRepo.WithContext(ctx).Retrieve(page, pageSize, func(tx *gorm.DB) {
		tx.Preload("Roles")
		tx.Preload("Depts")
		// 用 IN 子查询而不是 JOIN，避免一个用户属于多个匹配部门时重复计数。
		tx.Where("admin_user.id IN (?)",
			i.db.Table("admin_user_dept").Select("user_id").Where("dept_id IN ?", deptIDs))
		tx.Order("created_at desc")
		if scoped {
			scope.ApplyUsers(tx)
		}
	})
	return cast.ToInt(c), u, e
}

// RetrieveUsersByRoleID 按角色获取用户列表
func (i *UserService) RetrieveUsersByRoleID(ctx context.Context, roleID uint, page, pageSize int) (count int, list []model.User, err error) {
	scope, scoped, err := i.userDataScope(ctx)
	if err != nil {
		return 0, nil, err
	}

	c, u, e := i.userRepo.WithContext(ctx).Retrieve(page, pageSize, func(tx *gorm.DB) {
		tx.Joins("JOIN admin_user_role aur ON aur.user_id = admin_user.id AND aur.role_id = ?", roleID)
		tx.Preload("Roles")
		tx.Order("created_at desc")
		if scoped {
			scope.ApplyUsers(tx)
		}
	})

	return cast.ToInt(c), u, e
}

// CreateUser 创建用户
func (i *UserService) CreateUser(ctx context.Context, req *CreateUserReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:create"); err != nil {
		return err
	}
	defer l.Unlock()

	// 归属部门必须落在数据范围内；受限用户不能建无部门的用户，否则自己看不到。
	if err := i.ensureDeptInScope(ctx, req.DeptID, true); err != nil {
		return err
	}

	// 创建前做唯一性校验，避免 repository 直接返回“业务已存在”错误。
	if i.userRepo.WithContext(ctx).Unique(0, req.Username, req.Source, req.SourceID) {
		return UserExists()
	}

	var user model.User
	err := copier.Copy(&user, req)
	if err != nil {
		return err
	}
	user.SetPassword(req.Password)

	if req.DeptID != "" {
		user.Depts = db.GetModelsByIDs[model.Dept]([]string{req.DeptID})
	}

	if err = i.userRepo.WithContext(ctx).Save(&user); err != nil {
		return err
	}
	return err
}

// SendRegisterCode 发送邮箱注册验证码
func (i *UserService) SendRegisterCode(ctx context.Context, req *SendRegisterCodeReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	if err := i.ensureRegisterOpen(ctx); err != nil {
		return err
	}
	codeTTL, cooldown, err := i.registerTiming(ctx)
	if err != nil {
		return err
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if i.userRepo.WithContext(ctx).UniqueByEmail(0, email) {
		return UserExists()
	}

	cooldownKey := registerCooldownPrefix + email
	ok, err := i.redisClient.SetNX(ctx, cooldownKey, "1", cooldown).Result()
	if err != nil {
		return err
	}
	if !ok {
		return EmailCodeTooOften()
	}

	code, err := generateNumericCode(registerCodeLength)
	if err != nil {
		return err
	}

	codeKey := registerCodeKeyPrefix + email
	if err = i.redisClient.Set(ctx, codeKey, code, codeTTL).Err(); err != nil {
		return err
	}

	minutes := int(codeTTL.Minutes())
	subject := "注册验证码"
	body := fmt.Sprintf("您的注册验证码为：%s，%d 分钟内有效。如非本人操作请忽略。", code, minutes)
	htmlBody := fmt.Sprintf("<p>您的注册验证码为：<strong>%s</strong>，%d 分钟内有效。</p><p>如非本人操作请忽略。</p>", code, minutes)

	if err = i.mailer.Send(ctx, &mailerContract.Message{
		To:      []string{email},
		Subject: subject,
		Body:    body,
		HTML:    htmlBody,
	}); err != nil {
		_ = i.redisClient.Del(ctx, codeKey).Err()
		return EmailSendFailed()
	}

	return nil
}

// RegisterByEmail 邮箱验证码注册
func (i *UserService) RegisterByEmail(ctx context.Context, req *EmailRegisterReq, registerIP string) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	if err := i.ensureRegisterOpen(ctx); err != nil {
		return err
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	code := strings.TrimSpace(req.Code)

	l := i.locker.New()
	if err := l.Lock("user:register:" + email); err != nil {
		return err
	}
	defer l.Unlock()

	codeKey := registerCodeKeyPrefix + email
	stored, err := i.redisClient.Get(ctx, codeKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return EmailCodeInvalid()
		}
		return err
	}
	if stored != code {
		return EmailCodeInvalid()
	}

	if i.userRepo.WithContext(ctx).UniqueByEmail(0, email) {
		return UserExists()
	}
	if i.userRepo.WithContext(ctx).Unique(0, email, model.UserSourceEmailRegister, "") {
		return UserExists()
	}

	now := time.Now()
	user := model.User{
		Username:   email,
		Email:      email,
		Nickname:   req.NickName,
		Status:     model.UserStatusEnabled,
		Source:     model.UserSourceEmailRegister,
		RegisterIP: registerIP,
		VerifiedAt: &now,
	}
	if user.Nickname == "" {
		user.Nickname = email
	}
	user.SetPassword(req.Password)

	if err = i.userRepo.WithContext(ctx).Save(&user); err != nil {
		return err
	}

	_ = i.redisClient.Del(ctx, codeKey).Err()
	return nil
}

// Register 注册用户（保留兼容，请使用 RegisterByEmail）
func (i *UserService) Register(ctx context.Context, req *model.User) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	if err := i.ensureRegisterOpen(ctx); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:register"); err != nil {
		return err
	}
	defer l.Unlock()

	var user model.User
	err := copier.Copy(&user, req)
	if err != nil {
		return err
	}

	return i.userRepo.WithContext(ctx).Save(&user)
}

func (i *UserService) ensureRegisterOpen(ctx context.Context) error {
	open, err := i.settings.Bool(ctx, subsystemAdmin, keyRegisterEnabled)
	if err != nil {
		return err
	}
	if !open {
		return RegisterDisabled()
	}
	return nil
}

func (i *UserService) registerTiming(ctx context.Context) (ttl, cooldown time.Duration, err error) {
	seconds, err := i.settings.Int(ctx, subsystemAdmin, keyRegisterCooldownSeconds)
	if err != nil {
		return 0, 0, err
	}
	return registerCodeTTL, time.Duration(seconds) * time.Second, nil
}

func generateNumericCode(length int) (string, error) {
	const digits = "0123456789"
	var sb strings.Builder
	for n := 0; n < length; n++ {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		if err != nil {
			return "", err
		}
		sb.WriteByte(digits[num.Int64()])
	}
	return sb.String(), nil
}

// UpdateUser 更新用户
func (i *UserService) UpdateUser(ctx context.Context, req *UpdateUserReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	if err := i.ensureUsersInScope(ctx, req.ID); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:update:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	if err := i.ensureDeptInScope(ctx, req.DeptID, true); err != nil {
		return err
	}

	// 更新前做唯一性校验：当 (username, source, source_id) 存在且不是自身记录时返回“已存在”业务异常。
	if i.userRepo.WithContext(ctx).Unique(req.ID, req.Username, req.Source, req.SourceID) {
		return UserExists()
	}

	user, err := i.userRepo.WithContext(ctx).FindById(req.ID)
	if err != nil {
		return err
	}

	err = copier.Copy(&user, req)
	if err != nil {
		return err
	}

	if req.DeptID != "" {
		user.Depts = db.GetModelsByIDs[model.Dept]([]string{req.DeptID})
	} else {
		user.Depts = []model.Dept{}
	}

	return i.userRepo.WithContext(ctx).Save(user)
}

// ChangeUserStatus 修改用户状态
func (i *UserService) ChangeUserStatus(ctx context.Context, req *db.ChangeStatus) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	if err := i.ensureUsersInScope(ctx, req.ID); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:status:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	return i.BaseRepository.ChangeStatus(req)
}

func (i *UserService) DeleteUser(ctx context.Context, id uint) error {
	if err := i.ensureUsersInScope(ctx, id); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:delete:" + cast.ToString(id)); err != nil {
		return err
	}
	defer l.Unlock()

	err := i.BaseRepository.Delete(id)
	return err
}

// userDataScope 有登录用户时解析数据范围。没有登录用户的内部调用不套范围。
func (i *UserService) userDataScope(ctx context.Context) (DataScope, bool, error) {
	if i.dataScope == nil {
		return DataScope{}, false, nil
	}
	return i.dataScope.ResolveActor(ctx)
}

// ensureDeptInScope 校验用户填写的归属部门是否在当前登录用户的范围内。
// deptID 为空时：requireDept=true 且范围受限则拒绝，避免建出范围内看不到的用户。
func (i *UserService) ensureDeptInScope(ctx context.Context, deptID string, requireDept bool) error {
	if i.dataScope == nil {
		return nil
	}
	scope, ok, err := i.dataScope.ResolveActor(ctx)
	if err != nil || !ok || scope.Unrestricted {
		return err
	}

	trimmed := strings.TrimSpace(deptID)
	if trimmed == "" || trimmed == "0" {
		if requireDept {
			return DataScopeDenied()
		}
		return nil
	}
	if !scope.AllowsDept(cast.ToUint(trimmed)) {
		return DataScopeDenied()
	}
	return nil
}

// ensureUsersInScope 确认这些用户都在当前登录用户的数据范围内。
func (i *UserService) ensureUsersInScope(ctx context.Context, ids ...uint) error {
	scope, ok, err := i.userDataScope(ctx)
	if err != nil || !ok || scope.Unrestricted {
		return err
	}

	for _, id := range ids {
		user, err := i.userRepo.WithContext(ctx).FindById(id)
		if err != nil {
			return err
		}

		deptIDs := make([]uint, 0, len(user.Depts))
		for _, dept := range user.Depts {
			deptIDs = append(deptIDs, dept.ID)
		}
		if !scope.AllowsUser(user.ID, deptIDs) {
			return DataScopeDenied()
		}
	}
	return nil
}
