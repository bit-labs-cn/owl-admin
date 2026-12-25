package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	SSOSessionCookieName = "owl_sso_sid"

	defaultAuthCodeTTL     = 5 * time.Minute
	defaultAccessTokenTTL  = 1 * time.Hour
	defaultRefreshTokenTTL = 30 * 24 * time.Hour
	defaultSSOSessionTTL   = 7 * 24 * time.Hour
)

// OAuthError 严格遵循 RFC 6749 Section 4.1.2.1 & Section 5.2 标准错误结构。
type OAuthError struct {
	HTTPStatus  int    `json:"-"`
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

func (e *OAuthError) Error() string {
	if e.Description != "" {
		return e.Code + ": " + e.Description
	}
	return e.Code
}

func newOAuthErr(status int, code, desc string) *OAuthError {
	return &OAuthError{HTTPStatus: status, Code: code, Description: desc}
}

type AuthorizeRequest struct {
	ResponseType        string
	ClientID            string
	RedirectURI         string
	Scope               string
	State               string
	Nonce               string
	CodeChallenge       string
	CodeChallengeMethod string
	Prompt              string
	MaxAge              string
	LoginHint           string
}

type AuthorizeValidated struct {
	Client        *model.OAuthClient
	RedirectURI   string
	GrantedScope  string
	State         string
	Nonce         string
	CodeChallenge string
	Method        string
	Prompts       []string
	MaxAge        *int64
	LoginHint     string
}

type TokenRequest struct {
	GrantType    string
	Code         string
	RedirectURI  string
	RefreshToken string
	ClientID     string
	ClientSecret string
	CodeVerifier string
	Scope        string
}

// TokenResponse 严格遵循 RFC 6749 Section 5.1 与 OIDC Core 1.0。
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
}

type OAuthAccessClaims struct {
	Scope    string `json:"scope"`
	ClientID string `json:"client_id"`
	TokenUse string `json:"token_use"`
	jwtlib.RegisteredClaims
}

type OIDCIdentityClaims struct {
	PreferredUsername string `json:"preferred_username,omitempty"`
	Name              string `json:"name,omitempty"`
	Picture           string `json:"picture,omitempty"`
	Email             string `json:"email,omitempty"`
	EmailVerified     *bool  `json:"email_verified,omitempty"`
	PhoneNumber       string `json:"phone_number,omitempty"`
	Nonce             string `json:"nonce,omitempty"`
	AuthTime          int64  `json:"auth_time,omitempty"`
	jwtlib.RegisteredClaims
}

// IntrospectResponse 遵循 RFC 7662 Section 2.2 标准响应结构。
type IntrospectResponse struct {
	Active    bool   `json:"active"`
	Scope     string `json:"scope,omitempty"`
	ClientID  string `json:"client_id,omitempty"`
	Username  string `json:"username,omitempty"`
	TokenType string `json:"token_type,omitempty"`
	Exp       int64  `json:"exp,omitempty"`
	Iat       int64  `json:"iat,omitempty"`
	Sub       string `json:"sub,omitempty"`
	Aud       string `json:"aud,omitempty"`
	Iss       string `json:"iss,omitempty"`
	JTI       string `json:"jti,omitempty"`
}

type LogoutTokenClaims struct {
	SID    string         `json:"sid,omitempty"`
	Events map[string]any `json:"events"`
	jwtlib.RegisteredClaims
}

type OAuthServerService struct {
	clientRepo   repository.OAuthClientRepositoryInterface
	clientSvc    *OAuthClientService
	userRepo     repository.UserRepositoryInterface
	store        OAuthStore
	jwtOpt       jwt.JWTOptions
	grantSvc     *OAuthGrantService
	jwks         *OAuthJWKSManager
	httpClient   *http.Client
	cookieDomain string
}

