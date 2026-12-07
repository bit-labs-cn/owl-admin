package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl/contract"
	"gorm.io/gorm"
)

type UserIdentityRepositoryInterface interface {
	FindByProvider(provider, providerUserID string) (*model.UserIdentity, error)
	ListByUserID(userID uint) ([]model.UserIdentity, error)
	CountByUserID(userID uint) (int64, error)
	Save(identity *model.UserIdentity) error
	DeleteByUserAndProvider(userID uint, provider string) error
	PurgeSoftDeleted(provider, providerUserID string, userID uint) error
	contract.WithContext[UserIdentityRepositoryInterface]
}

var _ UserIdentityRepositoryInterface = (*UserIdentityRepository)(nil)

type UserIdentityRepository struct {
	db  *gorm.DB
	ctx context.Context
}

func NewUserIdentityRepository(tx *gorm.DB) UserIdentityRepositoryInterface {
	return &UserIdentityRepository{db: tx}
}

func (r *UserIdentityRepository) WithContext(ctx context.Context) UserIdentityRepositoryInterface {
	return &UserIdentityRepository{
		db:  r.db.WithContext(ctx),
		ctx: ctx,
	}
}

func (r *UserIdentityRepository) FindByProvider(provider, providerUserID string) (*model.UserIdentity, error) {
	var identity model.UserIdentity
	if err := r.db.Where("provider = ? AND provider_user_id = ?", provider, providerUserID).First(&identity).Error; err != nil {
		return nil, err
	}
	return &identity, nil
}

func (r *UserIdentityRepository) ListByUserID(userID uint) ([]model.UserIdentity, error) {
	var list []model.UserIdentity
	err := r.db.Where("user_id = ?", userID).Order("id asc").Find(&list).Error
	return list, err
}

func (r *UserIdentityRepository) CountByUserID(userID uint) (int64, error) {
	var count int64
	err := r.db.Model(&model.UserIdentity{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func (r *UserIdentityRepository) Save(identity *model.UserIdentity) error {
	return r.db.Save(identity).Error
}

func (r *UserIdentityRepository) DeleteByUserAndProvider(userID uint, provider string) error {
	return r.db.Unscoped().Where("user_id = ? AND provider = ?", userID, provider).Delete(&model.UserIdentity{}).Error
}

func (r *UserIdentityRepository) PurgeSoftDeleted(provider, providerUserID string, userID uint) error {
	return r.db.Unscoped().
		Where("deleted_at IS NOT NULL AND ((provider = ? AND provider_user_id = ?) OR (user_id = ? AND provider = ?))",
			provider, providerUserID, userID, provider).
		Delete(&model.UserIdentity{}).Error
}
