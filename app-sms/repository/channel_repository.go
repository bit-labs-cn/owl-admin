package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type ChannelRepositoryInterface interface {
	Create(m *model.Channel) error
	Save(m *model.Channel) error
	Delete(ids ...any) error
	Detail(id any) (*model.Channel, error)
	Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Channel, err error)
	FindDefault() (*model.Channel, error)
	contract.WithContext[ChannelRepositoryInterface]
}

type ChannelRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.Channel]
}

var _ ChannelRepositoryInterface = (*ChannelRepository)(nil)

func NewChannelRepository(d *gorm.DB) ChannelRepositoryInterface {
	return &ChannelRepository{db: d, BaseRepository: db.NewBaseRepository[model.Channel](d)}
}

func (i *ChannelRepository) WithContext(ctx context.Context) ChannelRepositoryInterface {
	d := i.db.WithContext(ctx)
	return &ChannelRepository{db: d, ctx: ctx, BaseRepository: db.NewBaseRepository[model.Channel](d)}
}

func (i *ChannelRepository) Create(m *model.Channel) error {
	return i.db.WithContext(i.ctx).Create(m).Error
}

func (i *ChannelRepository) Save(m *model.Channel) error { return i.BaseRepository.Save(m) }

func (i *ChannelRepository) Delete(ids ...any) error { return i.BaseRepository.Delete(ids...) }

func (i *ChannelRepository) Detail(id any) (*model.Channel, error) {
	return i.BaseRepository.Detail(id)
}

func (i *ChannelRepository) Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Channel, err error) {
	br := db.NewBaseRepository[model.Channel](i.db.WithContext(i.ctx))
	return br.Retrieve(page, pageSize, fn)
}

// FindDefault 查找第一个启用的通道作为默认通道
func (i *ChannelRepository) FindDefault() (*model.Channel, error) {
	var m model.Channel
	err := i.db.WithContext(i.ctx).Where("is_enabled = ?", true).Order("id asc").First(&m).Error
	return &m, err
}
