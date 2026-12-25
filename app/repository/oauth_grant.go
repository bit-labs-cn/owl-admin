package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type OAuthGrantRepositoryInterface interface {
	DeleteRevoked(filter func(*gorm.DB)) (int64, error)
	FindByID(id uint) (*model.OAuthGrant, error)
	FindActiveByUserAndClient(userID uint, clientID string) (*model.OAuthGrant, error)
	Save(grant *model.OAuthGrant) error
	UpdateFields(id uint, fields map[string]any) error
	Retrieve(page, pageSize int, fn func(db *gorm.DB)) (int64, []model.OAuthGrant, error)
	ListActiveByClientID(clientID string) ([]model.OAuthGrant, error)
	ListActiveByUserID(userID uint) ([]model.OAuthGrant, error)
	CountActiveByClientIDs(clientIDs []string) (map[string]int64, error)
	contract.WithContext[OAuthGrantRepositoryInterface]
}

var _ OAuthGrantRepositoryInterface = (*OAuthGrantRepository)(nil)

type OAuthGrantRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.OAuthGrant]
}

func NewOAuthGrantRepository(tx *gorm.DB) OAuthGrantRepositoryInterface {
	return &OAuthGrantRepository{
		db:             tx,
		BaseRepository: db.NewBaseRepository[model.OAuthGrant](tx),
	}
}

func (r *OAuthGrantRepository) WithContext(ctx context.Context) OAuthGrantRepositoryInterface {
	return &OAuthGrantRepository{
		db:             oauthDB(r.db, ctx),
		ctx:            ctx,
		BaseRepository: db.NewBaseRepository[model.OAuthGrant](r.db.WithContext(ctx)),
	}
}

func (r *OAuthGrantRepository) FindByID(id uint) (*model.OAuthGrant, error) {
	var grant model.OAuthGrant
	if err := r.db.First(&grant, id).Error; err != nil {
		return nil, err
	}
	return &grant, nil
}

func (r *OAuthGrantRepository) FindActiveByUserAndClient(userID uint, clientID string) (*model.OAuthGrant, error) {
	var grant model.OAuthGrant
	err := r.db.Where("user_id = ? AND client_id = ? AND status = ?", userID, clientID, model.OAuthGrantStatusActive).
		Order("id desc").
		First(&grant).Error
	if err != nil {
		return nil, err
	}
	return &grant, nil
}

func (r *OAuthGrantRepository) Save(grant *model.OAuthGrant) error {
	if id, ok := tenant.ID(r.ctx); ok {
		if grant.TenantID != "" && grant.TenantID != id {
			return gorm.ErrRecordNotFound
		}
		grant.TenantID = id
	}
	return r.db.Save(grant).Error
}

func (r *OAuthGrantRepository) UpdateFields(id uint, fields map[string]any) error {
	return r.db.Model(&model.OAuthGrant{}).Where("id = ?", id).Updates(fields).Error
}

func (r *OAuthGrantRepository) Retrieve(page, pageSize int, fn func(db *gorm.DB)) (int64, []model.OAuthGrant, error) {
	var count int64
	var list []model.OAuthGrant
	query := r.db.Model(&model.OAuthGrant{})
	if fn != nil {
		fn(query)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, nil, err
	}
	if page > 0 && pageSize > 0 {
		query = query.Offset((page - 1) * pageSize).Limit(pageSize)
	}
	err := query.Order("id desc").Find(&list).Error
	return count, list, err
}

func (r *OAuthGrantRepository) ListActiveByClientID(clientID string) ([]model.OAuthGrant, error) {
	var list []model.OAuthGrant
	err := r.db.Where("client_id = ? AND status = ?", clientID, model.OAuthGrantStatusActive).
		Order("id desc").
		Find(&list).Error
	return list, err
}

func (r *OAuthGrantRepository) ListActiveByUserID(userID uint) ([]model.OAuthGrant, error) {
	var list []model.OAuthGrant
	err := r.db.Where("user_id = ? AND status = ?", userID, model.OAuthGrantStatusActive).
		Order("last_authorized_at desc, id desc").
		Find(&list).Error
	return list, err
}

func (r *OAuthGrantRepository) CountActiveByClientIDs(clientIDs []string) (map[string]int64, error) {
	res := make(map[string]int64, len(clientIDs))
	if len(clientIDs) == 0 {
		return res, nil
	}
	type row struct {
		ClientID string
		Total    int64
	}
	var rows []row
	err := r.db.Model(&model.OAuthGrant{}).
		Select("client_id, COUNT(*) AS total").
		Where("client_id IN ? AND status = ?", clientIDs, model.OAuthGrantStatusActive).
		Group("client_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		res[item.ClientID] = item.Total
	}
	return res, nil
}

// DeleteRevoked 物理删除可见的已撤销记录，删除时再次约束授权状态。
func (r *OAuthGrantRepository) DeleteRevoked(filter func(*gorm.DB)) (int64, error) {
	if _, ok := tenant.ID(r.ctx); !ok {
		return 0, tenant.ErrMissingID
	}
	query := r.db.Unscoped().Where("status = ? AND deleted_at IS NULL", model.OAuthGrantStatusRevoked)
	filter(query)
	result := query.Delete(&model.OAuthGrant{})
	return result.RowsAffected, result.Error
}