func NewOAuthServerService(
	clientRepo repository.OAuthClientRepositoryInterface,
	clientSvc *OAuthClientService,
	userRepo repository.UserRepositoryInterface,
	store OAuthStore,
	jwtSvc *jwt.JWTService,
) *OAuthServerService {
	var opt jwt.JWTOptions
	if jwtSvc != nil {
		opt = jwtSvc.Options()
	}
	jwks, err := NewOAuthJWKSManager("")
	if err != nil {
		jwks, _ = NewEphemeralOAuthJWKSManager()
	}
	return &OAuthServerService{
		clientRepo: clientRepo,
		clientSvc:  clientSvc,
		userRepo:   userRepo,
		store:      store,
		jwtOpt:     opt,
		jwks:       jwks,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func (s *OAuthServerService) SetJWKSManager(m *OAuthJWKSManager) {
	if s != nil && m != nil {
		s.jwks = m
	}
}

func (s *OAuthServerService) JWKS() map[string]any {
	if s == nil || s.jwks == nil {
		return map[string]any{"keys": []any{}}
	}
	return s.jwks.PublicJWKS()
}

func (s *OAuthServerService) SetGrantService(grantSvc *OAuthGrantService) {
	s.grantSvc = grantSvc
}

func (s *OAuthServerService) SetCookieDomain(domain string) {
	if s == nil {
		return
	}
	s.cookieDomain = strings.TrimSpace(domain)
}

func (s *OAuthServerService) CookieDomain() string {
	if s != nil && s.cookieDomain != "" {
		return s.cookieDomain
	}
	return strings.TrimSpace(os.Getenv("OWL_SSO_COOKIE_DOMAIN"))
}

func (s *OAuthServerService) HasActiveConsent(ctx context.Context, userID uint, clientID, scope string) bool {
	if s.grantSvc == nil {
		return false
	}
	_, ok := s.grantSvc.HasActiveConsent(ctx, userID, clientID, scope)
	return ok
}

func (s *OAuthServerService) Issuer(fallback string) string {
	if strings.TrimSpace(s.jwtOpt.Issuer) != "" && strings.HasPrefix(s.jwtOpt.Issuer, "http") {
		return strings.TrimRight(s.jwtOpt.Issuer, "/")
	}
	return strings.TrimRight(fallback, "/")
}

// ValidateAuthorize 按 RFC 6749 Section 4.1.1 & 4.1.2.1 校验授权请求。
// 注意：若 client_id 或 redirect_uri 无效，返回 directErr（严禁重定向）；其他参数错误返回 redirectErr。
func (s *OAuthServerService) ValidateAuthorize(ctx context.Context, req *AuthorizeRequest) (*AuthorizeValidated, *OAuthError, *OAuthError) {
	if strings.TrimSpace(req.ClientID) == "" {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_request", "client_id is required"), nil
	}
	client, err := s.clientRepo.WithContext(ctx).FindByClientID(strings.TrimSpace(req.ClientID))
	if err != nil || client.Status != model.OAuthClientStatusEnabled {
		return nil, newOAuthErr(http.StatusBadRequest, "unauthorized_client", "unknown or disabled client_id"), nil
	}

	redirectURI := strings.TrimSpace(req.RedirectURI)
	if redirectURI == "" {
		if len(client.RedirectURIs) == 1 {
			redirectURI = client.RedirectURIs[0]
		} else {
			return nil, newOAuthErr(http.StatusBadRequest, "invalid_request", "redirect_uri is required"), nil
		}
	}
	if !client.HasRedirectURI(redirectURI) {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_request", "redirect_uri does not match registered URIs"), nil
	}

	if strings.TrimSpace(req.ResponseType) != "code" {
		return nil, nil, newOAuthErr(http.StatusFound, "unsupported_response_type", "only response_type=code is supported")
	}
	if !client.SupportsGrantType("authorization_code") {
		return nil, nil, newOAuthErr(http.StatusFound, "unauthorized_client", "client is not authorized for authorization_code")
	}

	grantedScope, ok := client.ValidateScopes(req.Scope)
	if !ok {
		return nil, nil, newOAuthErr(http.StatusFound, "invalid_scope", "requested scope is invalid or exceeds allowed scopes")
	}

	method := strings.TrimSpace(req.CodeChallengeMethod)
	challenge := strings.TrimSpace(req.CodeChallenge)
	if client.ClientType == model.OAuthClientTypePublic && challenge == "" {
		return nil, nil, newOAuthErr(http.StatusFound, "invalid_request", "PKCE code_challenge is required for public clients")
	}
	if challenge != "" {
		if method == "" {
			method = "plain"
		}
		if method != "S256" && method != "plain" {
			return nil, nil, newOAuthErr(http.StatusFound, "invalid_request", "unsupported code_challenge_method")
		}
	}

	var prompts []string
	if rawPrompt := strings.TrimSpace(req.Prompt); rawPrompt != "" {
		prompts = strings.Fields(rawPrompt)
		for _, p := range prompts {
			switch p {
			case "none", "login", "consent", "select_account":
			default:
				return nil, nil, newOAuthErr(http.StatusFound, "invalid_request", "unsupported prompt value")
			}
		}
		if slices.Contains(prompts, "none") && len(prompts) > 1 {
			return nil, nil, newOAuthErr(http.StatusFound, "invalid_request", "prompt=none cannot be combined with other values")
		}
	}

	var maxAgePtr *int64
	if rawMaxAge := strings.TrimSpace(req.MaxAge); rawMaxAge != "" {
		parsed, err := strconv.ParseInt(rawMaxAge, 10, 64)
		if err != nil || parsed < 0 {
			return nil, nil, newOAuthErr(http.StatusFound, "invalid_request", "invalid max_age")
		}
		maxAgePtr = &parsed
	}

	return &AuthorizeValidated{
		Client:        client,
		RedirectURI:   redirectURI,
		GrantedScope:  grantedScope,
		State:         req.State,
		Nonce:         req.Nonce,
		CodeChallenge: challenge,
		Method:        method,
		Prompts:       prompts,
		MaxAge:        maxAgePtr,
		LoginHint:     strings.TrimSpace(req.LoginHint),
	}, nil, nil
}

// IssueAuthorizationCode 为已登录且已授权的用户签发一次性授权码。
func (s *OAuthServerService) IssueAuthorizationCode(ctx context.Context, userID uint, v *AuthorizeValidated) (string, error) {
	return s.IssueAuthorizationCodeWithMeta(ctx, userID, v, "", "")
}

// IssueAuthorizationCodeWithMeta 签发一次性授权码并持久化用户授权记录。
func (s *OAuthServerService) IssueAuthorizationCodeWithMeta(ctx context.Context, userID uint, v *AuthorizeValidated, ip, ua string) (string, error) {
	return s.IssueAuthorizationCodeWithSession(ctx, userID, v, ip, ua, "", time.Time{})
}

// IssueAuthorizationCodeWithSession 签发一次性授权码，记录 auth_time 并关联 SSO 会话已登录客户端。
func (s *OAuthServerService) IssueAuthorizationCodeWithSession(ctx context.Context, userID uint, v *AuthorizeValidated, ip, ua, sid string, authTime time.Time) (string, error) {
	code, err := randomHexToken(24)
	if err != nil {
		return "", err
	}
	ctx = tenant.WithID(ctx, v.Client.TenantID)
	var grantID uint
	if s.grantSvc != nil {
		grant, gErr := s.grantSvc.RecordAuthorization(ctx, userID, v.Client.ClientID, v.GrantedScope, "authorization_code", ip, ua)
		if gErr != nil {
			return "", gErr
		}
		if grant != nil {
			grantID = grant.ID
		}
	}
	data := &OAuthAuthCodeData{
		Code:                code,
		GrantID:             grantID,
		ClientID:            v.Client.ClientID,
		UserID:              userID,
		RedirectURI:         v.RedirectURI,
		Scope:               v.GrantedScope,
		Nonce:               v.Nonce,
		CodeChallenge:       v.CodeChallenge,
		CodeChallengeMethod: v.Method,
		AuthTime:            authTime,
		ExpiresAt:           time.Now().Add(defaultAuthCodeTTL),
	}
	if err := s.store.SaveAuthCode(ctx, data, defaultAuthCodeTTL); err != nil {
		return "", err
	}
	if sid != "" {
		_ = s.store.TouchSSOSessionClient(ctx, sid, v.Client.ClientID)
	}
	return code, nil
}

// ExchangeToken 实现 RFC 6749 Section 4.1.3 (authorization_code) 与 Section 6 (refresh_token)。
func (s *OAuthServerService) ExchangeToken(ctx context.Context, issuer string, req *TokenRequest) (*TokenResponse, *OAuthError) {
	if strings.TrimSpace(req.ClientID) == "" {
		return nil, newOAuthErr(http.StatusUnauthorized, "invalid_client", "client_id is required")
	}
	client, err := s.clientRepo.WithContext(ctx).FindByClientID(strings.TrimSpace(req.ClientID))
	if err != nil || client.Status != model.OAuthClientStatusEnabled {
		return nil, newOAuthErr(http.StatusUnauthorized, "invalid_client", "invalid client credentials")
	}
	if client.ClientType == model.OAuthClientTypeConfidential {
		if !s.clientSvc.VerifySecret(client, req.ClientSecret) {
			return nil, newOAuthErr(http.StatusUnauthorized, "invalid_client", "invalid client credentials")
		}
	}

	ctx = tenant.WithID(ctx, client.TenantID)
	switch strings.TrimSpace(req.GrantType) {
	case "authorization_code":
		return s.handleAuthCodeGrant(ctx, issuer, client, req)
	case "refresh_token":
		return s.handleRefreshTokenGrant(ctx, issuer, client, req)
	default:
		return nil, newOAuthErr(http.StatusBadRequest, "unsupported_grant_type", "unsupported grant_type")
	}
}

func (s *OAuthServerService) handleAuthCodeGrant(ctx context.Context, issuer string, client *model.OAuthClient, req *TokenRequest) (*TokenResponse, *OAuthError) {
	if !client.SupportsGrantType("authorization_code") {
		return nil, newOAuthErr(http.StatusBadRequest, "unauthorized_client", "client cannot use authorization_code")
	}
	if strings.TrimSpace(req.Code) == "" {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_request", "code is required")
	}
	codeData, err := s.store.ConsumeAuthCode(ctx, strings.TrimSpace(req.Code))
	if err != nil {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
	}
	if codeData.ClientID != client.ClientID {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "code was not issued to this client")
	}
	if codeData.RedirectURI != strings.TrimSpace(req.RedirectURI) {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "redirect_uri mismatch")
	}
	if codeData.CodeChallenge != "" {
		if !verifyPKCE(codeData.CodeChallengeMethod, codeData.CodeChallenge, req.CodeVerifier) {
			return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "PKCE code_verifier verification failed")
		}
	}

	return s.issueTokenPair(ctx, issuer, client, codeData.UserID, codeData.GrantID, codeData.Scope, codeData.Nonce, codeData.AuthTime, "")
}

