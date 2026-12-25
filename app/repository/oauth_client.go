package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type OAuthClientRepositoryInterface interface {
	FindByID(id uint) (*model.OAuthClient, error)
	FindByClientID(clientID string) (*model.OAuthClient, error)
	Save(client *model.OAuthClient) error
	Delete(ids ...any) error
	Retrieve(page, pageSize int, fn func(db *gorm.DB)) (int64, []model.OAuthClient, error)
	contract.WithContext[OAuthClientRepositoryInterface]
}

var _ OAuthClientRepositoryInterface = (*OAuthClientRepository)(nil)

type OAuthClientRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.OAuthClient]
}

func NewOAuthClientRepository(tx *gorm.DB) OAuthClientRepositoryInterface {
	return &OAuthClientRepository{
		db:             tx,
		BaseRepository: db.NewBaseRepository[model.OAuthClient](tx),
	}
}

// oauthDB 在没有 PostgreSQL 租户插件时也按租户筛选。
func oauthDB(db *gorm.DB, ctx context.Context) *gorm.DB {
	tx := db.WithContext(ctx)
	if id, ok := tenant.ID(ctx); ok && !tenant.Enabled(tx) {
		return tx.Where("tenant_id = ?", id).Session(&gorm.Session{})
	}
	return tx
}

func (r *OAuthClientRepository) WithContext(ctx context.Context) OAuthClientRepositoryInterface {
	return &OAuthClientRepository{
		db:             oauthDB(r.db, ctx),
		ctx:            ctx,
		BaseRepository: db.NewBaseRepository[model.OAuthClient](r.db.WithContext(ctx)),
	}
}

func (r *OAuthClientRepository) FindByID(id uint) (*model.OAuthClient, error) {
	var client model.OAuthClient
	if err := r.db.First(&client, id).Error; err != nil {
		return nil, err
	}
	return &client, nil
}

func (r *OAuthClientRepository) FindByClientID(clientID string) (*model.OAuthClient, error) {
	var client model.OAuthClient
	tx := r.db
	if _, ok := tenant.ID(r.ctx); !ok && tenant.Enabled(tx) {
		tx = tx.WithContext(tenant.WithOAuthClientLookup(tx.Statement.Context))
	}
	if err := tx.Where("client_id = ?", clientID).First(&client).Error; err != nil {
		return nil, err
	}
	return &client, nil
}

func (r *OAuthClientRepository) Save(client *model.OAuthClient) error {
	if id, ok := tenant.ID(r.ctx); ok {
		if client.TenantID != "" && client.TenantID != id {
			return gorm.ErrRecordNotFound
		}
		client.TenantID = id
	}
	return r.db.Save(client).Error
}

func (r *OAuthClientRepository) Delete(ids ...any) error {
	return r.db.Delete(&model.OAuthClient{}, ids).Error
}

func (r *OAuthClientRepository) Retrieve(page, pageSize int, fn func(db *gorm.DB)) (int64, []model.OAuthClient, error) {
	var count int64
	var list []model.OAuthClient
	query := r.db.Model(&model.OAuthClient{})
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
