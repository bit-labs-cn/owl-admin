package service

import (
	"context"
	"errors"
	"strings"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl-admin/app-sms/service/sms_provider"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/jinzhu/copier"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

type CreateProviderReq struct {
	Name       string `json:"name" validate:"required,max=64" label:"服务商名称"`
	Code       string `json:"code" validate:"required,max=32" label:"服务商编码"`
	ConfigJSON string `json:"configJson" validate:"required" label:"配置JSON"`
	IsEnabled  bool   `json:"isEnabled" label:"是否启用"`
	Remark     string `json:"remark" validate:"omitempty,max=255" label:"备注"`
}

type UpdateProviderReq struct {
	ID uint `json:"-" validate:"required" label:"主键"`
	CreateProviderReq
}

type RetrieveProviderReq struct {
	router.PageReq
	NameLike  string `json:"name" form:"name" validate:"omitempty,max=64" label:"服务商名称"`
	CodeLike  string `json:"code" form:"code" validate:"omitempty,max=32" label:"服务商编码"`
	IsEnabled *bool  `json:"isEnabled" form:"isEnabled" label:"是否启用"`
}

type ProviderDetailResp struct {
	ID        uint              `json:"id,string"`
	Name      string            `json:"name"`
	Code      string            `json:"code"`
	Config    map[string]string `json:"config"`
	IsEnabled bool              `json:"isEnabled"`
	Remark    string            `json:"remark"`
	CreatedAt string            `json:"createdAt,omitempty"`
	UpdatedAt string            `json:"updatedAt,omitempty"`
}

type ProviderService struct {
	repo     repository.ProviderRepositoryInterface
	locker   redis.LockerFactory
	validate *validatorv10.Validate
}

func NewProviderService(
	repo repository.ProviderRepositoryInterface,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *ProviderService {
	return &ProviderService{repo: repo, locker: locker, validate: validate}
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "duplicate") || strings.Contains(lower, "unique constraint")
}

func (s *ProviderService) assertProviderCodeAvailable(ctx context.Context, code string, excludeID uint) error {
	cnt, err := s.repo.WithContext(ctx).CountByCode(code, excludeID)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return ProviderCodeExists()
	}
	return nil
}

func (s *ProviderService) Create(ctx context.Context, req *CreateProviderReq) (*model.Provider, error) {
	if err := s.validate.Struct(req); err != nil {
		return nil, err
	}
	if err := sms_provider.ValidateConfigJSON(req.Code, req.ConfigJSON); err != nil {
		return nil, err
	}
	l := s.locker.New()
	if err := l.Lock("sms:provider:create"); err != nil {
		return nil, err
	}
	defer l.Unlock()

	if err := s.assertProviderCodeAvailable(ctx, req.Code, 0); err != nil {
		return nil, err
	}

	m := &model.Provider{}
	if err := copier.Copy(m, req); err != nil {
		return nil, err
	}
	if err := s.repo.WithContext(ctx).Create(m); err != nil {
		if isDuplicateKeyError(err) {
			return nil, ProviderCodeExists()
		}
		return nil, err
	}
	return m, nil
}

func (s *ProviderService) Update(ctx context.Context, req *UpdateProviderReq) error {
	if err := s.validate.Struct(req); err != nil {
		return err
	}
	if err := sms_provider.ValidateConfigJSON(req.Code, req.ConfigJSON); err != nil {
		return err
	}
	l := s.locker.New()
	if err := l.Lock("sms:provider:update:" + cast.ToString(req.ID)); err != nil {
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

	// 如果修改了编码，检查唯一性
	if req.Code != old.Code {
		if err := s.assertProviderCodeAvailable(ctx, req.Code, req.ID); err != nil {
			return err
		}
	}

	if err := copier.Copy(old, &req.CreateProviderReq); err != nil {
		return err
	}
	old.ID = req.ID
	if err := s.repo.WithContext(ctx).Save(old); err != nil {
		if isDuplicateKeyError(err) {
			return ProviderCodeExists()
		}
		return err
	}
	return nil
}

func (s *ProviderService) Delete(ctx context.Context, id uint) error {
	l := s.locker.New()
	if err := l.Lock("sms:provider:delete:" + cast.ToString(id)); err != nil {
		return err
	}
	defer l.Unlock()
	return s.repo.WithContext(ctx).Delete(id)
}

func (s *ProviderService) Detail(ctx context.Context, id uint) (*ProviderDetailResp, error) {
	m, err := s.repo.WithContext(ctx).Detail(id)
	if err != nil {
		return nil, err
	}
	cfg, err := sms_provider.ParseConfigMap(m.Code, m.ConfigJSON)
	if err != nil {
		return nil, err
	}
	resp := &ProviderDetailResp{
		ID:        m.ID,
		Name:      m.Name,
		Code:      m.Code,
		Config:    cfg,
		IsEnabled: m.IsEnabled,
		Remark:    m.Remark,
	}
	if m.CreatedAt != nil {
		resp.CreatedAt = m.CreatedAt.Format("2006-01-02 15:04:05")
	}
	if m.UpdatedAt != nil {
		resp.UpdatedAt = m.UpdatedAt.Format("2006-01-02 15:04:05")
	}
	return resp, nil
}

func (s *ProviderService) ListProviderTypes() []sms_provider.ProviderTypeInfo {
	return sms_provider.AllProviderTypes()
}

func (s *ProviderService) Retrieve(ctx context.Context, req *RetrieveProviderReq) (int64, []model.Provider, error) {
	if err := s.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	return s.repo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("id desc")
	})
}
