package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	tenantTicketKeyPrefix = "admin:tenant:ticket:"
	tenantTicketTTL       = 5 * time.Minute
)

type tenantTicket struct {
	UserID     uint   `json:"userId"`
	RememberMe bool   `json:"rememberMe"`
	IP         string `json:"ip"`
	UserAgent  string `json:"userAgent"`
	DeviceID   string `json:"deviceId"`
}

type SelectTenantReq struct {
	Ticket     string `json:"ticket" validate:"required"`
	TenantID   string `json:"tenantId"`
	TenantCode string `json:"tenantCode"`
}

type SwitchTenantReq struct {
	TenantID   string `json:"tenantId"`
	TenantCode string `json:"tenantCode"`
}

type MyTenantsResp struct {
	CurrentTenantID string                  `json:"currentTenantId"`
	IsSuperAdmin    bool                    `json:"isSuperAdmin"`
	Tenants         []tenant.UserTenantInfo `json:"tenants"`
}

type AddTenantMemberReq struct {
	Account string `json:"account" validate:"required" label:"账号/邮箱/手机号"`
	IsAdmin bool   `json:"isAdmin"`
}

func (i *UserService) resolveLoginTenant(ctx context.Context, user *model.User, remember bool, loginCtx *LoginContext, deviceID string) (context.Context, *LoginResp, bool, error) {
	if tid, ok := tenant.ID(ctx); ok {
		active, _, err := tenant.LookupActive(ctx, i.db, tid)
		if err != nil {
			return ctx, nil, false, err
		}
		if !active {
			return ctx, nil, false, ErrLogin
		}
		var isAdmin, isDelegated bool
		if !user.IsSuperAdmin {
			memberActive, memberAdmin, delegated, err := tenant.ResolveTenantAccess(ctx, i.db, tid, user.ID)
			if err != nil {
				return ctx, nil, false, err
			}
			if !memberActive {
				return ctx, nil, false, ErrLogin
			}
			isAdmin = memberAdmin
			isDelegated = delegated
		}
		cloned := *user
		*user = cloned
		user.TenantID = tid
		user.IsTenantAdmin = isAdmin
		user.IsDelegatedAdmin = isDelegated
		return ctx, nil, false, nil
	}

	// 系统内置平台管理员不属于任何租户：未显式指定租户时直接以平台全局态（TenantID=""）登录。
	if user.IsSuperAdmin {
		targetCtx := tenant.WithGlobalUser(tenant.WithPlatformAdmin(tenant.WithID(ctx, "")))
		if loaded, err := i.userRepo.WithContext(targetCtx).FindById(user.ID); err == nil && loaded != nil {
			*user = *loaded
		}
		user.TenantID = ""
		user.IsTenantAdmin = false
		return targetCtx, nil, false, nil
	}

	tenants, err := tenant.ListUserAccessibleTenants(ctx, i.db, user.ID)
	if err != nil {
		return ctx, nil, false, err
	}
	if len(tenants) == 0 {
		return ctx, nil, false, errContract.NewBizError("NO_TENANT_ACCESS", "该账号尚未加入任何可用租户")
	}
	if len(tenants) == 1 {
		only := tenants[0]
		targetCtx := tenant.WithID(ctx, only.Code)
		if only.IsDelegated {
			targetCtx = tenant.WithGlobalUser(targetCtx)
		}
		if len(user.Roles) == 0 && len(user.Depts) == 0 {
			if loaded, err := i.userRepo.WithContext(targetCtx).FindById(user.ID); err == nil && loaded != nil {
				*user = *loaded
			}
		}
		user.TenantID = only.Code
		user.IsTenantAdmin = only.IsAdmin
		user.IsDelegatedAdmin = only.IsDelegated
		return targetCtx, nil, false, nil
	}

	ticket, err := i.issueTenantTicket(ctx, user.ID, remember, loginCtx, deviceID)
	if err != nil {
		return ctx, nil, false, err
	}
	return ctx, &LoginResp{
		TenantRequired: true,
		TenantTicket:   ticket,
		Tenants:        tenants,
		RememberMe:     remember,
	}, true, nil
}

