package v1

import (
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cast"
)

var _ router.Handler = (*DictHandle)(nil)

type DictHandle struct {
	dictSvc *service.DictService
}

func (i *DictHandle) ModuleName() (string, string) {
	return "dict", "字典管理"
}

func NewDictHandle(dictService *service.DictService) *DictHandle {
	return &DictHandle{
		dictSvc: dictService,
	}
}

// @Summary		获取字典详情
// @Description	根据字典ID获取字典详情
// @Tags			字典管理
// @Produce		json
// @Param			id	path		int			true	"字典ID"
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/dict/{id} [GET]
func (i *DictHandle) Detail(ctx *gin.Context) {
	dict, err := i.dictSvc.GetDict(ctx.Request.Context(), cast.ToUint(ctx.Param("id")))
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, dict)
}

// @Summary		获取字典列表
// @Description	分页获取字典列表
// @Tags			字典管理
// @Produce		json
// @Param			page		query		int				false	"页码"
// @Param			pageSize	query		int				false	"每页数量"
// @Param			name		query		string			false	"名称模糊搜索"
// @Param			status		query		string			false	"状态 in 查询"
// @Param			type		query		string			false	"类型模糊搜索"
// @Success		200			{object}	router.PageResp	"操作成功"
// @Failure		500			{object}	router.Resp		"服务器内部错误"
// @Router			/api/v1/dict [GET]
func (i *DictHandle) Retrieve(ctx *gin.Context) {
	var req service.RetrieveDictReq
	if err := ctx.ShouldBind(&req); err != nil {
		router.BadRequest(ctx, "参数绑定失败")
		return
	}
	if !router.BindSort(ctx, dictsOrder, req.PageReq) {
		return
	}

	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 10
	}

	count, list, err := i.dictSvc.RetrieveDicts(ctx.Request.Context(), &req)
	if err != nil {
		router.Fail(ctx, err)
		return
	}

	router.PageSuccess(ctx, int(count), page, pageSize, list)
}

// @Summary		获取字典项列表
// @Description	获取指定字典的所有字典项
// @Tags			字典管理
// @Produce		json
// @Param			id	path		string		true	"字典ID"
// @Success		200	{object}	router.Resp	"操作成功"
// @Failure		500	{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/dict/{id}/item [GET]
func (i *DictHandle) RetrieveItems(ctx *gin.Context) {
	dictID := ctx.Param("id")
	_, list, err := i.dictSvc.RetrieveItems(ctx.Request.Context(), dictID)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, list)
}

// @Summary		按类型获取字典项
// @Description	按字典类型获取启用的字典项列表（仅需登录）
// @Tags			字典管理
// @Produce		json
// @Param			type	path		string		true	"字典类型"
// @Success		200		{object}	router.Resp	"操作成功"
// @Failure		500		{object}	router.Resp	"服务器内部错误"
// @Router			/api/v1/dict/types/{type}/items [GET]
func (i *DictHandle) GetItemsByType(ctx *gin.Context) {
	dictType := ctx.Param("type")
	list, err := i.dictSvc.GetDictByType(ctx.Request.Context(), dictType)
	if err != nil {
		router.Fail(ctx, err)
		return
	}
	router.Success(ctx, list)
}
