package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type TenantMemberItem struct {
	ID       uint   `json:"id,string"`
	TenantID string `json:"tenantId"`
	UserID   uint   `json:"userId,string"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Status   int    `json:"status"`
	IsAdmin  bool   `json:"isAdmin"`
}

type TenantRepositoryInterface interface {
	Save(t *model.Tenant) error
	Detail(code string) (*model.Tenant, error)
	Retrieve(page, pageSize int, fn func(db *gorm.DB)) (count int64, list []model.Tenant, err error)
	UniqueCode(code string) bool
	ChangeStatus(code string, status int) error
	Delete(codes ...string) error
	ListMembers(page, pageSize int, fn func(db *gorm.DB)) (count int64, list []TenantMemberItem, err error)
	UpsertMember(userID uint, isAdmin bool, status int) error
	RemoveMember(userID uint) error
	SetPrimaryAdmin(userID uint, clearOthers bool) error
	CountOtherActiveAdmins(excludeUserID uint) (int64, error)
	IsActiveAdmin(userID uint) (bool, error)
	contract.WithContext[TenantRepositoryInterface]
}

type TenantRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.Tenant]
}

var _ TenantRepositoryInterface = (*TenantRepository)(nil)

func NewTenantRepository(d *gorm.DB) TenantRepositoryInterface {
	return &TenantRepository{
		db:             d,
		BaseRepository: db.NewBaseRepository[model.Tenant](d),
	}
}

func (i *TenantRepository) WithContext(ctx context.Context) TenantRepositoryInterface {
	cloned := *i
	cloned.db = i.db.WithContext(ctx)
	cloned.ctx = ctx
	cloned.BaseRepository.WithContext(ctx)
	return &cloned
}

func (i *TenantRepository) Save(t *model.Tenant) error {
	return i.BaseRepository.Save(t)
}

func (i *TenantRepository) Detail(code string) (*model.Tenant, error) {
	var item model.Tenant
	err := i.db.Where("code = ?", code).First(&item).Error
	return &item, err
}

func (i *TenantRepository) Retrieve(page, pageSize int, fn func(db *gorm.DB)) (count int64, list []model.Tenant, err error) {
	return i.BaseRepository.Retrieve(page, pageSize, fn)
}

func (i *TenantRepository) UniqueCode(code string) bool {
	var count int64
	i.db.Model(&model.Tenant{}).Where("code = ?", code).Count(&count)
	return count > 0
}

func (i *TenantRepository) ChangeStatus(code string, status int) error {
	return i.db.Model(&model.Tenant{}).Where("code = ?", code).Update("status", status).Error
}

func (i *TenantRepository) Delete(codes ...string) error {
	if len(codes) == 0 {
		return nil
	}
	return i.db.Model(&model.Tenant{}).Where("code IN ?", codes).Delete(nil).Error
}

func (i *TenantRepository) ListMembers(page, pageSize int, fn func(db *gorm.DB)) (int64, []TenantMemberItem, error) {
	q := i.db.
		Table("admin_tenant_user tu").
		Select("tu.id, tu.tenant_id, tu.user_id, u.username, u.nickname, u.phone, u.email, tu.status, tu.is_admin").
		Joins("JOIN admin_user u ON u.id = tu.user_id AND u.deleted_at IS NULL").
		Where("tu.deleted_at IS NULL")
	if fn != nil {
		fn(q)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, nil, err
	}
	var list []TenantMemberItem
	err := q.Scopes(db.Paginate(page, pageSize)).Order("tu.id DESC").Scan(&list).Error
	return count, list, err
}

func (i *TenantRepository) UpsertMember(userID uint, isAdmin bool, status int) error {
	if status == 0 {
		status = model.TenantStatusEnabled
	}
	var existing model.TenantUser
	err := i.db.Unscoped().Where("user_id = ?", userID).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		return i.db.Create(&model.TenantUser{
			UserID:  userID,
			Status:  status,
			IsAdmin: isAdmin,
		}).Error
	}
	if err != nil {
		return err
	}
	return i.db.Unscoped().Model(&model.TenantUser{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"deleted_at": nil,
		"status":     status,
		"is_admin":   isAdmin,
	}).Error
}

func (i *TenantRepository) RemoveMember(userID uint) error {
	return i.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&model.TenantUser{}).Error; err != nil {
			return err
		}
		for _, join := range []any{&model.UserRole{}, &model.UserDept{}, &model.UserMenu{}, &model.UserGroupUser{}} {
			if err := tx.Where("user_id = ?", userID).Delete(join).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (i *TenantRepository) SetPrimaryAdmin(userID uint, clearOthers bool) error {
	return i.db.Transaction(func(tx *gorm.DB) error {
		if clearOthers {
			q := tx.Model(&model.TenantUser{}).
				Where("user_id <> ? AND is_admin = ?", userID, true)
			if !tenant.Enabled(tx) {
				if id, ok := tenant.ID(tx.Statement.Context); ok {
					q = q.Where("tenant_id = ?", id)
				}
			}
			if err := q.Update("is_admin", false).Error; err != nil {
				return err
			}
		}
		var existing model.TenantUser
		err := tx.Unscoped().Where("user_id = ?", userID).First(&existing).Error
		if err == gorm.ErrRecordNotFound {
			return tx.Create(&model.TenantUser{
				UserID:  userID,
				Status:  model.TenantStatusEnabled,
				IsAdmin: true,
			}).Error
		}
		if err != nil {
			return err
		}
		return tx.Unscoped().Model(&model.TenantUser{}).Where("id = ?", existing.ID).Updates(map[string]any{
			"deleted_at": nil,
			"status":     model.TenantStatusEnabled,
			"is_admin":   true,
		}).Error
	})
}

func (i *TenantRepository) CountOtherActiveAdmins(excludeUserID uint) (int64, error) {
	var count int64
	err := i.db.Model(&model.TenantUser{}).
		Where("user_id <> ? AND is_admin = ? AND status = ?", excludeUserID, true, model.TenantStatusEnabled).
		Count(&count).Error
	return count, err
}

func (i *TenantRepository) IsActiveAdmin(userID uint) (bool, error) {
	var count int64
	err := i.db.Model(&model.TenantUser{}).
		Where("user_id = ? AND is_admin = ? AND status = ?", userID, true, model.TenantStatusEnabled).
		Count(&count).Error
	return count > 0, err
}
