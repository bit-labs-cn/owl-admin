package repository

import (
	"context"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/db/pagesort"
	"gorm.io/gorm"
)

// TenantManagerTenantItem 描述单个被授权管理组织的明细。
type TenantManagerTenantItem struct {
	TenantCode string     `json:"tenantCode"`
	TenantName string     `json:"tenantName"`
	Status     int        `json:"status"`
	Remark     string     `json:"remark"`
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
}

// TenantManagerGrantView 按用户聚合展示其已获授权管理的全部组织。
type TenantManagerGrantView struct {
	UserID      uint                      `json:"userId,string"`
	Username    string                    `json:"username"`
	Nickname    string                    `json:"nickname"`
	Phone       string                    `json:"phone"`
	Email       string                    `json:"email"`
	UserStatus  int                       `json:"userStatus"`
	Status      int                       `json:"status"`
	Remark      string                    `json:"remark"`
	TenantCodes []string                  `json:"tenantCodes"`
	Tenants     []TenantManagerTenantItem `json:"tenants"`
	UpdatedAt   *time.Time                `json:"updatedAt,omitempty"`
}

type TenantManagerRepositoryInterface interface {
	ListUsers(page, pageSize int, username, tenantCode string, status int) (int64, []TenantManagerGrantView, error)
	AssignUserTenants(userID uint, tenantCodes []string, status int, remark string) error
	ChangeStatus(userID uint, tenantCode string, status int) error
	Delete(userID uint, tenantCode string) error
	contract.WithContext[TenantManagerRepositoryInterface]
}

type TenantManagerRepository struct {
	db  *gorm.DB
	ctx context.Context
}

var _ TenantManagerRepositoryInterface = (*TenantManagerRepository)(nil)

func NewTenantManagerRepository(d *gorm.DB) TenantManagerRepositoryInterface {
	return &TenantManagerRepository{db: d}
}

func (r *TenantManagerRepository) WithContext(ctx context.Context) TenantManagerRepositoryInterface {
	cloned := *r
	cloned.db = r.db.WithContext(ctx)
	cloned.ctx = ctx
	return &cloned
}

func (r *TenantManagerRepository) platformDB() *gorm.DB {
	ctx := r.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return r.db.WithContext(tenant.WithPlatformAdmin(tenant.WithGlobalUser(ctx)))
}

