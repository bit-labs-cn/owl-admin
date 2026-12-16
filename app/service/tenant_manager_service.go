package service

import (
	"context"
	"fmt"
	"strings"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

type RetrieveTenantManagerReq struct {
	router.PageReq
	Username   string `json:"username" form:"username" validate:"omitempty,max=64" label:"账号/昵称"`
	TenantCode string `json:"tenantCode" form:"tenantCode" validate:"omitempty,max=64" label:"可管理组织"`
	Status     int    `json:"status" form:"status" validate:"omitempty,oneof=1 2" label:"状态"`
}

type SaveTenantManagerReq struct {
	UserID      uint     `json:"userId,string" validate:"omitempty" label:"已有用户ID"`
	Username    string   `json:"username" validate:"omitempty,min=2,max=32" label:"登录账号"`
	Password    string   `json:"password" validate:"omitempty,min=6,max=64" label:"登录密码"`
	Nickname    string   `json:"nickname" validate:"omitempty,max=64" label:"用户昵称"`
	Phone       string   `json:"phone" validate:"omitempty,max=32" label:"手机号"`
	Email       string   `json:"email" validate:"omitempty,email,max=128" label:"邮箱"`
	TenantCodes []string `json:"tenantCodes" validate:"required,min=1" label:"可管理组织"`
	Status      int      `json:"status" validate:"omitempty,oneof=1 2" label:"状态"`
	Remark      string   `json:"remark" validate:"omitempty,max=255" label:"备注"`
}

type UpdateTenantManagerReq struct {
	UserID      uint     `json:"-" validate:"required,gt=0" label:"用户ID"`
	TenantCodes []string `json:"tenantCodes" validate:"required,min=1" label:"可管理组织"`
	Status      int      `json:"status" validate:"omitempty,oneof=1 2" label:"状态"`
	Remark      string   `json:"remark" validate:"omitempty,max=255" label:"备注"`
}

type TenantManagerStatusReq struct {
	UserID     uint   `json:"-" validate:"required,gt=0" label:"用户ID"`
	TenantCode string `json:"tenantCode" validate:"omitempty,max=64" label:"组织编码"`
	Status     int    `json:"status" validate:"required,oneof=1 2" label:"状态"`
}

type TenantManagerOptionsResp struct {
	Tenants []tenant.UserTenantInfo `json:"tenants"`
}

// TenantManagerService 管理全局运维/跨组织管理员及其可代管租户范围。
type TenantManagerService struct {
	db       *gorm.DB
	repo     repository.TenantManagerRepositoryInterface
	locker   redis.LockerFactory
	validate *validatorv10.Validate
}

func NewTenantManagerService(
	d *gorm.DB,
	repo repository.TenantManagerRepositoryInterface,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *TenantManagerService {
	return &TenantManagerService{
		db:       d,
		repo:     repo,
		locker:   locker,
		validate: validate,
	}
}

func (s *TenantManagerService) Retrieve(ctx context.Context, req *RetrieveTenantManagerReq) (int64, []repository.TenantManagerGrantView, error) {
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	return s.repo.WithContext(ctx).ListUsers(req.Page, req.PageSize, req.Username, req.TenantCode, req.Status)
}

// Options 返回可供授权的启用租户清单。
func (s *TenantManagerService) Options(ctx context.Context) (*TenantManagerOptionsResp, error) {
	tenants, err := tenant.ListAllActiveTenants(ctx, s.db)
	if err != nil {
		return nil, err
	}
	return &TenantManagerOptionsResp{Tenants: tenants}, nil
}

// Save 为已有全局用户或新建全局运维账号分配可管理组织，不会在目标租户成员表中建号。
func (s *TenantManagerService) Save(ctx context.Context, req *SaveTenantManagerReq) error {
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	codes, err := s.validateTenantCodes(ctx, req.TenantCodes)
	if err != nil {
		return err
	}
	if req.UserID == 0 && (strings.TrimSpace(req.Username) == "" || strings.TrimSpace(req.Password) == "") {
		return errContract.NewBizError("TENANT_MANAGER_INVALID", "请选择已有用户或填写新运维账号及密码")
	}

	lockKey := "tenant:manager:assign:new:" + strings.TrimSpace(req.Username)
	if req.UserID > 0 {
		lockKey = fmt.Sprintf("tenant:manager:assign:%d", req.UserID)
	}
	l := s.locker.New()
	if err := l.Lock(lockKey); err != nil {
		return err
	}
	defer l.Unlock()

	status := req.Status
	if status == 0 {
		status = model.TenantStatusEnabled
	}
	remark := strings.TrimSpace(req.Remark)

	return s.db.WithContext(tenant.WithPlatformAdmin(tenant.WithGlobalUser(ctx))).Transaction(func(tx *gorm.DB) error {
		var user model.User
		if req.UserID > 0 {
			if err := tx.Where("id = ?", req.UserID).First(&user).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return UserNotFound()
				}
				return err
			}
			if user.IsSuperAdmin {
				return errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "内置平台管理员无需且不能分配代管组织")
			}
		} else {
			username := strings.TrimSpace(req.Username)
			err := tx.Where("username = ? AND source = ?", username, model.UserSourceLocal).First(&user).Error
			if err == nil {
				return UserExists()
			}
			if err != gorm.ErrRecordNotFound {
				return err
			}
			nickname := strings.TrimSpace(req.Nickname)
			if nickname == "" {
				nickname = username
			}
			user = model.User{
				Username: username,
				Nickname: nickname,
				Phone:    strings.TrimSpace(req.Phone),
				Email:    strings.ToLower(strings.TrimSpace(req.Email)),
				Status:   model.UserStatusEnabled,
				Sex:      model.UserSexUnknown,
				Source:   model.UserSourceLocal,
			}
			user.SetPassword(req.Password)
			// 仅创建全局 admin_user 账号，不生成任何 admin_tenant_user 成员记录。
			if err := tx.Omit("Roles", "Groups", "Depts", "Menus").Create(&user).Error; err != nil {
				return err
			}
		}

		repo := repository.NewTenantManagerRepository(tx).WithContext(ctx)
		return repo.AssignUserTenants(user.ID, codes, status, remark)
	})
}