func (s *OAuthServerService) handleRefreshTokenGrant(ctx context.Context, issuer string, client *model.OAuthClient, req *TokenRequest) (*TokenResponse, *OAuthError) {
	if !client.SupportsGrantType("refresh_token") {
		return nil, newOAuthErr(http.StatusBadRequest, "unauthorized_client", "client cannot use refresh_token")
	}
	rawRT := strings.TrimSpace(req.RefreshToken)
	if rawRT == "" {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_request", "refresh_token is required")
	}
	tokenHash := hashSecretSHA256(rawRT)
	rtData, err := s.store.ConsumeRefreshToken(ctx, tokenHash)
	if err != nil {
		if _, grantID, reused, rErr := s.store.GetUsedRefreshTokenInfo(ctx, tokenHash); rErr == nil && reused {
			if grantID != 0 {
				_ = s.store.RevokeGrantTokens(ctx, grantID)
			}
			return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "refresh_token reuse detected; authorization revoked")
		}
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "refresh_token is invalid or expired")
	}
	if rtData.ClientID != client.ClientID {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "refresh_token does not belong to this client")
	}
	if rtData.GrantID != 0 && s.grantSvc != nil && !s.grantSvc.IsGrantActive(ctx, rtData.GrantID) {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "authorization has been revoked")
	}

	familyID := rtData.FamilyID
	if familyID == "" {
		familyID = uuid.NewString()
	}
	if ttl := time.Until(rtData.ExpiresAt); ttl > 0 {
		_ = s.store.MarkRefreshTokenUsed(ctx, tokenHash, familyID, rtData.GrantID, ttl)
	}

	grantedScope := rtData.Scope
	if strings.TrimSpace(req.Scope) != "" {
		reqScopes := strings.Fields(req.Scope)
		origScopes := strings.Fields(rtData.Scope)
		for _, rs := range reqScopes {
			if !slices.Contains(origScopes, rs) {
				return nil, newOAuthErr(http.StatusBadRequest, "invalid_scope", "requested scope exceeds original grant")
			}
		}
		grantedScope = strings.Join(reqScopes, " ")
	}

	return s.issueTokenPair(ctx, issuer, client, rtData.UserID, rtData.GrantID, grantedScope, "", time.Time{}, familyID)
}

