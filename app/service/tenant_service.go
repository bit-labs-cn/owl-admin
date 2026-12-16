package service

import (
	"context"
	"strings"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	contractEvent "bit-labs.cn/owl/contract/event"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/jinzhu/copier"
	"gorm.io/gorm"
)

const (
	CodeTenantExists        = "TENANT_EXISTS"
	CodeTenantNotFound      = "TENANT_NOT_FOUND"
	CodeTenantDefault       = "TENANT_PLATFORM_LOCKED"
	CodeTenantAdminRequired = "TENANT_ADMIN_REQUIRED"
)

func TenantAdminRequired() *errContract.BizError {
	return errContract.NewBizError(CodeTenantAdminRequired, "每个租户至少需要保留一名超级管理员")
}

func TenantExists() *errContract.BizError {
	return errContract.NewBizError(CodeTenantExists, "租户编码已存在")
}

func TenantNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeTenantNotFound, "租户不存在")
}

func TenantPlatformLocked() *errContract.BizError {
	return errContract.NewBizError(CodeTenantDefault, "平台默认租户不允许停用或删除")
}

type CreateTenantReq struct {
	Code          string `json:"code" validate:"required,alphanum,min=2,max=64" label:"租户编码"`
	Name          string `json:"name" validate:"required,min=2,max=128" label:"租户名称"`
	Status        int    `json:"status" validate:"omitempty,oneof=1 2" label:"状态"`
	ContactName   string `json:"contactName" validate:"omitempty,max=64" label:"联系人"`
	ContactPhone  string `json:"contactPhone" validate:"omitempty,max=32" label:"联系电话"`
	Remark        string `json:"remark" validate:"omitempty,max=255" label:"备注"`
	AdminUserID   uint   `json:"adminUserId,string" validate:"omitempty" label:"已有管理员用户ID"`
	AdminUsername string `json:"adminUsername" validate:"omitempty,min=2,max=32" label:"初始管理员账号"`
	AdminPassword string `json:"adminPassword" validate:"omitempty,min=6,max=64" label:"初始管理员密码"`
}

type TenantMemberReq struct {
	UserID  uint `json:"userId,string" validate:"required,gt=0" label:"用户ID"`
	IsAdmin bool `json:"isAdmin"`
	Status  int  `json:"status" validate:"omitempty,oneof=1 2" label:"状态"`
}

type RetrieveTenantMembersReq struct {
	router.PageReq
	TenantCode string `json:"-" validate:"required" label:"租户编码"`
	Username   string `json:"username" form:"username" validate:"omitempty,max=64" label:"用户名/昵称"`
}

type TenantStatusReq struct {
	Code   string `json:"code"`
	Status int    `json:"status" validate:"required,oneof=1 2" label:"状态"`
}

type SetTenantAdminReq struct {
	UserID   uint   `json:"userId,string" validate:"omitempty" label:"已有用户ID"`
	Username string `json:"username" validate:"omitempty,min=2,max=32" label:"管理员账号"`
	Password string `json:"password" validate:"omitempty,min=6,max=64" label:"管理员密码"`
}

type TenantView struct {
	model.Tenant
	AdminUserID   uint   `json:"adminUserId,string,omitempty"`
	AdminUsername string `json:"adminUsername,omitempty"`
	AdminNickname string `json:"adminNickname,omitempty"`
	AdminCount    int    `json:"adminCount"`
}

type UpdateTenantReq struct {
	Code         string `json:"code" validate:"required" label:"租户编码"`
	Name         string `json:"name" validate:"required,min=2,max=128" label:"租户名称"`
	Status       int    `json:"status" validate:"omitempty,oneof=1 2" label:"状态"`
	ContactName  string `json:"contactName" validate:"omitempty,max=64" label:"联系人"`
	ContactPhone string `json:"contactPhone" validate:"omitempty,max=32" label:"联系电话"`
	Remark       string `json:"remark" validate:"omitempty,max=255" label:"备注"`
}

type RetrieveTenantReq struct {
	router.PageReq
	CodeLike string `json:"code" form:"code" validate:"omitempty,max=64" label:"租户编码"`
	NameLike string `json:"name" form:"name" validate:"omitempty,max=128" label:"租户名称"`
	Status   int    `json:"status" form:"status" validate:"omitempty,oneof=1 2" label:"状态"`
}

// TenantService 管理租户生命周期，并在开户时初始化租户管理员与发布开户事件。
type TenantService struct {
	db       *gorm.DB
	repo     repository.TenantRepositoryInterface
	eventBus contractEvent.EventBus
	locker   redis.LockerFactory
	validate *validatorv10.Validate
}

