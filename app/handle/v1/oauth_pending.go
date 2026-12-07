package v1

import (
	"net/http"
	"time"

	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/captcha"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type OAuthPendingHandle struct {
	pendingSvc *service.OAuthPendingService
	oauthSvc   *service.OAuthServerService
}

var _ router.Handler = (*OAuthPendingHandle)(nil)

func NewOAuthPendingHandle(
	pendingSvc *service.OAuthPendingService,
	oauthSvc *service.OAuthServerService,
) *OAuthPendingHandle {
	return &OAuthPendingHandle{
		pendingSvc: pendingSvc,
		oauthSvc:   oauthSvc,
	}
}

func (h *OAuthPendingHandle) ModuleName() (en string, zh string) {
	return "oauth-pending", "第三方绑定引导"
}

type sendOAuthBindCodeReq struct {
	PendingToken string          `json:"pendingToken" binding:"required"`
	Account      string          `json:"account" binding:"required"`
	Captcha      *captcha.Answer `json:"captcha"`
}

type bindOAuthPendingReq struct {
	PendingToken string `json:"pendingToken" binding:"required"`
	Account      string `json:"account" binding:"required"`
	Method       string `json:"method" binding:"required"` // "code" | "password"
	Code         string `json:"code"`
	Password     string `json:"password"`
	RememberMe   bool   `json:"rememberMe"`
}

type createOAuthPendingReq struct {
	PendingToken string `json:"pendingToken" binding:"required"`
	RememberMe   bool   `json:"rememberMe"`
}

func (h *OAuthPendingHandle) GetPending(c *gin.Context) {
	view, err := h.pendingSvc.GetPendingView(c.Request.Context(), c.Param("token"))
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, view)
}

func (h *OAuthPendingHandle) SendBindCode(c *gin.Context) {
	var req sendOAuthBindCodeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		router.Fail(c, err)
		return
	}
	if err := h.pendingSvc.SendBindCode(c.Request.Context(), req.PendingToken, req.Account); err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, nil)
}

func (h *OAuthPendingHandle) BindExisting(c *gin.Context) {
	var req bindOAuthPendingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		router.Fail(c, err)
		return
	}
	login, err := h.pendingSvc.BindExistingAccount(
		c.Request.Context(),
		req.PendingToken,
		req.Account,
		req.Method,
		req.Code,
		req.Password,
		req.RememberMe,
	)
	if err != nil {
		router.Fail(c, err)
		return
	}
	h.setSSOCookie(c, login, req.RememberMe)
	router.Success(c, login)
}

func (h *OAuthPendingHandle) CreateNew(c *gin.Context) {
	var req createOAuthPendingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		router.Fail(c, err)
		return
	}
	login, err := h.pendingSvc.CreateNewAccount(c.Request.Context(), req.PendingToken, req.RememberMe)
	if err != nil {
		router.Fail(c, err)
		return
	}
	h.setSSOCookie(c, login, req.RememberMe)
	router.Success(c, login)
}

func (h *OAuthPendingHandle) setSSOCookie(c *gin.Context, login *service.LoginResp, rememberMe bool) {
	if h.oauthSvc == nil || login == nil || login.User == nil || login.ID == 0 {
		return
	}
	ttl := 24 * time.Hour
	cookieMaxAge := 0
	if rememberMe {
		ttl = 30 * 24 * time.Hour
		cookieMaxAge = 30 * 24 * 3600
	}
	if sid, err := h.oauthSvc.CreateSSOSessionWithTTL(c.Request.Context(), login.ID, c.ClientIP(), c.GetHeader("User-Agent"), ttl); err == nil {
		secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(service.SSOSessionCookieName, sid, cookieMaxAge, "/", "", secure, true)
	}
}
