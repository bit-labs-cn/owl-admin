package v1

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/ssocookie"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type browserAccount struct {
	session *service.SSOSessionData
	user    *model.User
}

// browserAccounts 只接受此浏览器提交的、目标租户内仍有效的会话。
func browserAccounts(c *gin.Context, svc *service.OAuthServerService) []browserAccount {
	tid, _ := tenant.ID(c.Request.Context())
	return collectBrowserAccounts(c, svc, &tid)
}

// accountContext 保留请求期限和取消信号，不继承原账号的角色、数据范围和平台权限。
type accountContext struct{ context.Context }

func (accountContext) Value(any) any { return nil }

func sessionContext(ctx context.Context, sess *service.SSOSessionData) context.Context {
	base := accountContext{ctx}
	if sess.TenantID == "" {
		return tenant.WithGlobalUser(base)
	}
	return tenant.WithID(base, sess.TenantID)
}

// collectBrowserAccounts 仅从本机有效会话取账号。指定租户时严格限制授权范围。
func collectBrowserAccounts(c *gin.Context, svc *service.OAuthServerService, scope *string) []browserAccount {
	ctx := c.Request.Context()
	var accounts []browserAccount
	if svc == nil {
		return accounts
	}
	seen := make(map[string]bool)
	users := make(map[uint]bool)
	cookies := c.Request.Cookies()
	if active, err := c.Request.Cookie(service.SSOSessionCookieName); err == nil {
		cookies = append([]*http.Cookie{active}, cookies...)
	}
	for _, cookie := range cookies {
		if cookie.Name != service.SSOSessionCookieName && !strings.HasPrefix(cookie.Name, ssocookie.Prefix) {
			continue
		}
		sid := cookie.Value
		if seen[sid] || sid == "" {
			continue
		}
		sess, err := svc.GetSSOSession(ctx, sid)
		if errors.Is(err, service.ErrOAuthNotFound) {
			ssocookie.Write(c, svc, cookie.Name, "", -1)
		}
		if err != nil || sess == nil || (scope != nil && sess.TenantID != *scope) || users[sess.UserID] {
			continue
		}
		if cookie.Name != service.SSOSessionCookieName && cookie.Name != ssocookie.Name(sess.TenantID, sess.UserID) {
			continue
		}
		seen[sid] = true
		lookup := ctx
		if scope == nil {
			lookup = sessionContext(ctx, sess)
		}
		user, err := svc.GetUserByID(lookup, sess.UserID)
		if err != nil || user == nil || user.Status != model.UserStatusEnabled {
			continue
		}
		users[sess.UserID] = true
		accounts = append(accounts, browserAccount{sess, user})
	}
	return accounts
}

// choice 让选项只在对应的浏览器会话、请求参数和确认步骤内有效，页面不传递会话 ID。
func (a browserAccount) choice(purpose, stamp string) string {
	mac := hmac.New(sha256.New, []byte(a.session.SessionID))
	mac.Write([]byte(stamp + "\n" + purpose))
	return stamp + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a browserAccount) matches(purpose, choice string) bool {
	stamp, _, ok := strings.Cut(choice, ".")
	ts, err := strconv.ParseInt(stamp, 10, 64)
	age := time.Since(time.Unix(ts, 0))
	return ok && err == nil && age >= 0 && age < 10*time.Minute && hmac.Equal([]byte(choice), []byte(a.choice(purpose, stamp)))
}

func choiceTime() string { return strconv.FormatInt(time.Now().Unix(), 10) }

const siteLogin = "sso-site"

// siteAccounts 显式指定租户的登录请求只展示该租户的账号。
func (i *UserHandle) siteAccounts(c *gin.Context) []browserAccount {
	if _, scoped := tenant.ID(c.Request.Context()); scoped {
		return browserAccounts(c, i.oauthSvc)
	}
	return collectBrowserAccounts(c, i.oauthSvc, nil)
}

// LogoutAccount 统一登录站只退出当前登录身份对应的本机会话。
func (i *UserHandle) LogoutAccount(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	value, _ := c.Get("user")
	user, ok := value.(*model.User)
	if !ok || user == nil || i.oauthSvc == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	ctx := c.Request.Context()
	sid, err := c.Cookie(ssocookie.Name(user.TenantID, user.ID))
	if err != nil || sid == "" {
		sid, _ = c.Cookie(service.SSOSessionCookieName)
	}
	sess, err := i.oauthSvc.GetSSOSession(ctx, sid)
	if err != nil && !errors.Is(err, service.ErrOAuthNotFound) {
		router.Fail(c, err)
		return
	}
	if sess != nil && sess.UserID == user.ID && sess.TenantID == user.TenantID {
		if err := i.oauthSvc.LogoutSSOSession(ctx, i.oauthSvc.Issuer(requestOrigin(c)), sid); err != nil {
			router.Fail(c, err)
			return
		}
		ssocookie.Forget(c, i.oauthSvc, sid)
	}
	router.Success(c, nil)
}

// LoginAccounts 返回当前登录站可供选择的账号。
func (i *UserHandle) LoginAccounts(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if site := c.GetHeader("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	list := []gin.H{}
	for _, a := range i.siteAccounts(c) {
		list = append(list, gin.H{"username": a.user.Username, "nickname": a.user.Nickname, "choice": a.choice(siteLogin, choiceTime())})
	}
	router.Success(c, list)
}

// LoginWithAccount 复用所选会话，仍通过登录服务校验租户和双因素认证。
func (i *UserHandle) LoginWithAccount(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if site := c.GetHeader("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var req struct {
		Choice string `json:"choice" binding:"required"`
	}
	if c.ContentType() != gin.MIMEJSON || c.ShouldBindJSON(&req) != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	for _, a := range i.siteAccounts(c) {
		if !a.matches(siteLogin, req.Choice) {
			continue
		}
		login, err := i.userSvc.CompleteLogin(sessionContext(c.Request.Context(), a.session), a.user, false, &service.LoginContext{IP: c.ClientIP(), UserAgent: c.GetHeader("User-Agent")}, "")
		if err != nil {
			router.Fail(c, err)
			return
		}
		if login.AccessToken != "" {
			ssocookie.Write(c, i.oauthSvc, service.SSOSessionCookieName, a.session.SessionID, 0)
		}
		router.Success(c, login)
		return
	}
	c.AbortWithStatus(http.StatusUnauthorized)
}