func NewTenantService(
	d *gorm.DB,
	repo repository.TenantRepositoryInterface,
	eventBus contractEvent.EventBus,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *TenantService {
	return &TenantService{
		db:       d,
		repo:     repo,
		eventBus: eventBus,
		locker:   locker,
		validate: validate,
	}
}

func (s *TenantService) CreateTenant(ctx context.Context, req *CreateTenantReq) (*model.Tenant, error) {
	if err := s.validate.Struct(req); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(req.Code)
	l := s.locker.New()
	if err := l.Lock("tenant:create:" + code); err != nil {
		return nil, err
	}
	defer l.Unlock()

	if s.repo.WithContext(ctx).UniqueCode(code) {
		return nil, TenantExists()
	}

	status := req.Status
	if status == 0 {
		status = model.TenantStatusEnabled
	}
	adminUsername := strings.TrimSpace(req.AdminUsername)
	if req.AdminUserID == 0 && len([]rune(adminUsername)) < 2 {
		return nil, errContract.NewBizError("TENANT_ADMIN_USERNAME_REQUIRED", "新建租户管理员时请填写至少两个字符的账号")
	}
	if req.AdminUserID == 0 && strings.TrimSpace(req.AdminPassword) == "" {
		return nil, errContract.NewBizError("TENANT_ADMIN_PASSWORD_REQUIRED", "新建租户管理员时必须填写初始密码")
	}

	item := &model.Tenant{
		Code:         code,
		Name:         strings.TrimSpace(req.Name),
		Status:       status,
		ContactName:  strings.TrimSpace(req.ContactName),
		ContactPhone: strings.TrimSpace(req.ContactPhone),
		Remark:       strings.TrimSpace(req.Remark),
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		tenantCtx := tenant.WithID(ctx, item.Code)

		adminUser, err := resolveTenantAdminUser(tenantCtx, tx, item.Name, req.AdminUserID, adminUsername, req.AdminPassword)
		if err != nil {
			return err
		}

		if err := tx.WithContext(tenantCtx).Create(&model.TenantUser{
			UserID:  adminUser.ID,
			Status:  model.TenantStatusEnabled,
			IsAdmin: true,
		}).Error; err != nil {
			return err
		}

		if s.eventBus == nil {
			return nil
		}
		evt, err := contractEvent.NewEvent(event.TenantCreated, map[string]any{
			"code": item.Code,
			"name": item.Name,
		})
		if err != nil {
			return err
		}
		return s.eventBus.PublishTx(tenantCtx, tx, evt)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *TenantService) UpdateTenant(ctx context.Context, req *UpdateTenantReq) error {
	req.Code = strings.TrimSpace(req.Code)
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	l := s.locker.New()
	if err := l.Lock("tenant:update:" + req.Code); err != nil {
		return err
	}
	defer l.Unlock()

	item, err := s.repo.WithContext(ctx).Detail(req.Code)
	if err != nil {
		return TenantNotFound()
	}
	if item.IsPlatform && req.Status == model.TenantStatusDisabled {
		return TenantPlatformLocked()
	}
	update := *req
	if update.Status == 0 {
		update.Status = item.Status
	}
	if err := copier.Copy(item, &update); err != nil {
		return err
	}
	return s.repo.WithContext(ctx).Save(item)
}

func (s *TenantService) ChangeStatus(ctx context.Context, req *TenantStatusReq) error {
	req.Code = strings.TrimSpace(req.Code)
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	l := s.locker.New()
	if err := l.Lock("tenant:status:" + req.Code); err != nil {
		return err
	}
	defer l.Unlock()

	item, err := s.repo.WithContext(ctx).Detail(req.Code)
	if err != nil {
		return TenantNotFound()
	}
	if item.IsPlatform && req.Status != model.TenantStatusEnabled {
		return TenantPlatformLocked()
	}
	return s.repo.WithContext(ctx).ChangeStatus(req.Code, req.Status)
}

func (s *TenantService) DeleteTenant(ctx context.Context, code string) error {
	code = strings.TrimSpace(code)
	l := s.locker.New()
	if err := l.Lock("tenant:delete:" + code); err != nil {
		return err
	}
	defer l.Unlock()

	item, err := s.repo.WithContext(ctx).Detail(code)
	if err != nil {
		return TenantNotFound()
	}
	if item.IsPlatform {
		return TenantPlatformLocked()
	}
	return s.repo.WithContext(ctx).Delete(code)
}

func (s *TenantService) Detail(ctx context.Context, code string) (*TenantView, error) {
	item, err := s.repo.WithContext(ctx).Detail(strings.TrimSpace(code))
	if err != nil {
		return nil, err
	}
	views, err := s.attachAdminSummaries(ctx, []model.Tenant{*item})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *TenantService) RetrieveTenants(ctx context.Context, req *RetrieveTenantReq) (int64, []TenantView, error) {
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	count, list, err := s.repo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("is_platform desc, created_at desc, code asc")
	})
	if err != nil {
		return 0, nil, err
	}
	views, err := s.attachAdminSummaries(ctx, list)
	return count, views, err
}