func (s *OAuthServerService) signJWT(client *model.OAuthClient, claims jwtlib.Claims) (string, error) {
	if client.EffectiveSigningAlg() == model.OAuthSigningAlgRS256 && s.jwks != nil {
		return s.jwks.SignRS256(claims)
	}
	return jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims).SignedString([]byte(s.jwtOpt.SigningKey))
}

func (s *OAuthServerService) issueTokenPair(ctx context.Context, issuer string, client *model.OAuthClient, userID, grantID uint, scope, nonce string, authTime time.Time, familyID string) (*TokenResponse, *OAuthError) {
	user, err := s.userRepo.WithContext(ctx).FindById(userID)
	if err != nil || user.Status != 1 {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "user not found or disabled")
	}

	now := time.Now()
	sub := strconv.FormatUint(uint64(user.ID), 10)
	jti := uuid.NewString()
	exp := now.Add(defaultAccessTokenTTL)

	accessClaims := OAuthAccessClaims{
		Scope:    scope,
		ClientID: client.ClientID,
		TokenUse: "access",
		RegisteredClaims: jwtlib.RegisteredClaims{
			Issuer:    issuer,
			Subject:   sub,
			Audience:  jwtlib.ClaimStrings{client.ClientID},
			ExpiresAt: jwtlib.NewNumericDate(exp),
			IssuedAt:  jwtlib.NewNumericDate(now),
			ID:        jti,
		},
	}
	accessToken, err := s.signJWT(client, accessClaims)
	if err != nil {
		return nil, newOAuthErr(http.StatusInternalServerError, "server_error", "failed to sign access_token")
	}

	if grantID != 0 {
		_ = s.store.TrackGrantAccessJTI(ctx, grantID, jti, exp)
		if s.grantSvc != nil {
			s.grantSvc.TouchGrantUsed(ctx, grantID)
		}
	}

	resp := &TokenResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int64(defaultAccessTokenTTL.Seconds()),
		Scope:       scope,
	}

	if client.SupportsGrantType("refresh_token") {
		plainRT, err := randomHexToken(32)
		if err != nil {
			return nil, newOAuthErr(http.StatusInternalServerError, "server_error", "failed to generate refresh_token")
		}
		if familyID == "" {
			familyID = uuid.NewString()
		}
		rtData := &OAuthRefreshTokenData{
			TokenHash: hashSecretSHA256(plainRT),
			FamilyID:  familyID,
			GrantID:   grantID,
			ClientID:  client.ClientID,
			UserID:    user.ID,
			Scope:     scope,
			ExpiresAt: now.Add(defaultRefreshTokenTTL),
		}
		if err := s.store.SaveRefreshToken(ctx, rtData, defaultRefreshTokenTTL); err != nil {
			return nil, newOAuthErr(http.StatusInternalServerError, "server_error", "failed to store refresh_token")
		}
		if grantID != 0 {
			_ = s.store.TrackGrantRefreshToken(ctx, grantID, rtData.TokenHash, defaultRefreshTokenTTL)
		}
		resp.RefreshToken = plainRT
	}

	if slices.Contains(strings.Fields(scope), "openid") {
		idClaims := buildOIDCClaims(user, scope, issuer, client.ClientID, nonce, authTime, now, exp)
		idToken, err := s.signJWT(client, idClaims)
		if err != nil {
			return nil, newOAuthErr(http.StatusInternalServerError, "server_error", "failed to sign id_token")
		}
		resp.IDToken = idToken
	}

	return resp, nil
}

