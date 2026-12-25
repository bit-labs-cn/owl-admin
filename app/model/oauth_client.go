package model

import (
	"slices"
	"strings"

	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/db"
)

const (
	OAuthClientTypeConfidential = "confidential"
	OAuthClientTypePublic       = "public"

	OAuthClientStatusEnabled  = 1
	OAuthClientStatusDisabled = 0

	OAuthSigningAlgRS256 = "RS256"
	OAuthSigningAlgHS256 = "HS256"
)

// OAuthClient 标准 OAuth 2.0 客户端注册表（RFC 6749 Section 2）。
type OAuthClient struct {
	db.BaseModel
	tenant.Owned
	ClientID                 string   `gorm:"column:client_id;type:varchar(128);uniqueIndex;not null;comment:客户端ID" json:"client_id"`
	ClientSecretHash         string   `gorm:"column:client_secret_hash;type:varchar(256);comment:客户端密钥SHA256哈希" json:"-"`
	ClientType               string   `gorm:"column:client_type;type:varchar(32);default:confidential;not null;comment:客户端类型(confidential/public)" json:"client_type"`
	Name                     string   `gorm:"column:name;type:varchar(128);not null;comment:应用名称" json:"name"`
	Logo                     string   `gorm:"column:logo;type:varchar(512);comment:应用图标" json:"logo"`
	RedirectURIs             []string `gorm:"column:redirect_uris;serializer:json;type:text;comment:回调地址白名单" json:"redirect_uris"`
	PostLogoutRedirectURIs   []string `gorm:"column:post_logout_redirect_uris;serializer:json;type:text;comment:登出回调地址白名单" json:"post_logout_redirect_uris"`
	BackchannelLogoutURI     string   `gorm:"column:backchannel_logout_uri;type:varchar(512);comment:后端单点登出通知地址" json:"backchannel_logout_uri"`
	IDTokenSignedResponseAlg string   `gorm:"column:id_token_signed_response_alg;type:varchar(16);default:'RS256';comment:签名算法(RS256/HS256)" json:"id_token_signed_response_alg"`
	AllowedScopes            string   `gorm:"column:allowed_scopes;type:varchar(512);default:'openid profile email phone offline_access';comment:允许的Scope(空格分隔)" json:"allowed_scopes"`
	GrantTypes               string   `gorm:"column:grant_types;type:varchar(256);default:'authorization_code refresh_token';comment:允许的授权模式" json:"grant_types"`
	SkipConsent              bool     `gorm:"column:skip_consent;default:false;comment:是否跳过授权确认页" json:"skip_consent"`
	Status                   int      `gorm:"column:status;default:1;not null;comment:状态(1启用/0禁用)" json:"status"`
}

func (OAuthClient) TableName() string {
	return "admin_oauth_client"
}

// HasRedirectURI 严格按 RFC 6749 Section 3.1.2.3 进行精确字符串匹配。
func (c *OAuthClient) HasRedirectURI(uri string) bool {
	if uri == "" {
		return false
	}
	return slices.Contains(c.RedirectURIs, uri)
}

// HasPostLogoutRedirectURI 精确匹配登出后回调地址白名单。
func (c *OAuthClient) HasPostLogoutRedirectURI(uri string) bool {
	if uri == "" {
		return false
	}
	return slices.Contains(c.PostLogoutRedirectURIs, uri)
}

// EffectiveSigningAlg 返回客户端生效的 JWT 签名算法，默认为 RS256。
func (c *OAuthClient) EffectiveSigningAlg() string {
	if c != nil && strings.EqualFold(strings.TrimSpace(c.IDTokenSignedResponseAlg), OAuthSigningAlgHS256) {
		return OAuthSigningAlgHS256
	}
	return OAuthSigningAlgRS256
}

// SupportsGrantType 检查客户端是否被允许使用指定的 grant_type。
func (c *OAuthClient) SupportsGrantType(grantType string) bool {
	if grantType == "" {
		return false
	}
	return slices.Contains(strings.Fields(c.GrantTypes), grantType)
}

// ValidateScopes 校验请求的 scope 是否均在 AllowedScopes 范围内，返回规范化后的空格分隔 scope。
func (c *OAuthClient) ValidateScopes(requested string) (string, bool) {
	allowed := strings.Fields(c.AllowedScopes)
	req := strings.Fields(requested)
	if len(req) == 0 {
		return strings.Join(allowed, " "), true
	}
	for _, s := range req {
		if !slices.Contains(allowed, s) {
			return "", false
		}
	}
	return strings.Join(req, " "), true
}
