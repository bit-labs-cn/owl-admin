package v1

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/conf"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type OAuthServerHandle struct {
	oauthSvc *service.OAuthServerService
	loginURL string
}

func NewOAuthServerHandle(oauthSvc *service.OAuthServerService, configure *conf.Configure) *OAuthServerHandle {
	loginURL := strings.TrimSpace(os.Getenv("OWL_SSO_LOGIN_URL"))
	cookieDomain := strings.TrimSpace(os.Getenv("OWL_SSO_COOKIE_DOMAIN"))
	if configure != nil {
		var ssoCfg struct {
			LoginURL     string `json:"login-url"`
			CookieDomain string `json:"cookie-domain"`
		}
		if err := configure.GetConfig("sso", &ssoCfg); err == nil {
			if loginURL == "" {
				loginURL = strings.TrimSpace(ssoCfg.LoginURL)
			}
			if cookieDomain == "" {
				cookieDomain = strings.TrimSpace(ssoCfg.CookieDomain)
			}
		}
	}
	if oauthSvc != nil && cookieDomain != "" {
		oauthSvc.SetCookieDomain(cookieDomain)
	}
	return &OAuthServerHandle{
		oauthSvc: oauthSvc,
		loginURL: loginURL,
	}
}

// Discovery OIDC Discovery 1.0 元数据端点 (/.well-known/openid-configuration)。
func (h *OAuthServerHandle) Discovery(c *gin.Context) {
	issuer := h.oauthSvc.Issuer(requestOrigin(c))
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/api/v1/oauth/authorize",
		"token_endpoint":                        issuer + "/api/v1/oauth/token",
		"userinfo_endpoint":                     issuer + "/api/v1/oauth/userinfo",
		"revocation_endpoint":                   issuer + "/api/v1/oauth/revoke",
		"introspection_endpoint":                issuer + "/api/v1/oauth/introspect",
		"end_session_endpoint":                  issuer + "/api/v1/oauth/logout",
		"jwks_uri":                              issuer + "/.well-known/jwks.json",
		"backchannel_logout_supported":          true,
		"backchannel_logout_session_supported":  true,
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256", "HS256"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256", "plain"},
		"scopes_supported":                      []string{"openid", "profile", "email", "phone", "offline_access"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post", "none"},
		"claims_supported":                      []string{"sub", "auth_time", "preferred_username", "name", "picture", "email", "email_verified", "phone_number"},
	})
}

// JWKS 暴露 OIDC 公钥集 (/.well-known/jwks.json)。
func (h *OAuthServerHandle) JWKS(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.JSON(http.StatusOK, h.oauthSvc.JWKS())
}

