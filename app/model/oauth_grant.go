package model

import (
	"slices"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/db"
)

const (
	OAuthGrantStatusActive  = 1
	OAuthGrantStatusRevoked = 0
)

// OAuthGrant 用户对 OAuth 客户端应用的授权记录（Consent & Grant）。
type OAuthGrant struct {
	db.BaseModel
	tenant.Owned
	UserID           uint       `gorm:"column:user_id;not null;index:idx_oauth_grant_user_client,priority:1;comment:用户ID" json:"user_id"`
	ClientID         string     `gorm:"column:client_id;type:varchar(128);not null;index:idx_oauth_grant_user_client,priority:2;index;comment:客户端ID" json:"client_id"`
	Scope            string     `gorm:"column:scope;type:varchar(512);not null;comment:已授权Scope(空格分隔)" json:"scope"`
	GrantType        string     `gorm:"column:grant_type;type:varchar(64);default:'authorization_code';not null;comment:授权模式" json:"grant_type"`
	Status           int        `gorm:"column:status;default:1;not null;index;comment:状态(1有效/0已撤销)" json:"status"`
	IP               string     `gorm:"column:ip;type:varchar(64);comment:授权IP" json:"ip"`
	UserAgent        string     `gorm:"column:user_agent;type:varchar(512);comment:授权设备User-Agent" json:"user_agent"`
	LastAuthorizedAt time.Time  `gorm:"column:last_authorized_at;not null;comment:最近授权时间" json:"last_authorized_at"`
	LastUsedAt       *time.Time `gorm:"column:last_used_at;comment:最近使用令牌时间" json:"last_used_at"`
	RevokedAt        *time.Time `gorm:"column:revoked_at;comment:撤销时间" json:"revoked_at"`
	RevokedBy        uint       `gorm:"column:revoked_by;default:0;comment:撤销操作人ID(0为系统)" json:"revoked_by"`
	RevokeReason     string     `gorm:"column:revoke_reason;type:varchar(255);comment:撤销原因" json:"revoke_reason"`
}

func (OAuthGrant) TableName() string {
	return "admin_oauth_grant"
}

// CoversScopes 检查当前有效授权是否已覆盖请求的所有 scope。
func (g *OAuthGrant) CoversScopes(requested string) bool {
	if g == nil || g.Status != OAuthGrantStatusActive {
		return false
	}
	granted := strings.Fields(g.Scope)
	req := strings.Fields(requested)
	if len(req) == 0 {
		return len(granted) > 0
	}
	for _, s := range req {
		if !slices.Contains(granted, s) {
			return false
		}
	}
	return true
}

// MergeScopes 合并原有 scope 与新增 scope，去重并保持顺序。
func MergeScopes(existing, incoming string) string {
	seen := make(map[string]struct{})
	var merged []string
	for _, s := range append(strings.Fields(existing), strings.Fields(incoming)...) {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		merged = append(merged, s)
	}
	return strings.Join(merged, " ")
}
