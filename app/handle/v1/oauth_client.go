package v1

import (
	"errors"
	"strconv"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

type OAuthClientHandle struct {
	clientSvc   *service.OAuthClientService
	identitySvc *service.UserIdentityService
	userSvc     *service.UserService
}

var _ router.Handler = (*OAuthClientHandle)(nil)

func NewOAuthClientHandle(
	clientSvc *service.OAuthClientService,
	identitySvc *service.UserIdentityService,
	userSvc *service.UserService,
) *OAuthClientHandle {
	return &OAuthClientHandle{
		clientSvc:   clientSvc,
		identitySvc: identitySvc,
		userSvc:     userSvc,
	}
}

func (h *OAuthClientHandle) ModuleName() (en string, zh string) {
	return "oauth-client", "OAuth应用管理"
}

func (h *OAuthClientHandle) Retrieve(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	keyword := c.Query("keyword")

	count, list, err := h.clientSvc.RetrieveWithStats(c.Request.Context(), page, pageSize, keyword)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{
		"list":  list,
		"total": count,
	})
}

func (h *OAuthClientHandle) Create(c *gin.Context) {
	var req service.CreateOAuthClientReq
	if err := c.ShouldBindJSON(&req); err != nil {
		router.Fail(c, err)
		return
	}
	client, plainSecret, err := h.clientSvc.Create(c.Request.Context(), &req)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{
		"client":        client,
		"client_secret": plainSecret,
	})
}

func (h *OAuthClientHandle) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		router.Fail(c, err)
		return
	}
	var req service.UpdateOAuthClientReq
	if err := c.ShouldBindJSON(&req); err != nil {
		router.Fail(c, err)
		return
	}
	client, err := h.clientSvc.Update(c.Request.Context(), uint(id), &req)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, client)
}

func (h *OAuthClientHandle) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		router.Fail(c, err)
		return
	}
	if err := h.clientSvc.Delete(c.Request.Context(), uint(id)); err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, nil)
}

func (h *OAuthClientHandle) ResetSecret(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		router.Fail(c, err)
		return
	}
	plainSecret, err := h.clientSvc.ResetSecret(c.Request.Context(), uint(id))
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, gin.H{
		"client_secret": plainSecret,
	})
}

func currentUserID(c *gin.Context) (uint, error) {
	value, ok := c.Get("user")
	if !ok {
		return 0, errors.New("未登录")
	}
	current, ok := value.(*model.User)
	if !ok || current == nil {
		return 0, errors.New("无效的用户上下文")
	}
	return current.ID, nil
}

func (h *OAuthClientHandle) MyIdentities(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	list, err := h.identitySvc.ListByUserID(c.Request.Context(), userID)
	if err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, list)
}

func (h *OAuthClientHandle) UnbindIdentity(c *gin.Context) {
	userID, err := currentUserID(c)
	if err != nil {
		router.Fail(c, err)
		return
	}
	if h.userSvc != nil {
		if err := h.userSvc.AuthorizeSensitive(c.Request.Context(), userID, c.Query("code")); err != nil {
			router.Fail(c, err)
			return
		}
	}
	if err := h.identitySvc.UnbindIdentity(c.Request.Context(), userID, c.Param("provider")); err != nil {
		router.Fail(c, err)
		return
	}
	router.Success(c, nil)
}