// Authorize RFC 6749 Section 4.1.1 授权端点。
func (h *OAuthServerHandle) Authorize(c *gin.Context) {
	req := &service.AuthorizeRequest{
		ResponseType:        c.Query("response_type"),
		ClientID:            c.Query("client_id"),
		RedirectURI:         c.Query("redirect_uri"),
		Scope:               c.Query("scope"),
		State:               c.Query("state"),
		Nonce:               c.Query("nonce"),
		CodeChallenge:       c.Query("code_challenge"),
		CodeChallengeMethod: c.Query("code_challenge_method"),
		Prompt:              c.Query("prompt"),
		MaxAge:              c.Query("max_age"),
		LoginHint:           c.Query("login_hint"),
	}

	validated, directErr, redirectErr := h.oauthSvc.ValidateAuthorize(c.Request.Context(), req)
	if directErr != nil {
		c.JSON(directErr.HTTPStatus, directErr)
		return
	}
	if redirectErr != nil {
		h.redirectWithError(c, validated, req.RedirectURI, req.State, redirectErr)
		return
	}

	hasPrompt := func(target string) bool {
		for _, p := range validated.Prompts {
			if p == target {
				return true
			}
		}
		return false
	}
	promptNone := hasPrompt("none")
	promptLogin := hasPrompt("login")
	promptConsent := hasPrompt("consent")

	redirectToLogin := func() {
		if promptNone {
			h.redirectWithError(c, validated, validated.RedirectURI, validated.State, &service.OAuthError{
				HTTPStatus:  http.StatusFound,
				Code:        "login_required",
				Description: "user authentication is required",
			})
			return
		}
		c.Redirect(http.StatusFound, h.buildLoginRedirectTargetWithHint(c, c.Request.URL.RequestURI(), validated.LoginHint))
	}

	sid, _ := c.Cookie(service.SSOSessionCookieName)
	if promptLogin {
		if sid != "" {
			_ = h.oauthSvc.DeleteSSOSession(c.Request.Context(), sid)
		}
		clearSSOSessionCookie(c, h.oauthSvc)
		redirectToLogin()
		return
	}

	sess, err := h.oauthSvc.GetSSOSession(c.Request.Context(), sid)
	if err != nil {
		redirectToLogin()
		return
	}

	if validated.MaxAge != nil {
		authTime := sess.AuthTime
		if authTime.IsZero() {
			authTime = sess.CreatedAt
		}
		if time.Since(authTime) > time.Duration(*validated.MaxAge)*time.Second {
			redirectToLogin()
			return
		}
	}

	user, err := h.oauthSvc.GetUserByID(c.Request.Context(), sess.UserID)
	if err != nil || user == nil || user.Status != 1 {
		clearSSOSessionCookie(c, h.oauthSvc)
		redirectToLogin()
		return
	}

	canSkipConsent := !promptConsent && (validated.Client.SkipConsent || h.oauthSvc.HasActiveConsent(c.Request.Context(), sess.UserID, validated.Client.ClientID, validated.GrantedScope))
	if canSkipConsent {
		authTime := sess.AuthTime
		if authTime.IsZero() {
			authTime = sess.CreatedAt
		}
		h.issueAndRedirectWithSession(c, sess.UserID, validated, sess.SessionID, authTime)
		return
	}

	if promptNone {
		h.redirectWithError(c, validated, validated.RedirectURI, validated.State, &service.OAuthError{
			HTTPStatus:  http.StatusFound,
			Code:        "consent_required",
			Description: "user consent is required",
		})
		return
	}

	h.renderConsentPage(c, validated, user)
}

// SwitchAccount 注销当前 SSO 会话并跳转到统一认证中心登录页以切换账号。
func (h *OAuthServerHandle) SwitchAccount(c *gin.Context) {
	if sid, err := c.Cookie(service.SSOSessionCookieName); err == nil && sid != "" {
		_ = h.oauthSvc.DeleteSSOSession(c.Request.Context(), sid)
	}
	clearSSOSessionCookie(c, h.oauthSvc)

	next := strings.TrimSpace(c.Query("redirect"))
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		next = ""
	}
	target := h.buildLoginRedirectTarget(c, next)
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	c.Redirect(http.StatusFound, target+sep+"switch=1")
}

// SyncSSOSession 根据已认证的 Bearer Token 同步写入全局 owl_sso_sid 会话 Cookie。
func (h *OAuthServerHandle) SyncSSOSession(c *gin.Context) {
	value, exists := c.Get("user")
	current, ok := value.(*model.User)
	if !exists || !ok || current == nil || current.ID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "msg": "unauthorized"})
		return
	}
	sid, err := h.oauthSvc.CreateSSOSessionWithTTL(c.Request.Context(), current.ID, c.ClientIP(), c.GetHeader("User-Agent"), 24*time.Hour)
	if err != nil {
		router.Fail(c, err)
		return
	}
	setSSOSessionCookie(c, h.oauthSvc, sid, 0)
	router.Success(c, nil)
}

