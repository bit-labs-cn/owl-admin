package service

import (
	"context"
	"errors"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/jinzhu/copier"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

type CreateChannelReq struct {
	Name          string `json:"name" validate:"required,max=64" label:"通道名称"`
	Strategy      string `json:"strategy" validate:"required,oneof=priority round_robin random" label:"策略"`
	ProviderIDs   string `json:"providerIds" validate:"required" label:"服务商ID列表"`
	RetryCount    int    `json:"retryCount" validate:"omitempty,min=0,max=10" label:"最大重试次数"`
	RetryInterval int    `json:"retryInterval" validate:"omitempty,min=1,max=300" label:"重试间隔(秒)"`
	IsEnabled     bool   `json:"isEnabled" label:"是否启用"`
	Remark        string `json:"remark" validate:"omitempty,max=255" label:"备注"`
}

type UpdateChannelReq struct {
	ID uint `json:"-" validate:"required" label:"主键"`
	CreateChannelReq
}

type RetrieveChannelReq struct {
	router.PageReq
	NameLike  string `json:"name" form:"name" validate:"omitempty,max=64" label:"通道名称"`
	IsEnabled *bool  `json:"isEnabled" form:"isEnabled" label:"是否启用"`
}

type ChannelService struct {
	repo     repository.ChannelRepositoryInterface
	locker   redis.LockerFactory
	validate *validatorv10.Validate
}

func NewChannelService(
	repo repository.ChannelRepositoryInterface,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *ChannelService {
	return &ChannelService{repo: repo, locker: locker, validate: validate}
}

func (s *ChannelService) Create(ctx context.Context, req *CreateChannelReq) (*model.Channel, error) {
	if err := s.validate.Struct(req); err != nil {
		return nil, err
	}
	if req.RetryCount == 0 {
		req.RetryCount = 3
	}
	if req.RetryInterval == 0 {
		req.RetryInterval = 5
	}
	m := &model.Channel{}
	if err := copier.Copy(m, req); err != nil {
		return nil, err
	}
	if err := s.repo.WithContext(ctx).Create(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *ChannelService) Update(ctx context.Context, req *UpdateChannelReq) error {
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	l := s.locker.New()
	if err := l.Lock("sms:channel:update:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	old, err := s.repo.WithContext(ctx).Detail(req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return RecordNotFound()
		}
		return err
	}
	if err := copier.Copy(old, &req.CreateChannelReq); err != nil {
		return err
	}
	old.ID = req.ID
	return s.repo.WithContext(ctx).Save(old)
}

func (s *ChannelService) Delete(ctx context.Context, id uint) error {
	return s.repo.WithContext(ctx).Delete(id)
}

func (s *ChannelService) Detail(ctx context.Context, id uint) (*model.Channel, error) {
	return s.repo.WithContext(ctx).Detail(id)
}

func (s *ChannelService) Retrieve(ctx context.Context, req *RetrieveChannelReq) (int64, []model.Channel, error) {
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	return s.repo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("id desc")
	})
}
