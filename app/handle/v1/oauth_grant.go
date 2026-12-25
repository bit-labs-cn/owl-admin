package v1

import (
	"strconv"

	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/ssocookie"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type OAuthGrantHandle struct {
	grantSvc  *service.OAuthGrantService
	clientSvc *service.OAuthClientService
}

var _ router.Handler = (*OAuthGrantHandle)(nil)

func NewOAuthGrantHandle(
	grantSvc *service.OAuthGrantService,
	clientSvc *service.OAuthClientService,
) *OAuthGrantHandle {
	return &OAuthGrantHandle{
		grantSvc:  grantSvc,
		clientSvc: clientSvc,
	}
}

func (h *OAuthGrantHandle) ModuleName() (en string, zh string) {
	return "oauth-grant", "OAuth授权记录"
}

func (h *OAuthGrantHandle) Retrieve(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	userID, _ := strconv.ParseUint(c.DefaultQuery("user_id", "0"), 10, 64)

	var statusPtr *int
	if s := c.Query("status"); s != "" {
		if parsed, err := strconv.Atoi(s); err == nil {
			statusPtr = &parsed
		}
	}

	count, list, err := h.grantSvc.Retrieve(c.Request.Context(), &service.OAuthGrantQuery{
		Page:     page,
		PageSize: pageSize,
		ClientID: c.Query("client_id"),
		UserID:   uint(userID),
		Status:   statusPtr,
		Keyword:  c.Query("keyword"),
	})
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{
		"list":  list,
		"total": count,
	})
}

// ClearRevoked 物理清除已撤销授权，返回实际删除条数。
func (h *OAuthGrantHandle) ClearRevoked(c *gin.Context) {
	count, err := h.grantSvc.ClearRevoked(c.Request.Context(), c.Query("keyword"), c.Query("client_id"))
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{"deleted": count})
}

type revokeGrantReq struct {
	Reason string `json:"reason"`
}

func (h *OAuthGrantHandle) Revoke(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		router.Fail(c, err)
		return
	}
	var req revokeGrantReq
	_ = c.ShouldBindJSON(&req)

	operatorID, _ := currentUserID(c)
	if err := h.grantSvc.RevokeGrant(c.Request.Context(), uint(id), operatorID, req.Reason); err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, nil)
}

func (h *OAuthGrantHandle) RevokeAllByClient(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		router.Fail(c, err)
		return
	}
	var req revokeGrantReq
	_ = c.ShouldBindJSON(&req)

	client, err := h.clientSvc.FindByID(c.Request.Context(), uint(id))
	if err != nil {
		router.Fail(c, err)
		return
	}
	operatorID, _ := currentUserID(c)
	reason := req.Reason
	if reason == "" {
		reason = "管理员一键撤销应用全部授权"
	}
	revoked, err := h.grantSvc.RevokeByClientID(c.Request.Context(), client.ClientID, operatorID, reason)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{"revoked": revoked})
}

func (h *OAuthGrantHandle) ListSSOSessions(c *gin.Context) {
	userID, _ := strconv.ParseUint(c.DefaultQuery("user_id", "0"), 10, 64)
	list, err := h.grantSvc.ListSSOSessions(c.Request.Context(), uint(userID))
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, list)
}

func (h *OAuthGrantHandle) RevokeSSOSession(c *gin.Context) {
	if err := h.grantSvc.RevokeSSOSession(c.Request.Context(), c.Param("sid")); err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, nil)
}

type revokeAllSSOSessionsReq struct {
	KeepCurrent bool `json:"keep_current"`
}

func (h *OAuthGrantHandle) RevokeAllSSOSessions(c *gin.Context) {
	var req revokeAllSSOSessionsReq
	_ = c.ShouldBindJSON(&req)

	keepSID := ""
	if req.KeepCurrent {
		keepSID, _ = c.Cookie(service.SSOSessionCookieName)
	}
	revoked, err := h.grantSvc.RevokeAllSSOSessions(c.Request.Context(), keepSID)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{"revoked": revoked})
}

func (h *OAuthGrantHandle) MyAuthorizations(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	list, err := h.grantSvc.ListMyAuthorizations(c.Request.Context(), userID)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, list)
}

// MySessions 返回当前登录用户的在线设备。
func (h *OAuthGrantHandle) MySessions(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	sid := ownSessionCookie(c, userID)
	list, err := h.grantSvc.ListMySSOSessions(c.Request.Context(), userID, sid)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, list)
}

// RevokeMySession 下线当前用户的一台登录设备。下线的是本机时同时清掉 SSO Cookie。
func (h *OAuthGrantHandle) RevokeMySession(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	sid := c.Param("sid")
	if err := h.grantSvc.RevokeMySSOSession(c.Request.Context(), userID, sid); err != nil {
		router.Fail(c, err)
		return
	}
	if current, cookieErr := c.Cookie(service.SSOSessionCookieName); cookieErr == nil && current == sid {
		clearSSOSessionCookie(c, nil)
	}
	router.Success(c, nil)
}

// RevokeOtherSessions 下线当前用户除本机以外的登录设备。
func (h *OAuthGrantHandle) RevokeOtherSessions(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	sid := ownSessionCookie(c, userID)
	revoked, err := h.grantSvc.RevokeOtherSSOSessions(c.Request.Context(), userID, sid)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{"revoked": revoked})
}

func (h *OAuthGrantHandle) RevokeMyAuthorization(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		router.Fail(c, err)
		return
	}
	if err := h.grantSvc.RevokeMyGrant(c.Request.Context(), userID, uint(id)); err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, nil)
}

// ownSessionCookie 个人设备管理以已认证账号为准，不使用其他账号最近选择的会话。
func ownSessionCookie(c *gin.Context, userID uint) string {
	tid, _ := tenant.ID(c.Request.Context())
	sid, _ := c.Cookie(ssocookie.Name(tid, userID))
	if sid == "" {
		sid, _ = c.Cookie(service.SSOSessionCookieName)
	}
	return sid
}
