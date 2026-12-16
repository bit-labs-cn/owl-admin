package jwt

import (
	"context"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

type JWTOptions struct {
	SigningKey string `json:"signing-key"`
	Expire     int    `json:"expire"`
	Issuer     string `json:"issuer"`
}

type JWTService struct {
	opt JWTOptions
	db  *gorm.DB
}

func NewJWTService(opt JWTOptions) *JWTService {
	return &JWTService{opt: opt}
}

func (i *JWTService) WithDB(db *gorm.DB) *JWTService {
	i.db = db
	return i
}

func (i *JWTService) Options() JWTOptions {
	return i.opt
}

// ResolveTenant resolves a public tenant selector against the enabled directory.
func (i *JWTService) ResolveTenant(ctx context.Context, code string) (string, error) {
	return tenant.Resolve(ctx, i.db, code)
}

// ActiveTenant verifies the tenant in a signed token is still enabled.
func (i *JWTService) ActiveTenant(ctx context.Context, id string) (bool, error) {
	return tenant.Active(ctx, i.db, id)
}

// LookupTenant checks whether code belongs to an enabled tenant and whether it is the platform tenant.
func (i *JWTService) LookupTenant(ctx context.Context, id string) (bool, bool, error) {
	return tenant.LookupActive(ctx, i.db, id)
}

// LookupMembership checks whether userID is an active member of tenantCode and whether they are a tenant admin.
func (i *JWTService) LookupMembership(ctx context.Context, tenantID string, userID uint) (bool, bool, error) {
	return tenant.LookupMembership(ctx, i.db, tenantID, userID)
}

// ResolveTenantAccess resolves effective membership and delegated-admin access for userID in tenantID.
func (i *JWTService) ResolveTenantAccess(ctx context.Context, tenantID string, userID uint) (bool, bool, bool, error) {
	return tenant.ResolveTenantAccess(ctx, i.db, tenantID, userID)
}

// UserClaims carries the authenticated account and tenant.
type UserClaims struct {
	model.User
	jwt.RegisteredClaims
	TenantID string `json:"tenant_id,omitempty"`
}

func (i *JWTService) GenerateToken(u *model.User) (string, error) {
	return i.GenerateTokenWithTTL(u, time.Second*time.Duration(i.opt.Expire))
}

func (i *JWTService) GenerateTokenWithTTL(u *model.User, ttl time.Duration) (string, error) {
	if u.TenantID == "" && !u.IsSuperAdmin {
		return "", tenant.ErrMissingID
	}
	if ttl <= 0 {
		ttl = time.Second * time.Duration(i.opt.Expire)
	}
	expire := time.Now().Add(ttl)
	claims := UserClaims{
		User:     *u,
		TenantID: u.TenantID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expire),
			Issuer:    i.opt.Issuer,
		},
	}
	tokenClaims := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token, err := tokenClaims.SignedString([]byte(i.opt.SigningKey))

	return token, err
}

func (i *JWTService) ParseToken(token string) (*model.User, error) {
	claims := &UserClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(token *jwt.Token) (any, error) {
		return []byte(i.opt.SigningKey), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if claims.TenantID == "" && !claims.User.IsSuperAdmin {
		return nil, tenant.ErrMissingID
	}
	claims.User.TenantID = claims.TenantID
	return &claims.User, nil
}
