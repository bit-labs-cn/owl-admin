package service

import (
	"context"
	"errors"
	"strings"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

type CreateTemplateReq struct {
	Name           string `json:"name" validate:"required,max=128" label:"模板名称"`
	Code           string `json:"code" validate:"required,max=64" label:"模板编码"`
	Content        string `json:"content" validate:"required,max=500" label:"模板内容"`
	Variables      string `json:"variables" validate:"omitempty,max=500" label:"变量列表"`
	ProviderTplMap string `json:"providerTplMap" validate:"omitempty" label:"服务商模板映射"`
	Category       string `json:"category" validate:"omitempty,oneof=verification notification marketing" label:"分类"`
	Status         string `json:"status" validate:"omitempty,oneof=draft active disabled" label:"状态"`
	ChannelID      string `json:"channelId,omitempty" validate:"omitempty" label:"指定通道ID"`
	Remark         string `json:"remark" validate:"omitempty,max=255" label:"备注"`
}

type UpdateTemplateReq struct {
	ID uint `json:"-" validate:"required" label:"主键"`
	CreateTemplateReq
}

type RetrieveTemplateReq struct {
	router.PageReq
	NameLike     string `json:"name" form:"name" validate:"omitempty,max=128" label:"模板名称"`
	CodeLike     string `json:"code" form:"code" validate:"omitempty,max=64" label:"模板编码"`
	CategoryLike string `json:"category" form:"category" validate:"omitempty,max=32" label:"分类"`
	StatusLike   string `json:"status" form:"status" validate:"omitempty,max=16" label:"状态"`
}

type TemplateService struct {
	repo     repository.TemplateRepositoryInterface
	locker   redis.LockerFactory
	validate *validatorv10.Validate
}

func NewTemplateService(
	repo repository.TemplateRepositoryInterface,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *TemplateService {
	return &TemplateService{repo: repo, locker: locker, validate: validate}
}

func (s *TemplateService) Create(ctx context.Context, req *CreateTemplateReq) (*model.Template, error) {
	if err := s.validate.Struct(req); err != nil {
		return nil, err
	}
	l := s.locker.New()
	if err := l.Lock("sms:template:create"); err != nil {
		return nil, err
	}
	defer l.Unlock()

	cnt, err := s.repo.WithContext(ctx).CountByCodeExcludeID(req.Code, 0)
	if err != nil {
		return nil, err
	}
	if cnt > 0 {
		return nil, TemplateCodeExists()
	}

	m := &model.Template{}
	if err := applyTemplateReq(m, req); err != nil {
		return nil, err
	}
	if m.Category == "" {
		m.Category = model.TemplateCategoryNotification
	}
	if m.Status == "" {
		m.Status = model.TemplateStatusDraft
	}
	if err := s.repo.WithContext(ctx).Create(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *TemplateService) Update(ctx context.Context, req *UpdateTemplateReq) error {
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	l := s.locker.New()
	if err := l.Lock("sms:template:update:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	cnt, err := s.repo.WithContext(ctx).CountByCodeExcludeID(req.Code, req.ID)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return TemplateCodeExists()
	}

	old, err := s.repo.WithContext(ctx).Detail(req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return RecordNotFound()
		}
		return err
	}
	if err := applyTemplateReq(old, &req.CreateTemplateReq); err != nil {
		return err
	}
	old.ID = req.ID
	return s.repo.WithContext(ctx).Save(old)
}

func applyTemplateReq(m *model.Template, req *CreateTemplateReq) error {
	channelID, err := parseOptionalChannelID(req.ChannelID)
	if err != nil {
		return err
	}
	m.Name = req.Name
	m.Code = req.Code
	m.Content = req.Content
	m.Variables = req.Variables
	m.ProviderTplMap = req.ProviderTplMap
	m.Category = req.Category
	m.Status = req.Status
	m.Remark = req.Remark
	m.ChannelID = channelID
	return nil
}

func parseOptionalChannelID(raw string) (*uint, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id := cast.ToUint(raw)
	if id == 0 {
		return nil, errors.New("无效的通道ID")
	}
	return &id, nil
}

func (s *TemplateService) Delete(ctx context.Context, id uint) error {
	return s.repo.WithContext(ctx).Delete(id)
}

func (s *TemplateService) Detail(ctx context.Context, id uint) (*model.Template, error) {
	return s.repo.WithContext(ctx).Detail(id)
}

func (s *TemplateService) Retrieve(ctx context.Context, req *RetrieveTemplateReq) (int64, []model.Template, error) {
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	return s.repo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("id desc")
	})
}