// AuthorizeConfirm 处理用户授权确认提交。
func (h *OAuthServerHandle) AuthorizeConfirm(c *gin.Context) {
	req := &service.AuthorizeRequest{
		ResponseType:        c.PostForm("response_type"),
		ClientID:            c.PostForm("client_id"),
		RedirectURI:         c.PostForm("redirect_uri"),
		Scope:               c.PostForm("scope"),
		State:               c.PostForm("state"),
		Nonce:               c.PostForm("nonce"),
		CodeChallenge:       c.PostForm("code_challenge"),
		CodeChallengeMethod: c.PostForm("code_challenge_method"),
	}

	validated, directErr, redirectErr := h.oauthSvc.ValidateAuthorize(c.Request.Context(), req)
	if directErr != nil {
		c.JSON(directErr.HTTPStatus, directErr)
		return
	}
	if redirectErr != nil {
		h.redirectWithError(c, validated, req.RedirectURI, req.State, redirectErr)
		return
	}

	sid, _ := c.Cookie(service.SSOSessionCookieName)
	sess, err := h.oauthSvc.GetSSOSession(c.Request.Context(), sid)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "access_denied", "error_description": "user session expired"})
		return
	}

	if c.PostForm("decision") != "allow" {
		h.redirectWithError(c, validated, validated.RedirectURI, validated.State, &service.OAuthError{
			HTTPStatus:  http.StatusFound,
			Code:        "access_denied",
			Description: "the resource owner denied the request",
		})
		return
	}

	authTime := sess.AuthTime
	if authTime.IsZero() {
		authTime = sess.CreatedAt
	}
	h.issueAndRedirectWithSession(c, sess.UserID, validated, sess.SessionID, authTime)
}

// Token RFC 6749 Section 4.1.3 & Section 6 令牌端点（严格返回标准 RFC JSON）。
func (h *OAuthServerHandle) Token(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")

	clientID, clientSecret := extractClientCredentials(c)
	req := &service.TokenRequest{
		GrantType:    c.PostForm("grant_type"),
		Code:         c.PostForm("code"),
		RedirectURI:  c.PostForm("redirect_uri"),
		RefreshToken: c.PostForm("refresh_token"),
		ClientID:     clientID,
		ClientSecret: clientSecret,
		CodeVerifier: c.PostForm("code_verifier"),
		Scope:        c.PostForm("scope"),
	}

	resp, oauthErr := h.oauthSvc.ExchangeToken(c.Request.Context(), h.oauthSvc.Issuer(requestOrigin(c)), req)
	if oauthErr != nil {
		if oauthErr.HTTPStatus == http.StatusUnauthorized {
			c.Header("WWW-Authenticate", `Basic realm="oauth2"`)
		}
		c.JSON(oauthErr.HTTPStatus, oauthErr)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// UserInfo OIDC Core 1.0 Section 5.3 用户信息端点。
func (h *OAuthServerHandle) UserInfo(c *gin.Context) {
	token, ok := extractBearerToken(c)
	if !ok {
		c.Header("WWW-Authenticate", `Bearer realm="oauth2", error="invalid_token"`)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_token", "error_description": "missing bearer token"})
		return
	}
	claims, err := h.oauthSvc.ParseAccessToken(c.Request.Context(), token)
	if err != nil {
		c.Header("WWW-Authenticate", `Bearer realm="oauth2", error="invalid_token"`)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_token", "error_description": err.Error()})
		return
	}
	info, err := h.oauthSvc.UserInfo(c.Request.Context(), claims)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "server_error", "error_description": "failed to load userinfo"})
		return
	}
	c.JSON(http.StatusOK, info)
}

// Revoke RFC 7009 标准令牌撤销端点。
func (h *OAuthServerHandle) Revoke(c *gin.Context) {
	clientID, clientSecret := extractClientCredentials(c)
	if oauthErr := h.oauthSvc.RevokeToken(
		c.Request.Context(),
		clientID,
		clientSecret,
		c.PostForm("token"),
		c.PostForm("token_type_hint"),
	); oauthErr != nil {
		c.JSON(oauthErr.HTTPStatus, oauthErr)
		return
	}
	c.Status(http.StatusOK)
}