func (s *TenantService) attachAdminSummaries(ctx context.Context, list []model.Tenant) ([]TenantView, error) {
	views := make([]TenantView, len(list))
	if len(list) == 0 {
		return views, nil
	}
	codes := make([]string, 0, len(list))
	for idx, item := range list {
		views[idx] = TenantView{Tenant: item}
		codes = append(codes, item.Code)
	}
	type adminRow struct {
		TenantID     string `gorm:"column:tenant_id"`
		UserID       uint   `gorm:"column:user_id"`
		Username     string `gorm:"column:username"`
		Nickname     string `gorm:"column:nickname"`
		IsSuperAdmin bool   `gorm:"column:is_super_admin"`
	}
	var rows []adminRow
	if err := s.db.WithContext(tenant.WithGlobalUser(tenant.WithID(ctx, ""))).
		Table("admin_tenant_user tu").
		Select("tu.tenant_id, tu.user_id, u.username, u.nickname, u.is_super_admin").
		Joins("JOIN admin_user u ON u.id = tu.user_id AND u.deleted_at IS NULL").
		Where("tu.tenant_id IN ? AND tu.is_admin = ? AND tu.status = ? AND tu.deleted_at IS NULL", codes, true, model.TenantStatusEnabled).
		Order("u.is_super_admin DESC, tu.id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	firstByTenant := make(map[string]adminRow, len(codes))
	countByTenant := make(map[string]int, len(codes))
	for _, r := range rows {
		countByTenant[r.TenantID]++
		if _, ok := firstByTenant[r.TenantID]; !ok {
			firstByTenant[r.TenantID] = r
		}
	}
	for idx := range views {
		code := views[idx].Code
		views[idx].AdminCount = countByTenant[code]
		if primary, ok := firstByTenant[code]; ok {
			views[idx].AdminUserID = primary.UserID
			views[idx].AdminUsername = primary.Username
			views[idx].AdminNickname = primary.Nickname
		}
	}
	return views, nil
}

func (s *TenantService) ListMembers(ctx context.Context, req *RetrieveTenantMembersReq) (int64, []repository.TenantMemberItem, error) {
	req.TenantCode = strings.TrimSpace(req.TenantCode)
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	tenantCtx := tenant.WithID(ctx, req.TenantCode)
	return s.repo.WithContext(tenantCtx).ListMembers(req.Page, req.PageSize, func(db *gorm.DB) {
		if kw := strings.TrimSpace(req.Username); kw != "" {
			like := "%" + kw + "%"
			db.Where("(u.username LIKE ? OR u.nickname LIKE ?)", like, like)
		}
	})
}

func (s *TenantService) UpsertMember(ctx context.Context, tenantCode string, req *TenantMemberReq) error {
	tenantCode = strings.TrimSpace(tenantCode)
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	if _, err := s.repo.WithContext(ctx).Detail(tenantCode); err != nil {
		return TenantNotFound()
	}
	var user model.User
	if err := s.db.WithContext(tenant.WithGlobalUser(ctx)).Where("id = ?", req.UserID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return UserNotFound()
		}
		return err
	}
	if user.IsSuperAdmin {
		return errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "系统内置平台管理员不属于任何租户，不能加入租户成员")
	}
	if req.IsAdmin && user.Status != model.UserStatusEnabled {
		return errContract.NewBizError("TENANT_ADMIN_DISABLED", "所选用户处于禁用状态，无法设为租户超级管理员")
	}
	tenantCtx := tenant.WithID(ctx, tenantCode)
	if !req.IsAdmin || req.Status == model.TenantStatusDisabled {
		activeAdmin, err := s.repo.WithContext(tenantCtx).IsActiveAdmin(req.UserID)
		if err != nil {
			return err
		}
		if activeAdmin {
			others, err := s.repo.WithContext(tenantCtx).CountOtherActiveAdmins(req.UserID)
			if err != nil {
				return err
			}
			if others == 0 {
				return TenantAdminRequired()
			}
		}
		if req.IsAdmin && req.Status == model.TenantStatusDisabled {
			return errContract.NewBizError("TENANT_ADMIN_DISABLED", "停用状态的成员无法设为租户超级管理员")
		}
		return s.repo.WithContext(tenantCtx).UpsertMember(req.UserID, req.IsAdmin, req.Status)
	}
	return s.repo.WithContext(tenantCtx).SetPrimaryAdmin(req.UserID, true)
}