// ParseAccessToken 验证 Bearer AccessToken（支持 RS256 与 HS256）并检查是否已被撤销（RFC 7009）。
func (s *OAuthServerService) ParseAccessToken(ctx context.Context, rawToken string) (*OAuthAccessClaims, error) {
	claims := &OAuthAccessClaims{}
	parsed, err := jwtlib.ParseWithClaims(rawToken, claims, func(token *jwtlib.Token) (any, error) {
		switch token.Method.(type) {
		case *jwtlib.SigningMethodRSA:
			if s.jwks == nil || s.jwks.privKey == nil {
				return nil, errors.New("jwks public key unavailable")
			}
			return &s.jwks.privKey.PublicKey, nil
		case *jwtlib.SigningMethodHMAC:
			return []byte(s.jwtOpt.SigningKey), nil
		default:
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
	})
	if err != nil || !parsed.Valid || claims.TokenUse != "access" {
		return nil, errors.New("invalid access token")
	}
	if claims.ID != "" {
		revoked, err := s.store.IsJTIRevoked(ctx, claims.ID)
		if err != nil || revoked {
			return nil, errors.New("token has been revoked")
		}
	}
	return claims, nil
}

// IntrospectToken 实现 RFC 7662 令牌自省。
func (s *OAuthServerService) IntrospectToken(ctx context.Context, clientID, clientSecret, rawToken, hint string) (*IntrospectResponse, *OAuthError) {
	if strings.TrimSpace(clientID) == "" {
		return nil, newOAuthErr(http.StatusUnauthorized, "invalid_client", "client_id is required")
	}
	client, err := s.clientRepo.WithContext(ctx).FindByClientID(strings.TrimSpace(clientID))
	if err != nil || client.Status != model.OAuthClientStatusEnabled {
		return nil, newOAuthErr(http.StatusUnauthorized, "invalid_client", "invalid client credentials")
	}
	if client.ClientType == model.OAuthClientTypeConfidential && !s.clientSvc.VerifySecret(client, clientSecret) {
		return nil, newOAuthErr(http.StatusUnauthorized, "invalid_client", "invalid client credentials")
	}

	ctx = tenant.WithID(ctx, client.TenantID)
	token := strings.TrimSpace(rawToken)
	if token == "" {
		return &IntrospectResponse{Active: false}, nil
	}

	if hint == "" || hint == "access_token" {
		if claims, err := s.ParseAccessToken(ctx, token); err == nil && claims.ClientID == client.ClientID {
			resp := &IntrospectResponse{
				Active:    true,
				Scope:     claims.Scope,
				ClientID:  claims.ClientID,
				TokenType: "Bearer",
				Sub:       claims.Subject,
				Iss:       claims.Issuer,
				JTI:       claims.ID,
			}
			if len(claims.Audience) > 0 {
				resp.Aud = claims.Audience[0]
			}
			if claims.ExpiresAt != nil {
				resp.Exp = claims.ExpiresAt.Unix()
			}
			if claims.IssuedAt != nil {
				resp.Iat = claims.IssuedAt.Unix()
			}
			return resp, nil
		}
	}

	if hint == "" || hint == "refresh_token" {
		if rtData, err := s.store.GetRefreshToken(ctx, hashSecretSHA256(token)); err == nil && rtData != nil && rtData.ClientID == client.ClientID {
			if rtData.GrantID == 0 || s.grantSvc == nil || s.grantSvc.IsGrantActive(ctx, rtData.GrantID) {
				return &IntrospectResponse{
					Active:    true,
					Scope:     rtData.Scope,
					ClientID:  rtData.ClientID,
					TokenType: "refresh_token",
					Sub:       strconv.FormatUint(uint64(rtData.UserID), 10),
					Exp:       rtData.ExpiresAt.Unix(),
				}, nil
			}
		}
	}

	return &IntrospectResponse{Active: false}, nil
}

// UserInfo 按 OIDC Core 1.0 Section 5.3 根据 scope 返回标准用户信息 Claims。
func (s *OAuthServerService) UserInfo(ctx context.Context, claims *OAuthAccessClaims) (map[string]any, error) {
	uid, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil {
		return nil, errors.New("invalid subject")
	}
	client, err := s.clientRepo.WithContext(ctx).FindByClientID(claims.ClientID)
	if err != nil {
		return nil, err
	}
	ctx = tenant.WithID(ctx, client.TenantID)
	user, err := s.userRepo.WithContext(ctx).FindById(uint(uid))
	if err != nil {
		return nil, err
	}
	scopes := strings.Fields(claims.Scope)
	res := map[string]any{
		"sub": strconv.FormatUint(uint64(user.ID), 10),
	}
	if slices.Contains(scopes, "profile") {
		res["preferred_username"] = user.Username
		res["name"] = user.Nickname
		if user.Nickname == "" {
			res["name"] = user.Username
		}
		res["picture"] = user.Avatar
	}
	if slices.Contains(scopes, "email") && user.Email != "" {
		res["email"] = user.Email
		res["email_verified"] = user.VerifiedAt != nil
	}
	if slices.Contains(scopes, "phone") && user.Phone != "" {
		res["phone_number"] = user.Phone
	}
	return res, nil
}

// RevokeToken 实现 RFC 7009 令牌撤销。
func (s *OAuthServerService) RevokeToken(ctx context.Context, clientID, clientSecret, rawToken, hint string) *OAuthError {
	if strings.TrimSpace(clientID) == "" {
		return newOAuthErr(http.StatusUnauthorized, "invalid_client", "client_id is required")
	}
	client, err := s.clientRepo.WithContext(ctx).FindByClientID(strings.TrimSpace(clientID))
	if err != nil || client.Status != model.OAuthClientStatusEnabled {
		return newOAuthErr(http.StatusUnauthorized, "invalid_client", "invalid client credentials")
	}
	if client.ClientType == model.OAuthClientTypeConfidential && !s.clientSvc.VerifySecret(client, clientSecret) {
		return newOAuthErr(http.StatusUnauthorized, "invalid_client", "invalid client credentials")
	}
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}

	if hint == "" || hint == "refresh_token" {
		hash := hashSecretSHA256(strings.TrimSpace(rawToken))
		if rt, err := s.store.GetRefreshToken(ctx, hash); err == nil && rt != nil && rt.ClientID == client.ClientID {
			_ = s.store.DeleteRefreshToken(ctx, hash)
		}
	}
	if hint == "" || hint == "access_token" {
		if claims, err := s.ParseAccessToken(ctx, strings.TrimSpace(rawToken)); err == nil && claims.ClientID == client.ClientID && claims.ID != "" && claims.ExpiresAt != nil {
			_ = s.store.RevokeJTI(ctx, claims.ID, time.Until(claims.ExpiresAt.Time))
		}
	}
	return nil
}

