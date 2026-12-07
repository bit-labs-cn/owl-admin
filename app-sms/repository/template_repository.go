package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type TemplateRepositoryInterface interface {
	Create(m *model.Template) error
	Save(m *model.Template) error
	Delete(ids ...any) error
	Detail(id any) (*model.Template, error)
	Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Template, err error)
	FindByCode(code string) (*model.Template, error)
	CountByCodeExcludeID(code string, excludeID uint) (int64, error)
	contract.WithContext[TemplateRepositoryInterface]
}

type TemplateRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.Template]
}

var _ TemplateRepositoryInterface = (*TemplateRepository)(nil)

func NewTemplateRepository(d *gorm.DB) TemplateRepositoryInterface {
	return &TemplateRepository{db: d, BaseRepository: db.NewBaseRepository[model.Template](d)}
}

func (i *TemplateRepository) WithContext(ctx context.Context) TemplateRepositoryInterface {
	d := i.db.WithContext(ctx)
	return &TemplateRepository{db: d, ctx: ctx, BaseRepository: db.NewBaseRepository[model.Template](d)}
}

func (i *TemplateRepository) Create(m *model.Template) error {
	return i.db.WithContext(i.ctx).Create(m).Error
}

func (i *TemplateRepository) Save(m *model.Template) error { return i.BaseRepository.Save(m) }

func (i *TemplateRepository) Delete(ids ...any) error { return i.BaseRepository.Delete(ids...) }

func (i *TemplateRepository) Detail(id any) (*model.Template, error) {
	return i.BaseRepository.Detail(id)
}

func (i *TemplateRepository) Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Template, err error) {
	br := db.NewBaseRepository[model.Template](i.db.WithContext(i.ctx))
	return br.Retrieve(page, pageSize, fn)
}

func (i *TemplateRepository) FindByCode(code string) (*model.Template, error) {
	var m model.Template
	err := i.db.WithContext(i.ctx).Where("code = ?", code).First(&m).Error
	return &m, err
}

func (i *TemplateRepository) CountByCodeExcludeID(code string, excludeID uint) (int64, error) {
	var cnt int64
	q := i.db.WithContext(i.ctx).Model(&model.Template{}).Where("code = ?", code)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&cnt).Error
	return cnt, err
}