func (i *UserService) issueTenantTicket(ctx context.Context, userID uint, remember bool, loginCtx *LoginContext, deviceID string) (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := hex.EncodeToString(buf)
	payload := tenantTicket{UserID: userID, RememberMe: remember, DeviceID: deviceID}
	if loginCtx != nil {
		payload.IP = loginCtx.IP
		payload.UserAgent = loginCtx.UserAgent
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if err = i.redisClient.Set(ctx, tenantTicketKeyPrefix+ticket, raw, tenantTicketTTL).Err(); err != nil {
		return "", err
	}
	return ticket, nil
}

// SelectLoginTenant 完成多租户账号在登录时的租户选择并签发访问令牌。
func (i *UserService) SelectLoginTenant(ctx context.Context, req *SelectTenantReq) (*LoginResp, error) {
	if err := i.validate.Struct(req); err != nil {
		return nil, err
	}
	key := tenantTicketKeyPrefix + strings.TrimSpace(req.Ticket)
	raw, err := i.redisClient.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, errContract.NewBizError("TENANT_TICKET_EXPIRED", "租户选择已过期，请重新登录")
		}
		return nil, err
	}
	var ticket tenantTicket
	if err = json.Unmarshal([]byte(raw), &ticket); err != nil {
		return nil, err
	}

	targetCode, err := i.resolveTargetTenantCode(ctx, req.TenantID, req.TenantCode)
	if err != nil {
		return nil, err
	}
	active, _, err := tenant.LookupActive(ctx, i.db, targetCode)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, errContract.NewBizError("TENANT_ACCESS_DENIED", "无权登录该租户")
	}
	authUser, err := i.userRepo.WithContext(tenant.WithGlobalUser(tenant.WithID(ctx, ""))).FindById(ticket.UserID)
	if err != nil {
		return nil, err
	}
	var isAdmin, isDelegated bool
	if !authUser.IsSuperAdmin {
		memberActive, memberAdmin, delegated, err := tenant.ResolveTenantAccess(ctx, i.db, targetCode, ticket.UserID)
		if err != nil {
			return nil, err
		}
		if !memberActive {
			return nil, errContract.NewBizError("TENANT_ACCESS_DENIED", "无权登录该租户")
		}
		isAdmin = memberAdmin
		isDelegated = delegated
	}

	if err = i.redisClient.Del(ctx, key).Err(); err != nil {
		return nil, err
	}

	targetCtx := tenant.WithID(ctx, targetCode)
	if authUser.IsSuperAdmin {
		targetCtx = tenant.WithGlobalUser(tenant.WithPlatformAdmin(targetCtx))
	} else if isDelegated {
		targetCtx = tenant.WithGlobalUser(targetCtx)
	}
	user, err := i.userRepo.WithContext(targetCtx).FindById(ticket.UserID)
	if err != nil {
		return nil, err
	}
	user.TenantID = targetCode
	user.IsTenantAdmin = !user.IsSuperAdmin && isAdmin
	user.IsDelegatedAdmin = !user.IsSuperAdmin && isDelegated
	return i.issueSession(targetCtx, user, ticket.RememberMe, &LoginContext{IP: ticket.IP, UserAgent: ticket.UserAgent}, ticket.DeviceID)
}

// GetMyTenants 返回当前用户可切换进入的所有已启用租户（平台管理员可查看并切换到任意已启用租户）。
func (i *UserService) GetMyTenants(ctx context.Context, userID uint) (*MyTenantsResp, error) {
	isSuperAdmin := tenant.IsPlatformAdmin(ctx)
	if !isSuperAdmin && userID > 0 {
		if u, err := i.userRepo.WithContext(tenant.WithGlobalUser(tenant.WithID(ctx, ""))).FindById(userID); err == nil && u != nil {
			isSuperAdmin = u.IsSuperAdmin
		}
	}
	var (
		tenants []tenant.UserTenantInfo
		err     error
	)
	if isSuperAdmin {
		tenants, err = tenant.ListAllActiveTenants(ctx, i.db)
	} else {
		tenants, err = tenant.ListUserAccessibleTenants(ctx, i.db, userID)
	}
	if err != nil {
		return nil, err
	}
	currentID, _ := tenant.ID(ctx)
	return &MyTenantsResp{
		CurrentTenantID: currentID,
		IsSuperAdmin:    isSuperAdmin,
		Tenants:         tenants,
	}, nil
}