// CreateSSOSession 在统一认证中心创建全局 SSO 会话。
func (s *OAuthServerService) CreateSSOSession(ctx context.Context, userID uint, ip, ua string) (string, error) {
	return s.CreateSSOSessionWithTTL(ctx, userID, ip, ua, defaultSSOSessionTTL)
}

// CreateSSOSessionWithTTL 创建指定有效期的全局 SSO 会话。
func (s *OAuthServerService) CreateSSOSessionWithTTL(ctx context.Context, userID uint, ip, ua string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = defaultSSOSessionTTL
	}
	sid, err := randomHexToken(32)
	if err != nil {
		return "", err
	}
	now := time.Now()
	tid, _ := tenant.ID(ctx)
	err = s.store.SaveSSOSession(ctx, &SSOSessionData{
		TenantID:  tid,
		SessionID: sid,
		UserID:    userID,
		IP:        ip,
		UserAgent: ua,
		AuthTime:  now,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}, ttl)
	if err != nil {
		return "", err
	}
	return sid, nil
}

func (s *OAuthServerService) GetSSOSession(ctx context.Context, sid string) (*SSOSessionData, error) {
	if strings.TrimSpace(sid) == "" {
		return nil, ErrOAuthNotFound
	}
	return s.store.GetSSOSession(ctx, strings.TrimSpace(sid))
}