// Introspect RFC 7662 令牌自省端点。
func (h *OAuthServerHandle) Introspect(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")

	clientID, clientSecret := extractClientCredentials(c)
	resp, oauthErr := h.oauthSvc.IntrospectToken(
		c.Request.Context(),
		clientID,
		clientSecret,
		c.PostForm("token"),
		c.PostForm("token_type_hint"),
	)
	if oauthErr != nil {
		if oauthErr.HTTPStatus == http.StatusUnauthorized {
			c.Header("WWW-Authenticate", `Basic realm="oauth2"`)
		}
		c.JSON(oauthErr.HTTPStatus, oauthErr)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Logout OIDC RP-Initiated Logout 1.0 单点登出端点。
func (h *OAuthServerHandle) Logout(c *gin.Context) {
	param := func(name string) string {
		if v := strings.TrimSpace(c.Query(name)); v != "" {
			return v
		}
		return strings.TrimSpace(c.PostForm(name))
	}

	idTokenHint := param("id_token_hint")
	clientIDHint := param("client_id")
	postLogoutURI := param("post_logout_redirect_uri")
	state := param("state")

	if sid, err := c.Cookie(service.SSOSessionCookieName); err == nil && sid != "" {
		_ = h.oauthSvc.LogoutSSOSession(c.Request.Context(), h.oauthSvc.Issuer(requestOrigin(c)), sid)
	}
	clearSSOSessionCookie(c, h.oauthSvc)

	if target, ok := h.oauthSvc.ValidatePostLogoutRedirect(c.Request.Context(), clientIDHint, idTokenHint, postLogoutURI); ok {
		if state != "" {
			if u, err := url.Parse(target); err == nil {
				q := u.Query()
				q.Set("state", state)
				u.RawQuery = q.Encode()
				target = u.String()
			}
		}
		c.Redirect(http.StatusFound, target)
		return
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>已安全退出</title><style>body{font-family:system-ui,-apple-system,sans-serif;background:#f8fafc;color:#0f172a;display:flex;justify-content:center;align-items:center;min-height:100vh;margin:0}.box{background:#fff;padding:32px 36px;border-radius:16px;box-shadow:0 10px 30px rgba(15,23,42,.08);text-align:center;max-width:400px}h1{font-size:18px;margin:0 0 8px}p{font-size:14px;color:#64748b;margin:0}</style></head><body><div class="box"><h1>已安全退出统一身份认证</h1><p>您的 SSO 全局会话已清理，可安全关闭此页面。</p></div></body></html>`)
}

func (h *OAuthServerHandle) issueAndRedirect(c *gin.Context, userID uint, v *service.AuthorizeValidated) {
	h.issueAndRedirectWithSession(c, userID, v, "", time.Time{})
}

func (h *OAuthServerHandle) issueAndRedirectWithSession(c *gin.Context, userID uint, v *service.AuthorizeValidated, sid string, authTime time.Time) {
	code, err := h.oauthSvc.IssueAuthorizationCodeWithSession(c.Request.Context(), userID, v, c.ClientIP(), c.GetHeader("User-Agent"), sid, authTime)
	if err != nil {
		h.redirectWithError(c, v, v.RedirectURI, v.State, &service.OAuthError{
			HTTPStatus:  http.StatusFound,
			Code:        "server_error",
			Description: "failed to issue authorization code",
		})
		return
	}
	target, err := service.BuildAuthorizeRedirectURL(v.RedirectURI, code, v.State, nil)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "error_description": "invalid redirect_uri"})
		return
	}
	c.Redirect(http.StatusFound, target)
}

func (h *OAuthServerHandle) redirectWithError(c *gin.Context, v *service.AuthorizeValidated, rawRedirectURI, state string, oauthErr *service.OAuthError) {
	uri := rawRedirectURI
	if v != nil && v.RedirectURI != "" {
		uri = v.RedirectURI
	}
	target, err := service.BuildAuthorizeRedirectURL(uri, "", state, oauthErr)
	if err != nil {
		c.JSON(http.StatusBadRequest, oauthErr)
		return
	}
	c.Redirect(http.StatusFound, target)
}

func (h *OAuthServerHandle) resolveLoginURL(c *gin.Context) string {
	if h.loginURL != "" {
		return h.loginURL
	}
	if gin.Mode() == gin.DebugMode && c != nil && c.Request != nil && c.Request.Host != "" {
		host := c.Request.Host
		if hostname, port, err := net.SplitHostPort(host); err == nil && hostname != "" && port != "" && port != "3001" {
			scheme := "http"
			if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
				scheme = "https"
			}
			return scheme + "://" + net.JoinHostPort(hostname, "3001") + "/login"
		}
	}
	return "/login"
}

func (h *OAuthServerHandle) buildLoginRedirectTarget(c *gin.Context, nextURI string) string {
	return h.buildLoginRedirectTargetWithHint(c, nextURI, "")
}

