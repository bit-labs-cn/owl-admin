// Package ssocookie 管理同一浏览器中的独立 SSO 登录状态。
package ssocookie

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"bit-labs.cn/owl-admin/app/service"
	"github.com/gin-gonic/gin"
)

const Prefix = "owl_account_"

// Name 为同一租户的同一账号保留一个位置，重新登录只替换自己的会话。
func Name(tid string, uid uint) string {
	digest := sha256.Sum256(fmt.Appendf(nil, "%s:%d", tid, uid))
	return fmt.Sprintf("%s%x", Prefix, digest[:12])
}

// Set 写入独立账号和当前账号，记住登录的期限按账号单独保存。
func Set(c *gin.Context, svc *service.OAuthServerService, tid string, uid uint, sid string, age int) {
	Write(c, svc, Name(tid, uid), sid, age)
	Write(c, svc, service.SSOSessionCookieName, sid, age)
}

// Write 使用与统一登录站一致的域和 Cookie 策略。
func Write(c *gin.Context, svc *service.OAuthServerService, name, sid string, age int) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	domain := ""
	if svc != nil {
		domain = svc.CookieDomain()
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, sid, age, "/", domain, secure, true)
}

// Forget 只清理与正在退出的会话匹配的 Cookie。
func Forget(c *gin.Context, svc *service.OAuthServerService, sid string) {
	for _, cookie := range c.Request.Cookies() {
		if cookie.Value == sid && (cookie.Name == service.SSOSessionCookieName || strings.HasPrefix(cookie.Name, Prefix)) {
			Write(c, svc, cookie.Name, "", -1)
		}
	}
}