func (s *TenantManagerService) Update(ctx context.Context, req *UpdateTenantManagerReq) error {
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	codes, err := s.validateTenantCodes(ctx, req.TenantCodes)
	if err != nil {
		return err
	}

	var user model.User
	if err := s.db.WithContext(tenant.WithGlobalUser(ctx)).Where("id = ?", req.UserID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return UserNotFound()
		}
		return err
	}
	if user.IsSuperAdmin {
		return errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "内置平台管理员无需且不能分配代管组织")
	}

	l := s.locker.New()
	if err := l.Lock(fmt.Sprintf("tenant:manager:assign:%d", req.UserID)); err != nil {
		return err
	}
	defer l.Unlock()

	status := req.Status
	if status == 0 {
		status = model.TenantStatusEnabled
	}
	return s.repo.WithContext(ctx).AssignUserTenants(req.UserID, codes, status, strings.TrimSpace(req.Remark))
}

func (s *TenantManagerService) ChangeStatus(ctx context.Context, req *TenantManagerStatusReq) error {
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	return s.repo.WithContext(ctx).ChangeStatus(req.UserID, req.TenantCode, req.Status)
}

func (s *TenantManagerService) Delete(ctx context.Context, userID uint, tenantCode string) error {
	if userID == 0 {
		return UserNotFound()
	}
	return s.repo.WithContext(ctx).Delete(userID, tenantCode)
}

func (s *TenantManagerService) validateTenantCodes(ctx context.Context, rawCodes []string) ([]string, error) {
	seen := make(map[string]struct{}, len(rawCodes))
	codes := make([]string, 0, len(rawCodes))
	for _, raw := range rawCodes {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		codes = append(codes, c)
	}
	if len(codes) == 0 {
		return nil, errContract.NewBizError("TENANT_REQUIRED", "请至少选择一个可管理组织")
	}
	var existing []string
	if err := s.db.WithContext(tenant.WithGlobalUser(ctx)).
		Table("admin_tenant").
		Where("code IN ? AND deleted_at IS NULL", codes).
		Pluck("code", &existing).Error; err != nil {
		return nil, err
	}
	if len(existing) != len(codes) {
		return nil, TenantNotFound()
	}
	return codes, nil
}
