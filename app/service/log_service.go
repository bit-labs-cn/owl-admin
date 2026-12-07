package service

import (
	"context"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/jinzhu/copier"
	"gorm.io/gorm"
)

type LogService struct {
	logRepo   repository.LogRepositoryInterface // 日志仓储接口
	dataScope *DataScopeService
	validate  *validatorv10.Validate
}

func NewLogService(repo repository.LogRepositoryInterface, dataScope *DataScopeService, validate *validatorv10.Validate) *LogService {
	return &LogService{logRepo: repo, dataScope: dataScope, validate: validate}
}

// scopeFor 解析当前登录用户的数据范围。内部调用或测试没有登录用户时不套范围。
func (i *LogService) scopeFor(ctx context.Context) (DataScope, bool, error) {
	if i.dataScope == nil {
		return DataScope{}, false, nil
	}
	return i.dataScope.ResolveActor(ctx)
}

// 记录登录日志

type CreateOperationLogReq struct {
	UserId    int    `json:"userId" validate:"required,gte=1" label:"用户编号"`            // 用户编号
	UserName  string `json:"userName" validate:"required,max=64" label:"用户名称"`         // 用户名称
	UserType  string `json:"userType" validate:"required,max=32" label:"用户类型"`         // 用户类型（user/super_admin）
	Method    string `json:"method" validate:"required,max=16" label:"请求方法"`           // 请求方法
	Path      string `json:"path" validate:"required,max=255" label:"请求路径"`            // 请求路径
	ApiName   string `json:"apiName" validate:"omitempty,max=64" label:"接口名称"`         // 接口中文名称
	Status    int    `json:"status" validate:"required,gte=100,lte=599" label:"状态码"`   // 响应状态码（HTTP）
	CostMs    int    `json:"costMs" validate:"omitempty,gte=0" label:"耗时"`             // 耗时毫秒
	Ip        string `json:"ip" validate:"omitempty,max=64" label:"IP"`                // 客户端 IP
	UserAgent string `json:"userAgent" validate:"omitempty,max=255" label:"UserAgent"` // 客户端 UA
	ReqBody   string `json:"reqBody" validate:"omitempty" label:"请求体"`                 // 请求体（文本）
}

type CreateLoginLogReq struct {
	UserId    int    `json:"userId" validate:"required,gte=1" label:"用户编号"`            // 用户编号
	UserName  string `json:"userName" validate:"required,max=64" label:"用户名称"`         // 用户名称
	UserType  string `json:"userType" validate:"required,max=32" label:"用户类型"`         // 用户类型（user/super_admin）
	LoginTime string `json:"loginTime" validate:"required" label:"登录时间"`               // 登录时间（Y-m-d H:i:s）
	Ip        string `json:"ip" validate:"omitempty,max=64" label:"IP"`                // 客户端 IP
	UserAgent string `json:"userAgent" validate:"omitempty,max=255" label:"UserAgent"` // 客户端 UA
}

func (i *LogService) CreateLoginLog(ctx context.Context, req *CreateLoginLogReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	var log model.LoginLog
	err := copier.Copy(&log, req)
	if err != nil {
		return err
	}

	return i.logRepo.WithContext(ctx).SaveLoginLog(&log)
}

func (i *LogService) CreateOperationLog(ctx context.Context, req *CreateOperationLogReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	var log model.OperationLog
	err := copier.Copy(&log, req)
	if err != nil {
		return err
	}

	return i.logRepo.WithContext(ctx).SaveOperationLog(&log)
}

type RetrieveLoginLogsReq struct {
	router.PageReq
	UserNameLike     string `json:"userName"`  // 用户名模糊
	Ip               string `json:"ip"`        // IP 地址
	UserType         string `json:"userType"`  // 用户类型（user/super_admin）
	LoginTimeBetween string `json:"loginTime"` // 登录时间区间（Y-m-d H:i:s，逗号分隔 "start,end"）
}

// ListMyLoginLogs 分页返回指定用户自己的登录记录。
func (i *LogService) ListMyLoginLogs(ctx context.Context, userID uint, page, pageSize int) (count int64, list []model.LoginLog, err error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return i.logRepo.WithContext(ctx).RetrieveLoginLogs(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userID)
	})
}

func (i *LogService) RetrieveLoginLogs(ctx context.Context, req *RetrieveLoginLogsReq) (count int64, list []model.LoginLog, err error) {
	if err := i.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	scope, scoped, err := i.scopeFor(ctx)
	if err != nil {
		return 0, nil, err
	}

	return i.logRepo.WithContext(ctx).RetrieveLoginLogs(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("login_time desc")
		if scoped {
			scope.ApplyUserColumn(tx, "user_id")
		}
	})
}

type RetrieveOperationLogsReq struct {
	router.PageReq
	UserNameLike     string `json:"userName"`  // 用户名
	PathLike         string `json:"path"`      // 请求路径（模糊）
	Method           string `json:"method"`    // 请求方法
	Status           *int   `json:"status"`    // 状态码
	CreatedAtBetween string `json:"createdAt"` // 创建时间区间查询
}

func (i *LogService) RetrieveOperationLogs(ctx context.Context, req *RetrieveOperationLogsReq) (count int64, list []model.OperationLog, err error) {
	if err := i.validate.Struct(req); err != nil {
		return 0, nil, err
	}
	scope, scoped, err := i.scopeFor(ctx)
	if err != nil {
		return 0, nil, err
	}
	return i.logRepo.WithContext(ctx).RetrieveOperationLogs(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("created_at desc")
		if scoped {
			scope.ApplyUserColumn(tx, "user_id")
		}
	})
}