func (h *OAuthServerHandle) buildLoginRedirectTargetWithHint(c *gin.Context, nextURI, loginHint string) string {
	loginBase := h.resolveLoginURL(c)
	sep := "?"
	if strings.Contains(loginBase, "?") {
		sep = "&"
	}
	target := loginBase
	if nextURI != "" {
		if (strings.HasPrefix(loginBase, "http://") || strings.HasPrefix(loginBase, "https://")) && strings.HasPrefix(nextURI, "/") {
			nextURI = requestOrigin(c) + nextURI
		}
		target += sep + "redirect=" + url.QueryEscape(nextURI)
		sep = "&"
	}
	if strings.TrimSpace(loginHint) != "" {
		target += sep + "login_hint=" + url.QueryEscape(strings.TrimSpace(loginHint))
	}
	return target
}

func setSSOSessionCookie(c *gin.Context, oauthSvc *service.OAuthServerService, sid string, maxAge int) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	domain := ""
	if oauthSvc != nil {
		domain = oauthSvc.CookieDomain()
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(service.SSOSessionCookieName, sid, maxAge, "/", domain, secure, true)
}

func clearSSOSessionCookie(c *gin.Context, oauthSvc *service.OAuthServerService) {
	setSSOSessionCookie(c, oauthSvc, "", -1)
}

func scopeDescription(scope string) (string, string) {
	switch scope {
	case "openid":
		return "基本身份标识", "验证您的唯一账号身份 (openid)"
	case "profile":
		return "个人资料", "获取您的用户名、昵称与头像"
	case "email":
		return "电子邮箱", "获取您的邮箱地址及验证状态"
	case "phone":
		return "手机号码", "获取您绑定的手机号码"
	case "offline_access":
		return "保持登录", "允许应用在您离线时刷新访问令牌"
	default:
		return scope, "访问 " + scope + " 相关权限"
	}
}

func renderAvatarHTML(user *model.User, displayName string) string {
	initial := "U"
	if r, _ := utf8.DecodeRuneInString(strings.TrimSpace(displayName)); r != utf8.RuneError && r != 0 {
		initial = strings.ToUpper(string(r))
	}
	fallback := fmt.Sprintf(`<div class="avatar-fallback">%s</div>`, html.EscapeString(initial))
	if user.Avatar != "" {
		return fmt.Sprintf(`<div class="avatar-wrap"><img class="avatar-img" src="%s" alt="%s" onerror="this.style.display='none';this.nextElementSibling.style.display='flex'"/><div class="avatar-fallback" style="display:none">%s</div></div>`,
			html.EscapeString(user.Avatar),
			html.EscapeString(displayName),
			html.EscapeString(initial),
		)
	}
	return fmt.Sprintf(`<div class="avatar-wrap">%s</div>`, fallback)
}

func renderAppLogoHTML(client *model.OAuthClient) string {
	initial := "A"
	if r, _ := utf8.DecodeRuneInString(strings.TrimSpace(client.Name)); r != utf8.RuneError && r != 0 {
		initial = strings.ToUpper(string(r))
	}
	if client.Logo != "" {
		return fmt.Sprintf(`<img class="app-logo" src="%s" alt="%s" onerror="this.style.display='none';this.nextElementSibling.style.display='flex'"/><div class="app-logo-fallback" style="display:none">%s</div>`,
			html.EscapeString(client.Logo),
			html.EscapeString(client.Name),
			html.EscapeString(initial),
		)
	}
	return fmt.Sprintf(`<div class="app-logo-fallback">%s</div>`, html.EscapeString(initial))
}

func scopeIconSVG(scope string) string {
	switch scope {
	case "openid":
		return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 12 2 2 4-4"/></svg>`
	case "profile":
		return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="8" r="4"/><path d="M20 21a8 8 0 0 0-16 0"/></svg>`
	case "email":
		return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="16" x="2" y="4" rx="2"/><path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7"/></svg>`
	case "phone":
		return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="20" x="5" y="2" rx="2" ry="2"/><path d="M12 18h.01"/></svg>`
	case "offline_access":
		return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`
	default:
		return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m9 12 2 2 4-4"/></svg>`
	}
}