func (s *OAuthServerService) DeleteSSOSession(ctx context.Context, sid string) error {
	if strings.TrimSpace(sid) == "" {
		return nil
	}
	return s.store.DeleteSSOSession(ctx, strings.TrimSpace(sid))
}

// LogoutSSOSession 清理全局 SSO 会话并向已登录子应用推送 Back-Channel Logout 通知。
func (s *OAuthServerService) LogoutSSOSession(ctx context.Context, issuer, sid string) error {
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return nil
	}
	sess, err := s.store.GetSSOSession(ctx, sid)
	_ = s.store.DeleteSSOSession(ctx, sid)
	if err == nil && sess != nil && len(sess.AuthorizedClients) > 0 {
		s.dispatchBackchannelLogout(issuer, sess.UserID, sid, sess.AuthorizedClients)
	}
	return nil
}

// ValidatePostLogoutRedirect 校验 RP-Initiated Logout 的 post_logout_redirect_uri 白名单。
func (s *OAuthServerService) ValidatePostLogoutRedirect(ctx context.Context, clientIDHint, idTokenHint, postLogoutURI string) (string, bool) {
	targetURI := strings.TrimSpace(postLogoutURI)
	if targetURI == "" {
		return "", false
	}
	clientID := strings.TrimSpace(clientIDHint)
	if clientID == "" && strings.TrimSpace(idTokenHint) != "" {
		if claims, err := s.parseIDTokenHint(idTokenHint); err == nil && len(claims.Audience) > 0 {
			clientID = claims.Audience[0]
		}
	}
	if clientID == "" {
		return "", false
	}
	client, err := s.clientRepo.WithContext(ctx).FindByClientID(clientID)
	if err != nil || client == nil || client.Status != model.OAuthClientStatusEnabled {
		return "", false
	}
	if !client.HasPostLogoutRedirectURI(targetURI) {
		return "", false
	}
	return targetURI, true
}