// SwitchTenant 在已登录状态下将当前会话切换到另一个已启用租户（平台管理员也可切回 tenantId="" 的平台全局态）。
func (i *UserService) SwitchTenant(ctx context.Context, userID uint, req *SwitchTenantReq) (*LoginResp, error) {
	authUser, err := i.userRepo.WithContext(tenant.WithGlobalUser(tenant.WithID(ctx, ""))).FindById(userID)
	if err != nil {
		return nil, err
	}
	rawTarget := strings.TrimSpace(req.TenantCode)
	if rawTarget == "" {
		rawTarget = strings.TrimSpace(req.TenantID)
	}
	if rawTarget == "" || rawTarget == "0" {
		if !authUser.IsSuperAdmin {
			return nil, errContract.NewBizError("TENANT_REQUIRED", "请选择目标租户")
		}
		platformCtx := tenant.WithGlobalUser(tenant.WithPlatformAdmin(tenant.WithID(ctx, "")))
		user, err := i.userRepo.WithContext(platformCtx).FindById(userID)
		if err != nil {
			return nil, err
		}
		user.TenantID = ""
		user.IsTenantAdmin = false
		token, err := i.jwtSvc.GenerateToken(user)
		if err != nil {
			return nil, err
		}
		return &LoginResp{
			User:        user,
			AccessToken: token,
		}, nil
	}
	targetCode, err := i.resolveTargetTenantCode(tenant.WithID(ctx, ""), req.TenantID, req.TenantCode)
	if err != nil {
		return nil, err
	}
	active, _, err := tenant.LookupActive(ctx, i.db, targetCode)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, errContract.NewBizError("TENANT_ACCESS_DENIED", "无权切换到该租户")
	}
	var isAdmin, isDelegated bool
	if !authUser.IsSuperAdmin {
		memberActive, memberAdmin, delegated, err := tenant.ResolveTenantAccess(ctx, i.db, targetCode, userID)
		if err != nil {
			return nil, err
		}
		if !memberActive {
			return nil, errContract.NewBizError("TENANT_ACCESS_DENIED", "无权切换到该租户")
		}
		isAdmin = memberAdmin
		isDelegated = delegated
	}

	targetCtx := tenant.WithID(ctx, targetCode)
	if authUser.IsSuperAdmin {
		targetCtx = tenant.WithGlobalUser(tenant.WithPlatformAdmin(targetCtx))
	} else if isDelegated {
		targetCtx = tenant.WithGlobalUser(targetCtx)
	}
	user, err := i.userRepo.WithContext(targetCtx).FindById(userID)
	if err != nil {
		return nil, err
	}
	user.TenantID = targetCode
	user.IsTenantAdmin = !user.IsSuperAdmin && isAdmin
	user.IsDelegatedAdmin = !user.IsSuperAdmin && isDelegated

	token, err := i.jwtSvc.GenerateToken(user)
	if err != nil {
		return nil, err
	}
	return &LoginResp{
		User:        user,
		AccessToken: token,
	}, nil
}

// AddMemberToCurrentTenant 允许租户管理员按账号/邮箱/手机号将已有全局用户加入当前租户。
func (i *UserService) AddMemberToCurrentTenant(ctx context.Context, req *AddTenantMemberReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	tid, ok := tenant.ID(ctx)
	if !ok {
		return tenant.ErrMissingID
	}
	account := strings.TrimSpace(req.Account)
	var user model.User
	err := i.db.WithContext(tenant.WithGlobalUser(ctx)).
		Where("username = ? OR email = ? OR phone = ?", account, strings.ToLower(account), account).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return UserNotFound()
	}
	if err != nil {
		return err
	}
	tenantCtx := tenant.WithID(ctx, tid)
	if req.IsAdmin {
		if user.IsSuperAdmin {
			return errContract.NewBizError("SUPER_ADMIN_IMMUTABLE", "系统内置平台管理员不属于任何租户，不可指定为租户超级管理员")
		}
		if user.Status != model.UserStatusEnabled {
			return errContract.NewBizError("TENANT_ADMIN_DISABLED", "所选用户处于禁用状态，无法设为租户超级管理员")
		}
		return repository.NewTenantRepository(i.db).WithContext(tenantCtx).SetPrimaryAdmin(user.ID, true)
	}
	return i.db.WithContext(tenantCtx).Transaction(func(tx *gorm.DB) error {
		var existing model.TenantUser
		err := tx.Unscoped().Where("user_id = ?", user.ID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&model.TenantUser{
				UserID:  user.ID,
				Status:  model.TenantStatusEnabled,
				IsAdmin: req.IsAdmin,
			}).Error
		}
		if err != nil {
			return err
		}
		return tx.Unscoped().Model(&model.TenantUser{}).Where("id = ?", existing.ID).Updates(map[string]any{
			"deleted_at": nil,
			"status":     model.TenantStatusEnabled,
			"is_admin":   req.IsAdmin,
		}).Error
	})
}

func (i *UserService) resolveTargetTenantCode(ctx context.Context, id, code string) (string, error) {
	selector := strings.TrimSpace(code)
	if selector == "" {
		selector = strings.TrimSpace(id)
	}
	if tid, ok := tenant.ID(ctx); ok && selector == "" {
		return tid, nil
	}
	if selector != "" {
		resolved, err := tenant.Resolve(ctx, i.db, selector)
		if err != nil {
			return "", errContract.NewBizError("TENANT_NOT_FOUND", "请选择有效的租户")
		}
		return resolved, nil
	}
	return "", errContract.NewBizError("TENANT_REQUIRED", "请选择目标租户")
}