func (r *TenantManagerRepository) ListUsers(page, pageSize int, username, tenantCode string, status int) (int64, []TenantManagerGrantView, error) {
	base := r.platformDB().
		Table("admin_tenant_manager tm").
		Joins("JOIN admin_user u ON u.id = tm.user_id AND u.deleted_at IS NULL").
		Where("tm.deleted_at IS NULL")

	if kw := strings.TrimSpace(username); kw != "" {
		like := "%" + kw + "%"
		base = base.Where("(u.username LIKE ? OR u.nickname LIKE ?)", like, like)
	}
	if code := strings.TrimSpace(tenantCode); code != "" {
		base = base.Where("tm.tenant_code = ?", code)
	}
	if status > 0 {
		base = base.Where("tm.status = ?", status)
	}

	var count int64
	if err := base.Session(&gorm.Session{}).Distinct("tm.user_id").Count(&count).Error; err != nil {
		return 0, nil, err
	}
	if count == 0 {
		return 0, []TenantManagerGrantView{}, nil
	}

	// 按用户分组分页。排序时才计算整组授权的值，和后续返回的全部授权范围一致。
	keys := base.Select("tm.user_id").Group("tm.user_id").
		Order("MAX(tm.updated_at) DESC, tm.user_id DESC").
		Scopes(db.Paginate(page, pageSize))
	var userIDs []uint
	if pagesort.Requested(keys.Statement.Context) {
		var rows []struct{ UserID uint }
		err := keys.Select(`tm.user_id, MAX(u.username) AS username, MAX(u.nickname) AS nickname, MAX(u.phone) AS phone,
        (SELECT MAX(g.updated_at) FROM admin_tenant_manager g WHERE g.user_id = tm.user_id AND g.deleted_at IS NULL) AS updated_at,
        (SELECT CASE WHEN COUNT(*) > 0 THEN ? ELSE ? END FROM admin_tenant_manager g
        WHERE g.user_id = tm.user_id AND g.status = ? AND g.deleted_at IS NULL) AS status`,
			model.TenantStatusEnabled, model.TenantStatusDisabled, model.TenantStatusEnabled).Find(&rows).Error
		if err != nil {
			return 0, nil, err
		}
		for _, row := range rows {
			userIDs = append(userIDs, row.UserID)
		}
	} else if err := keys.Pluck("tm.user_id", &userIDs).Error; err != nil {
		return 0, nil, err
	}
	if len(userIDs) == 0 {
		return count, []TenantManagerGrantView{}, nil
	}

	type grantJoinRow struct {
		UserID     uint       `gorm:"column:user_id"`
		Username   string     `gorm:"column:username"`
		Nickname   string     `gorm:"column:nickname"`
		Phone      string     `gorm:"column:phone"`
		Email      string     `gorm:"column:email"`
		UserStatus int        `gorm:"column:user_status"`
		TenantCode string     `gorm:"column:tenant_code"`
		TenantName string     `gorm:"column:tenant_name"`
		Status     int        `gorm:"column:status"`
		Remark     string     `gorm:"column:remark"`
		UpdatedAt  *time.Time `gorm:"column:updated_at"`
	}
	var detailRows []grantJoinRow
	q := r.platformDB().
		Table("admin_tenant_manager tm").
		Select("tm.user_id, u.username, u.nickname, u.phone, u.email, u.status AS user_status, tm.tenant_code, COALESCE(t.name, tm.tenant_code) AS tenant_name, tm.status, tm.remark, tm.updated_at").
		Joins("JOIN admin_user u ON u.id = tm.user_id AND u.deleted_at IS NULL").
		Joins("LEFT JOIN admin_tenant t ON t.code = tm.tenant_code AND t.deleted_at IS NULL").
		Where("tm.deleted_at IS NULL AND tm.user_id IN ?", userIDs).
		Order("tm.tenant_code ASC")
	if err := q.Scan(&detailRows).Error; err != nil {
		return 0, nil, err
	}

	viewsByUser := make(map[uint]*TenantManagerGrantView, len(userIDs))
	for _, row := range detailRows {
		v, ok := viewsByUser[row.UserID]
		if !ok {
			v = &TenantManagerGrantView{
				UserID:     row.UserID,
				Username:   row.Username,
				Nickname:   row.Nickname,
				Phone:      row.Phone,
				Email:      row.Email,
				UserStatus: row.UserStatus,
				Status:     model.TenantStatusDisabled,
				Remark:     row.Remark,
				UpdatedAt:  row.UpdatedAt,
			}
			viewsByUser[row.UserID] = v
		}
		if row.Status == model.TenantStatusEnabled {
			v.Status = model.TenantStatusEnabled
		}
		if v.Remark == "" && row.Remark != "" {
			v.Remark = row.Remark
		}
		if row.UpdatedAt != nil && (v.UpdatedAt == nil || row.UpdatedAt.After(*v.UpdatedAt)) {
			v.UpdatedAt = row.UpdatedAt
		}
		v.TenantCodes = append(v.TenantCodes, row.TenantCode)
		v.Tenants = append(v.Tenants, TenantManagerTenantItem{
			TenantCode: row.TenantCode,
			TenantName: row.TenantName,
			Status:     row.Status,
			Remark:     row.Remark,
			UpdatedAt:  row.UpdatedAt,
		})
	}

	out := make([]TenantManagerGrantView, 0, len(userIDs))
	for _, uid := range userIDs {
		if v, ok := viewsByUser[uid]; ok {
			out = append(out, *v)
		}
	}
	return count, out, nil
}

func (r *TenantManagerRepository) AssignUserTenants(userID uint, tenantCodes []string, status int, remark string) error {
	if status == 0 {
		status = model.TenantStatusEnabled
	}
	return r.platformDB().Transaction(func(tx *gorm.DB) error {
		if len(tenantCodes) == 0 {
			return tx.Where("user_id = ?", userID).Delete(&model.TenantManager{}).Error
		}
		if err := tx.Where("user_id = ? AND tenant_code NOT IN ?", userID, tenantCodes).Delete(&model.TenantManager{}).Error; err != nil {
			return err
		}
		var existing []model.TenantManager
		if err := tx.Unscoped().Where("user_id = ? AND tenant_code IN ?", userID, tenantCodes).Find(&existing).Error; err != nil {
			return err
		}
		existingByCode := make(map[string]model.TenantManager, len(existing))
		for _, item := range existing {
			existingByCode[item.TenantCode] = item
		}
		for _, code := range tenantCodes {
			if old, ok := existingByCode[code]; ok {
				if err := tx.Unscoped().Model(&model.TenantManager{}).Where("id = ?", old.ID).Updates(map[string]any{
					"deleted_at": nil,
					"status":     status,
					"remark":     remark,
				}).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Create(&model.TenantManager{
				UserID:     userID,
				TenantCode: code,
				Status:     status,
				Remark:     remark,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *TenantManagerRepository) ChangeStatus(userID uint, tenantCode string, status int) error {
	q := r.platformDB().Model(&model.TenantManager{}).Where("user_id = ?", userID)
	if code := strings.TrimSpace(tenantCode); code != "" {
		q = q.Where("tenant_code = ?", code)
	}
	return q.Update("status", status).Error
}

func (r *TenantManagerRepository) Delete(userID uint, tenantCode string) error {
	q := r.platformDB().Where("user_id = ?", userID)
	if code := strings.TrimSpace(tenantCode); code != "" {
		q = q.Where("tenant_code = ?", code)
	}
	return q.Delete(&model.TenantManager{}).Error
}