func (h *OAuthServerHandle) renderConsentPage(c *gin.Context, v *service.AuthorizeValidated, user *model.User) {
	c.Header("Content-Type", "text/html; charset=utf-8")

	displayName := strings.TrimSpace(user.Nickname)
	if displayName == "" {
		displayName = user.Username
	}
	var contactParts []string
	if user.Username != "" && !strings.EqualFold(user.Username, user.Email) {
		contactParts = append(contactParts, "@"+user.Username)
	}
	if user.Email != "" {
		contactParts = append(contactParts, user.Email)
	} else if user.Phone != "" {
		contactParts = append(contactParts, user.Phone)
	}
	if len(contactParts) == 0 && user.Username != "" {
		contactParts = append(contactParts, "@"+user.Username)
	}
	userSubline := strings.Join(contactParts, " · ")

	var scopeItems strings.Builder
	for _, sc := range strings.Fields(v.GrantedScope) {
		title, desc := scopeDescription(sc)
		scopeItems.WriteString(fmt.Sprintf(
			`<li class="scope-item"><div class="scope-icon">%s</div><div class="scope-body"><div class="scope-top"><span class="scope-title">%s</span><code class="scope-code">%s</code></div><div class="scope-desc">%s</div></div><span class="scope-check" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg></span></li>`,
			scopeIconSVG(sc),
			html.EscapeString(title),
			html.EscapeString(sc),
			html.EscapeString(desc),
		))
	}

	redirectHost := v.RedirectURI
	if parsed, err := url.Parse(v.RedirectURI); err == nil && parsed.Host != "" {
		redirectHost = parsed.Host
	}
	switchURL := "/api/v1/oauth/switch-account?redirect=" + url.QueryEscape(c.Request.URL.RequestURI())

	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>授权确认 · 比特实验室统一身份认证</title>
<style>
:root{--bg:#f4f8ff;--card:rgba(255,255,255,.92);--border:rgba(203,213,225,.7);--text:#0f172a;--muted:#64748b;--brand:#0ea5e9;--brand-deep:#2563eb;--soft:#f0f7ff}
*{box-sizing:border-box}
body{font-family:system-ui,-apple-system,"PingFang SC","Microsoft YaHei","Segoe UI",Roboto,sans-serif;background:radial-gradient(circle at 15%% 15%%,rgba(56,189,248,.18),transparent 42%%),radial-gradient(circle at 85%% 80%%,rgba(37,99,235,.14),transparent 45%%),linear-gradient(160deg,#f8fbff 0%%,#eef6ff 100%%);color:var(--text);display:flex;justify-content:center;align-items:center;min-height:100vh;margin:0;padding:24px;position:relative;overflow-x:hidden}
body::before{content:"";position:fixed;inset:0;background-image:linear-gradient(to right,rgba(14,165,233,.04) 1px,transparent 1px),linear-gradient(to bottom,rgba(14,165,233,.04) 1px,transparent 1px);background-size:36px 36px;pointer-events:none}
.wrap{width:100%%;max-width:480px;position:relative;z-index:1;animation:rise .35s cubic-bezier(.16,1,.3,1)}
@keyframes rise{from{opacity:0;transform:translateY(12px) scale(.985)}to{opacity:1;transform:none}}
.brand{text-align:center;margin-bottom:18px}
.badge{display:inline-flex;align-items:center;gap:8px;padding:7px 14px;border-radius:999px;background:rgba(255,255,255,.85);backdrop-filter:blur(8px);border:1px solid rgba(14,165,233,.22);color:#0369a1;font-size:12.5px;font-weight:600;box-shadow:0 4px 12px rgba(14,165,233,.08)}
.dot{width:8px;height:8px;border-radius:50%%;background:linear-gradient(135deg,#0ea5e9,#2563eb);box-shadow:0 0 0 3px rgba(14,165,233,.18)}
.card{background:var(--card);backdrop-filter:blur(16px);padding:30px;border-radius:24px;border:1px solid rgba(255,255,255,.95);box-shadow:0 24px 60px -12px rgba(14,165,233,.15),0 4px 18px rgba(15,23,42,.05)}
.bridge{display:flex;align-items:center;justify-content:center;gap:14px;margin-bottom:18px}
.sso-node,.app-logo,.app-logo-fallback{width:52px;height:52px;border-radius:16px;flex-shrink:0}
.sso-node{background:linear-gradient(135deg,#0ea5e9,#2563eb);color:#fff;display:flex;align-items:center;justify-content:center;box-shadow:0 10px 22px rgba(14,165,233,.28)}
.sso-node svg{width:26px;height:26px}
.bridge-line{display:flex;align-items:center;gap:6px;color:#0ea5e9}
.bridge-dot{width:5px;height:5px;border-radius:50%%;background:#93c5fd;animation:pulse 1.6s infinite}
.bridge-dot:nth-child(2){animation-delay:.25s;background:#38bdf8}
.bridge-dot:nth-child(3){animation-delay:.5s;background:#0ea5e9}
@keyframes pulse{0%%,100%%{opacity:.35;transform:scale(.85)}50%%{opacity:1;transform:scale(1.15)}}
.app-logo{object-fit:cover;border:1px solid #e2e8f0;background:#fff}
.app-logo-fallback{background:linear-gradient(135deg,#0f172a,#334155);color:#fff;display:flex;align-items:center;justify-content:center;font-weight:700;font-size:20px;box-shadow:0 10px 22px rgba(15,23,42,.16)}
.head-text{text-align:center;margin-bottom:22px}
.app-title{font-size:20px;font-weight:750;margin:0;color:var(--text);letter-spacing:-.02em}
.app-sub{font-size:13.5px;color:var(--muted);margin:6px 0 0}
.user-box{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:12px 14px;border-radius:16px;background:linear-gradient(135deg,#f8fbff,#f1f7ff);border:1px solid #dbeafe;margin-bottom:20px}
.user-left{display:flex;align-items:center;gap:12px;min-width:0}
.avatar-wrap{width:42px;height:42px;flex-shrink:0}
.avatar-img,.avatar-fallback{width:42px;height:42px;border-radius:50%%;object-fit:cover}
.avatar-img{border:2px solid #fff;box-shadow:0 2px 8px rgba(14,165,233,.2)}
.avatar-fallback{background:linear-gradient(135deg,#0ea5e9,#2563eb);color:#fff;display:flex;align-items:center;justify-content:center;font-weight:700;font-size:16px;box-shadow:0 4px 10px rgba(14,165,233,.25)}
.user-meta{min-width:0}
.user-name{font-size:14.5px;font-weight:650;color:var(--text);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.user-sub{font-size:12px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;margin-top:2px}
.switch-link{display:inline-flex;align-items:center;gap:5px;font-size:12px;font-weight:600;color:#0284c7;text-decoration:none;white-space:nowrap;padding:7px 12px;border-radius:10px;background:#fff;border:1px solid #bae6fd;transition:all .15s}
.switch-link:hover{background:#e0f2fe;border-color:#7dd3fc;transform:translateY(-1px)}
.switch-link svg{width:13px;height:13px}
.scope-label{font-size:12px;font-weight:600;color:#64748b;text-transform:uppercase;letter-spacing:.04em;margin-bottom:10px}
.scope-list{list-style:none;padding:0;margin:0 0 24px;display:flex;flex-direction:column;gap:8px}
.scope-item{display:flex;align-items:center;gap:12px;padding:11px 13px;border-radius:14px;background:#f8fafc;border:1px solid #eef2f6;transition:all .15s}
.scope-item:hover{background:#f0f7ff;border-color:#dbeafe}
.scope-icon{width:34px;height:34px;border-radius:10px;background:#fff;border:1px solid #e2e8f0;color:#0ea5e9;display:flex;align-items:center;justify-content:center;flex-shrink:0}
.scope-icon svg{width:17px;height:17px}
.scope-body{flex:1;min-width:0}
.scope-top{display:flex;align-items:center;gap:6px}
.scope-title{font-size:13.5px;font-weight:650;color:#1e293b}
.scope-code{font-size:11px;font-weight:500;color:#64748b;background:#e2e8f0;padding:1px 6px;border-radius:5px}
.scope-desc{font-size:12px;color:var(--muted);margin-top:2px}
.scope-check{width:20px;height:20px;border-radius:50%%;background:#dcfce7;color:#16a34a;display:inline-flex;align-items:center;justify-content:center;flex-shrink:0}
.scope-check svg{width:12px;height:12px}
.actions{display:flex;gap:12px}
.btn{flex:1;height:44px;padding:0 18px;border:none;border-radius:12px;cursor:pointer;font-size:14.5px;font-weight:650;display:inline-flex;align-items:center;justify-content:center;gap:8px;transition:all .18s}
.allow{background:linear-gradient(135deg,#0ea5e9 0%%,#2563eb 100%%);color:#fff;box-shadow:0 8px 20px -4px rgba(37,99,235,.38)}
.allow:hover{transform:translateY(-1px);box-shadow:0 12px 24px -4px rgba(37,99,235,.48)}
.allow:active{transform:translateY(0)}
.deny{background:#fff;color:#475569;border:1px solid #e2e8f0}
.deny:hover{background:#f8fafc;color:#0f172a;border-color:#cbd5e1}
.btn:disabled{opacity:.7;cursor:not-allowed;transform:none}
.foot{margin-top:18px;text-align:center;font-size:12px;color:#64748b;display:flex;align-items:center;justify-content:center;gap:6px}
.foot svg{width:13px;height:13px;color:#0ea5e9}
</style></head>
<body><div class="wrap">
<div class="brand"><span class="badge"><span class="dot"></span>比特实验室 · 统一身份认证 (SSO)</span></div>
<div class="card">
<div class="bridge">
  <div class="sso-node" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg></div>
  <div class="bridge-line" aria-hidden="true"><span class="bridge-dot"></span><span class="bridge-dot"></span><span class="bridge-dot"></span></div>
  %s
</div>
<div class="head-text">
  <h2 class="app-title">授权给 %s</h2>
  <p class="app-sub">应用请求访问您账号的以下信息与权限</p>
</div>
<div class="user-box">
  <div class="user-left">%s<div class="user-meta"><div class="user-name">%s</div><div class="user-sub">%s</div></div></div>
  <a class="switch-link" href="%s"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/></svg>切换账号</a>
</div>
<div class="scope-label">授权权限清单</div>
<ul class="scope-list">%s</ul>
<form id="consentForm" method="post" action="/api/v1/oauth/authorize">
<input type="hidden" name="response_type" value="code"/>
<input type="hidden" name="client_id" value="%s"/>
<input type="hidden" name="redirect_uri" value="%s"/>
<input type="hidden" name="scope" value="%s"/>
<input type="hidden" name="state" value="%s"/>
<input type="hidden" name="nonce" value="%s"/>
<input type="hidden" name="code_challenge" value="%s"/>
<input type="hidden" name="code_challenge_method" value="%s"/>
<input type="hidden" id="decisionInput" name="decision" value=""/>
<div class="actions">
<button class="btn deny" type="button" onclick="submitConsent('deny', this)">拒绝</button>
<button class="btn allow" type="button" onclick="submitConsent('allow', this)">同意授权并继续</button>
</div>
</form></div>
<p class="foot"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>安全连接 · 授权后将跳转回 %s</p>
</div>
<script>
function submitConsent(val, btn){
  var form = document.getElementById('consentForm');
  document.getElementById('decisionInput').value = val;
  var btns = form.querySelectorAll('button');
  for (var i = 0; i < btns.length; i++) btns[i].disabled = true;
  if (val === 'allow') btn.textContent = '正在授权…';
  form.submit();
}
</script>
</body></html>`,
		renderAppLogoHTML(v.Client),
		html.EscapeString(v.Client.Name),
		renderAvatarHTML(user, displayName),
		html.EscapeString(displayName),
		html.EscapeString(userSubline),
		html.EscapeString(switchURL),
		scopeItems.String(),
		html.EscapeString(v.Client.ClientID),
		html.EscapeString(v.RedirectURI),
		html.EscapeString(v.GrantedScope),
		html.EscapeString(v.State),
		html.EscapeString(v.Nonce),
		html.EscapeString(v.CodeChallenge),
		html.EscapeString(v.Method),
		html.EscapeString(redirectHost),
	)
	c.String(http.StatusOK, page)
}

func extractClientCredentials(c *gin.Context) (string, string) {
	if id, secret, ok := c.Request.BasicAuth(); ok {
		return id, secret
	}
	return c.PostForm("client_id"), c.PostForm("client_secret")
}

func extractBearerToken(c *gin.Context) (string, bool) {
	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		tok := strings.TrimSpace(auth[7:])
		return tok, tok != ""
	}
	return "", false
}

func requestOrigin(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		host = "127.0.0.1:8080"
	}
	return scheme + "://" + host
}
