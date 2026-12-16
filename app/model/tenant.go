package model

import (
	"time"

	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/db"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

const (
	TenantStatusEnabled  = 1
	TenantStatusDisabled = 2
)

// Tenant 租户目录模型（平台级表，不归属于单个租户；以唯一 code 作为主键，不设独立 id 列）。
type Tenant struct {
	Code         string          `gorm:"column:code;size:64;primaryKey;comment:租户编码" json:"code"`
	Name         string          `gorm:"size:128;not null;comment:租户名称" json:"name"`
	Status       int             `gorm:"not null;default:1;comment:状态(1启用,2禁用)" json:"status"`
	IsPlatform   bool            `gorm:"not null;default:false;comment:是否平台管理租户" json:"isPlatform"`
	ContactName  string          `gorm:"size:64;comment:联系人" json:"contactName"`
	ContactPhone string          `gorm:"size:32;comment:联系电话" json:"contactPhone"`
	Remark       string          `gorm:"size:255;comment:备注" json:"remark"`
	CreatedAt    *time.Time      `json:"createdAt,omitempty"`
	UpdatedAt    *time.Time      `json:"updatedAt,omitempty"`
	DeletedAt    *gorm.DeletedAt `gorm:"index" json:"deletedAt,omitempty"`
	CreatorID    string          `gorm:"comment:创建人" json:"creatorID,omitempty"`
	CreatorName  string          `gorm:"comment:创建人名称" json:"creatorName,omitempty"`
	UpdaterID    string          `gorm:"comment:修改人" json:"updaterID,omitempty"`
	UpdaterName  string          `gorm:"comment:修改人名称" json:"updaterName,omitempty"`
}

func (Tenant) TableName() string { return "admin_tenant" }

// BeforeCreate 在新建租户前记录创建人上下文。
func (t *Tenant) BeforeCreate(tx *gorm.DB) error {
	if tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		ctx := tx.Statement.Context
		t.CreatorID = cast.ToString(ctx.Value("user_id"))
		t.CreatorName = cast.ToString(ctx.Value("username"))
	}
	return nil
}

// BeforeUpdate 在更新租户前记录修改人上下文。
func (t *Tenant) BeforeUpdate(tx *gorm.DB) error {
	if tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		ctx := tx.Statement.Context
		t.UpdaterID = cast.ToString(ctx.Value("user_id"))
		t.UpdaterName = cast.ToString(ctx.Value("username"))
	}
	return nil
}

// Enable 启用租户。
func (t *Tenant) Enable() { t.Status = TenantStatusEnabled }

// Disable 禁用租户。
func (t *Tenant) Disable() { t.Status = TenantStatusDisabled }

// TenantUser 记录用户与租户的多对多成员关系及在该租户内的管理员标记。
type TenantUser struct {
	db.BaseModel
	TenantID string `gorm:"column:tenant_id;size:64;not null;default:'';index;uniqueIndex:uk_tenant_user,priority:1" json:"tenantId"`
	UserID   uint   `gorm:"column:user_id;not null;index;uniqueIndex:uk_tenant_user,priority:2;comment:用户ID" json:"userId,string"`
	Status   int    `gorm:"not null;default:1;comment:成员状态(1启用,2禁用)" json:"status"`
	IsAdmin  bool   `gorm:"not null;default:false;comment:是否租户管理员" json:"isAdmin"`
}

func (TenantUser) TableName() string { return "admin_tenant_user" }

// IsTenantOwned 标记为受租户插件按 tenant_id 隔离的表。
func (TenantUser) IsTenantOwned() bool { return true }

// BeforeCreate 在未启用 PostgreSQL 租户插件（如 SQLite 单测）时自动回填 tenant_id；
// 启用插件时由 AST 重写器统一注入，避免重复提供 tenant_id 列。
func (t *TenantUser) BeforeCreate(tx *gorm.DB) error {
	if err := t.BaseModel.BeforeCreate(tx); err != nil {
		return err
	}
	if !tenant.Enabled(tx) && t.TenantID == "" {
		if id, ok := tenant.ID(tx.Statement.Context); ok {
			t.TenantID = id
		}
	}
	return nil
}

var _ interface{ IsTenantOwned() bool } = (*TenantUser)(nil)
var _ = tenant.Owned{}

// TenantManager 记录平台授权用户可代管的组织（租户）关系。
// 属于平台全局配置表（使用 tenant_code 字段，不纳入 tenant.Owned 隔离），
// 授权后用户切入目标组织即拥有该组织超管身份，但不会在目标租户成员表 admin_tenant_user 中建号。
type TenantManager struct {
	db.BaseModel
	UserID     uint   `gorm:"column:user_id;not null;index;uniqueIndex:uk_tenant_manager,priority:1;comment:用户ID" json:"userId,string"`
	TenantCode string `gorm:"column:tenant_code;size:64;not null;index;uniqueIndex:uk_tenant_manager,priority:2;comment:可管理租户编码" json:"tenantCode"`
	Status     int    `gorm:"not null;default:1;comment:状态(1启用,2禁用)" json:"status"`
	Remark     string `gorm:"size:255;comment:备注" json:"remark"`
}

func (TenantManager) TableName() string { return "admin_tenant_manager" }