// SetTenantAdmin 指定或更换租户的超级管理员（每个租户保持唯一的租户超管）。
func (s *TenantService) SetTenantAdmin(ctx context.Context, tenantCode string, req *SetTenantAdminReq) error {
	tenantCode = strings.TrimSpace(tenantCode)
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	item, err := s.repo.WithContext(ctx).Detail(tenantCode)
	if err != nil {
		return TenantNotFound()
	}
	if req.UserID == 0 && (strings.TrimSpace(req.Username) == "" || strings.TrimSpace(req.Password) == "") {
		return errContract.NewBizError("TENANT_ADMIN_INVALID", "请选择已有用户或输入新管理员账号与密码")
	}

	l := s.locker.New()
	if err := l.Lock("tenant:set-admin:" + tenantCode); err != nil {
		return err
	}
	defer l.Unlock()

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		tenantCtx := tenant.WithID(ctx, tenantCode)
		targetUser, err := resolveTenantAdminUser(tenantCtx, tx, item.Name, req.UserID, strings.TrimSpace(req.Username), req.Password)
		if err != nil {
			return err
		}

		// 每个租户保持唯一的租户超级管理员，指定新超管时自动取消原租户超管身份。
		return repository.NewTenantRepository(tx).WithContext(tenantCtx).SetPrimaryAdmin(targetUser.ID, true)
	})
}

// resolveTenantAdminUser 统一处理租户管理员查找、资格校验与新管理员创建。
func resolveTenantAdminUser(
	tenantCtx context.Context,
	tx *gorm.DB,
	tenantName string,
	userID uint,
	username string,
	password string,
) (model.User, error) {
	var user model.User
	if userID > 0 {
		if err := tx.WithContext(tenant.WithGlobalUser(tenantCtx)).Where("id = ?", userID).First(&user).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return user, UserNotFound()
			}
			return user, err
		}
		if user.IsSuperAdmin {
			return user, errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "系统内置平台管理员不属于任何租户，不可指定为租户超级管理员")
		}
		if user.Status != model.UserStatusEnabled {
			return user, errContract.NewBizError("TENANT_ADMIN_DISABLED", "所选用户处于禁用状态，无法设为租户超级管理员")
		}
		return user, nil
	}

	err := tx.WithContext(tenant.WithGlobalUser(tenantCtx)).
		Where("username = ? AND source = ?", username, model.UserSourceLocal).
		First(&user).Error
	if err == nil {
		return user, UserExists()
	}
	if err != gorm.ErrRecordNotFound {
		return user, err
	}

	user = model.User{
		Username: username,
		Nickname: tenantName + "管理员",
		Status:   model.UserStatusEnabled,
		Sex:      model.UserSexUnknown,
		Source:   model.UserSourceLocal,
	}
	user.SetPassword(password)
	if err := tx.WithContext(tenantCtx).Create(&user).Error; err != nil {
		return user, err
	}
	return user, nil
}

func (s *TenantService) RemoveMember(ctx context.Context, tenantCode string, userID uint) error {
	tenantCode = strings.TrimSpace(tenantCode)
	item, err := s.repo.WithContext(ctx).Detail(tenantCode)
	if err != nil {
		return TenantNotFound()
	}
	var user model.User
	if err := s.db.WithContext(tenant.WithGlobalUser(ctx)).Where("id = ?", userID).First(&user).Error; err == nil {
		if item.IsPlatform && user.IsSuperAdmin {
			return errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "平台内置超管不能移出默认租户")
		}
	}
	tenantCtx := tenant.WithID(ctx, tenantCode)
	activeAdmin, err := s.repo.WithContext(tenantCtx).IsActiveAdmin(userID)
	if err != nil {
		return err
	}
	if activeAdmin {
		others, err := s.repo.WithContext(tenantCtx).CountOtherActiveAdmins(userID)
		if err != nil {
			return err
		}
		if others == 0 {
			return TenantAdminRequired()
		}
	}
	return s.repo.WithContext(tenantCtx).RemoveMember(userID)
}
