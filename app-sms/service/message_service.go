package service

import (
	"context"
	"errors"
	"time"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

type RetrieveMessageReq struct {
	router.PageReq
	BatchNo          string `json:"batchNo" form:"batchNo" validate:"omitempty,max=64" label:"批次号"`
	PhoneLike        string `json:"phone" form:"phone" validate:"omitempty,max=32" label:"手机号"`
	TemplateCodeLike string `json:"templateCode" form:"templateCode" validate:"omitempty,max=64" label:"模板编码"`
	ProviderCodeLike string `json:"providerCode" form:"providerCode" validate:"omitempty,max=32" label:"服务商"`
	StatusLike       string `json:"status" form:"status" validate:"omitempty,max=16" label:"状态"`
	StartDate        string `json:"startDate" form:"startDate" validate:"omitempty" label:"开始日期"`
	EndDate          string `json:"endDate" form:"endDate" validate:"omitempty" label:"结束日期"`
}

type MessageService struct {
	repo     repository.MessageRepositoryInterface
	sendSvc  *SendService
	validate *validatorv10.Validate
}

func NewMessageService(
	repo repository.MessageRepositoryInterface,
	sendSvc *SendService,
	validate *validatorv10.Validate,
) *MessageService {
	return &MessageService{repo: repo, sendSvc: sendSvc, validate: validate}
}

func (s *MessageService) Detail(ctx context.Context, id uint) (*model.Message, error) {
	return s.repo.WithContext(ctx).Detail(id)
}

func (s *MessageService) Delete(ctx context.Context, id uint) error {
	_, err := s.repo.WithContext(ctx).Detail(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return RecordNotFound()
		}
		return err
	}
	return s.repo.WithContext(ctx).Delete(id)
}

func (s *MessageService) Resend(ctx context.Context, id uint) (*model.Message, error) {
	return s.sendSvc.Resend(ctx, id)
}

func (s *MessageService) Retrieve(ctx context.Context, req *RetrieveMessageReq) (int64, []model.Message, error) {
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	return s.repo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		// 额外日期范围过滤
		if req.StartDate != "" {
			if t, err := time.Parse("2006-01-02", req.StartDate); err == nil {
				tx.Where("created_at >= ?", t)
			}
		}
		if req.EndDate != "" {
			if t, err := time.Parse("2006-01-02", req.EndDate); err == nil {
				tx.Where("created_at < ?", t.AddDate(0, 0, 1))
			}
		}
		tx.Order("id desc")
	})
}