func (s *OAuthServerService) parseIDTokenHint(rawToken string) (*OIDCIdentityClaims, error) {
	claims := &OIDCIdentityClaims{}
	parser := jwtlib.NewParser(jwtlib.WithoutClaimsValidation())
	parsed, err := parser.ParseWithClaims(strings.TrimSpace(rawToken), claims, func(token *jwtlib.Token) (any, error) {
		switch token.Method.(type) {
		case *jwtlib.SigningMethodRSA:
			if s.jwks == nil || s.jwks.privKey == nil {
				return nil, errors.New("jwks public key unavailable")
			}
			return &s.jwks.privKey.PublicKey, nil
		case *jwtlib.SigningMethodHMAC:
			return []byte(s.jwtOpt.SigningKey), nil
		default:
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
	})
	if err != nil || !parsed.Valid {
		return nil, errors.New("invalid id_token_hint")
	}
	return claims, nil
}

func (s *OAuthServerService) dispatchBackchannelLogout(issuer string, userID uint, sid string, clientIDs []string) {
	if s.httpClient == nil || len(clientIDs) == 0 {
		return
	}
	type logoutTarget struct {
		client *model.OAuthClient
		token  string
	}
	var targets []logoutTarget
	now := time.Now()
	sub := strconv.FormatUint(uint64(userID), 10)
	for _, cid := range clientIDs {
		client, err := s.clientRepo.WithContext(context.Background()).FindByClientID(cid)
		if err != nil || client == nil || client.Status != model.OAuthClientStatusEnabled {
			continue
		}
		uri := strings.TrimSpace(client.BackchannelLogoutURI)
		if uri == "" {
			continue
		}
		claims := LogoutTokenClaims{
			SID: sid,
			Events: map[string]any{
				"http://schemas.openid.net/event/backchannel-logout": map[string]any{},
			},
			RegisteredClaims: jwtlib.RegisteredClaims{
				Issuer:   issuer,
				Subject:  sub,
				Audience: jwtlib.ClaimStrings{client.ClientID},
				IssuedAt: jwtlib.NewNumericDate(now),
				ID:       uuid.NewString(),
			},
		}
		logoutToken, err := s.signJWT(client, claims)
		if err != nil {
			continue
		}
		targets = append(targets, logoutTarget{client: client, token: logoutToken})
	}
	if len(targets) == 0 {
		return
	}

	for _, t := range targets {
		form := url.Values{"logout_token": {t.token}}.Encode()
		req, err := http.NewRequest(http.MethodPost, strings.TrimSpace(t.client.BackchannelLogoutURI), strings.NewReader(form))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := s.httpClient.Do(req)
		if err == nil && resp != nil {
			_ = resp.Body.Close()
		}
	}
}

// GetUserByID 根据用户 ID 查询用户信息（用于授权确认页展示与状态校验）。
func (s *OAuthServerService) GetUserByID(ctx context.Context, userID uint) (*model.User, error) {
	if userID == 0 {
		return nil, ErrOAuthNotFound
	}
	return s.userRepo.WithContext(ctx).FindById(userID)
}

func verifyPKCE(method, challenge, verifier string) bool {
	if verifier == "" {
		return false
	}
	switch method {
	case "S256":
		sum := sha256.Sum256([]byte(verifier))
		computed := base64.RawURLEncoding.EncodeToString(sum[:])
		return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
	case "plain", "":
		return subtle.ConstantTimeCompare([]byte(verifier), []byte(challenge)) == 1
	default:
		return false
	}
}

func buildOIDCClaims(user *model.User, scope, issuer, audience, nonce string, authTime, now, exp time.Time) OIDCIdentityClaims {
	scopes := strings.Fields(scope)
	claims := OIDCIdentityClaims{
		Nonce: nonce,
		RegisteredClaims: jwtlib.RegisteredClaims{
			Issuer:    issuer,
			Subject:   strconv.FormatUint(uint64(user.ID), 10),
			Audience:  jwtlib.ClaimStrings{audience},
			ExpiresAt: jwtlib.NewNumericDate(exp),
			IssuedAt:  jwtlib.NewNumericDate(now),
		},
	}
	if !authTime.IsZero() {
		claims.AuthTime = authTime.Unix()
	}
	if slices.Contains(scopes, "profile") {
		claims.PreferredUsername = user.Username
		claims.Name = user.Nickname
		if claims.Name == "" {
			claims.Name = user.Username
		}
		claims.Picture = user.Avatar
	}
	if slices.Contains(scopes, "email") && user.Email != "" {
		claims.Email = user.Email
		verified := user.VerifiedAt != nil
		claims.EmailVerified = &verified
	}
	if slices.Contains(scopes, "phone") && user.Phone != "" {
		claims.PhoneNumber = user.Phone
	}
	return claims
}

// BuildAuthorizeRedirectURL 严格按 RFC 6749 拼接回调参数（保留原有 query 参数并附加 code/state 或 error）。
func BuildAuthorizeRedirectURL(redirectURI, code, state string, oauthErr *OAuthError) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if oauthErr != nil {
		q.Set("error", oauthErr.Code)
		if oauthErr.Description != "" {
			q.Set("error_description", oauthErr.Description)
		}
	} else {
		q.Set("code", code)
	}
	if state != "" {
		q.Set("state", state)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
