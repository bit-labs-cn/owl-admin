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
}

type AuthorizeValidated struct {
	Client        *model.OAuthClient
	RedirectURI   string
	GrantedScope  string
	State         string
	Nonce         string
	CodeChallenge string
	Method        string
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
	jwtlib.RegisteredClaims
}

type OAuthServerService struct {
	clientRepo repository.OAuthClientRepositoryInterface
	clientSvc  *OAuthClientService
	userRepo   repository.UserRepositoryInterface
	store      OAuthStore
	jwtOpt       jwt.JWTOptions
	grantSvc     *OAuthGrantService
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
	return &OAuthServerService{
		clientRepo: clientRepo,
		clientSvc:  clientSvc,
		userRepo:   userRepo,
		store:      store,
		jwtOpt:     opt,
	}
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

	return &AuthorizeValidated{
		Client:        client,
		RedirectURI:   redirectURI,
		GrantedScope:  grantedScope,
		State:         req.State,
		Nonce:         req.Nonce,
		CodeChallenge: challenge,
		Method:        method,
	}, nil, nil
}

// IssueAuthorizationCode 为已登录且已授权的用户签发一次性授权码。
func (s *OAuthServerService) IssueAuthorizationCode(ctx context.Context, userID uint, v *AuthorizeValidated) (string, error) {
	return s.IssueAuthorizationCodeWithMeta(ctx, userID, v, "", "")
}

// IssueAuthorizationCodeWithMeta 签发一次性授权码并持久化用户授权记录。
func (s *OAuthServerService) IssueAuthorizationCodeWithMeta(ctx context.Context, userID uint, v *AuthorizeValidated, ip, ua string) (string, error) {
	code, err := randomHexToken(24)
	if err != nil {
		return "", err
	}
	var grantID uint
	if s.grantSvc != nil {
		if grant, gErr := s.grantSvc.RecordAuthorization(ctx, userID, v.Client.ClientID, v.GrantedScope, "authorization_code", ip, ua); gErr == nil && grant != nil {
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
		ExpiresAt:           time.Now().Add(defaultAuthCodeTTL),
	}
	if err := s.store.SaveAuthCode(ctx, data, defaultAuthCodeTTL); err != nil {
		return "", err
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

	return s.issueTokenPair(ctx, issuer, client, codeData.UserID, codeData.GrantID, codeData.Scope, codeData.Nonce)
}

func (s *OAuthServerService) handleRefreshTokenGrant(ctx context.Context, issuer string, client *model.OAuthClient, req *TokenRequest) (*TokenResponse, *OAuthError) {
	if !client.SupportsGrantType("refresh_token") {
		return nil, newOAuthErr(http.StatusBadRequest, "unauthorized_client", "client cannot use refresh_token")
	}
	rawRT := strings.TrimSpace(req.RefreshToken)
	if rawRT == "" {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_request", "refresh_token is required")
	}
	rtData, err := s.store.ConsumeRefreshToken(ctx, hashSecretSHA256(rawRT))
	if err != nil {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "refresh_token is invalid or expired")
	}
	if rtData.ClientID != client.ClientID {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "refresh_token does not belong to this client")
	}
	if rtData.GrantID != 0 && s.grantSvc != nil && !s.grantSvc.IsGrantActive(ctx, rtData.GrantID) {
		return nil, newOAuthErr(http.StatusBadRequest, "invalid_grant", "authorization has been revoked")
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

	return s.issueTokenPair(ctx, issuer, client, rtData.UserID, rtData.GrantID, grantedScope, "")
}

func (s *OAuthServerService) issueTokenPair(ctx context.Context, issuer string, client *model.OAuthClient, userID, grantID uint, scope, nonce string) (*TokenResponse, *OAuthError) {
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
	accessToken, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, accessClaims).SignedString([]byte(s.jwtOpt.SigningKey))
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
		rtData := &OAuthRefreshTokenData{
			TokenHash: hashSecretSHA256(plainRT),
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
		idClaims := buildOIDCClaims(user, scope, issuer, client.ClientID, nonce, now, exp)
		idToken, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, idClaims).SignedString([]byte(s.jwtOpt.SigningKey))
		if err != nil {
			return nil, newOAuthErr(http.StatusInternalServerError, "server_error", "failed to sign id_token")
		}
		resp.IDToken = idToken
	}

	return resp, nil
}

// ParseAccessToken 验证 Bearer AccessToken 并检查是否已被撤销（RFC 7009）。
func (s *OAuthServerService) ParseAccessToken(ctx context.Context, rawToken string) (*OAuthAccessClaims, error) {
	claims := &OAuthAccessClaims{}
	parsed, err := jwtlib.ParseWithClaims(rawToken, claims, func(token *jwtlib.Token) (any, error) {
		if _, ok := token.Method.(*jwtlib.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.jwtOpt.SigningKey), nil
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

// UserInfo 按 OIDC Core 1.0 Section 5.3 根据 scope 返回标准用户信息 Claims。
func (s *OAuthServerService) UserInfo(ctx context.Context, claims *OAuthAccessClaims) (map[string]any, error) {
	uid, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil {
		return nil, errors.New("invalid subject")
	}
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
		_ = s.store.DeleteRefreshToken(ctx, hashSecretSHA256(strings.TrimSpace(rawToken)))
	}
	if hint == "" || hint == "access_token" {
		if claims, err := s.ParseAccessToken(ctx, strings.TrimSpace(rawToken)); err == nil && claims.ID != "" && claims.ExpiresAt != nil {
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
	err = s.store.SaveSSOSession(ctx, &SSOSessionData{
		SessionID: sid,
		UserID:    userID,
		IP:        ip,
		UserAgent: ua,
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

func buildOIDCClaims(user *model.User, scope, issuer, audience, nonce string, now, exp time.Time) OIDCIdentityClaims {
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
