package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type ProviderRepositoryInterface interface {
	Create(m *model.Provider) error
	Save(m *model.Provider) error
	Delete(ids ...any) error
	Detail(id any) (*model.Provider, error)
	Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Provider, err error)
	FindByCode(code string) (*model.Provider, error)
	CountByCode(code string, excludeID uint) (int64, error)
	FindEnabledByIDs(ids []uint) ([]model.Provider, error)
	contract.WithContext[ProviderRepositoryInterface]
}

type ProviderRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.Provider]
}

var _ ProviderRepositoryInterface = (*ProviderRepository)(nil)

func NewProviderRepository(d *gorm.DB) ProviderRepositoryInterface {
	return &ProviderRepository{db: d, BaseRepository: db.NewBaseRepository[model.Provider](d)}
}

func (i *ProviderRepository) WithContext(ctx context.Context) ProviderRepositoryInterface {
	d := i.db.WithContext(ctx)
	return &ProviderRepository{db: d, ctx: ctx, BaseRepository: db.NewBaseRepository[model.Provider](d)}
}

func (i *ProviderRepository) Create(m *model.Provider) error {
	return i.db.WithContext(i.ctx).Create(m).Error
}

func (i *ProviderRepository) Save(m *model.Provider) error { return i.BaseRepository.Save(m) }

func (i *ProviderRepository) Delete(ids ...any) error { return i.BaseRepository.Delete(ids...) }

func (i *ProviderRepository) Detail(id any) (*model.Provider, error) {
	return i.BaseRepository.Detail(id)
}

func (i *ProviderRepository) Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Provider, err error) {
	br := db.NewBaseRepository[model.Provider](i.db.WithContext(i.ctx))
	return br.Retrieve(page, pageSize, fn)
}

func (i *ProviderRepository) FindByCode(code string) (*model.Provider, error) {
	var m model.Provider
	err := i.db.WithContext(i.ctx).Where("code = ?", code).First(&m).Error
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// CountByCode 统计编码占用数（含软删除记录，与唯一索引一致）
func (i *ProviderRepository) CountByCode(code string, excludeID uint) (int64, error) {
	var count int64
	q := i.db.WithContext(i.ctx).Model(&model.Provider{}).Unscoped().Where("code = ?", code)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count, err
}

func (i *ProviderRepository) FindEnabledByIDs(ids []uint) ([]model.Provider, error) {
	var list []model.Provider
	err := i.db.WithContext(i.ctx).Where("id IN ? AND is_enabled = ?", ids, true).Find(&list).Error
	return list, err
}
