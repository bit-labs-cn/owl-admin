package route

import (
	"bit-labs.cn/owl"
	v1 "bit-labs.cn/owl-admin/app-sms/handle/v1"
	"bit-labs.cn/owl-admin/app/middleware"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/router"
	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
)

var (
	menuRoot *router.Menu

	menuProvider  *router.Menu
	menuChannel   *router.Menu
	menuTemplate  *router.Menu
	menuSend      *router.Menu
	menuMessage   *router.Menu
	menuDashboard *router.Menu
)

// InitMenu 注册菜单
func InitMenu() []*router.Menu {
	return []*router.Menu{menuRoot}
}

// InitAPI 注册路由
func InitAPI(app foundation.Application, appName string) {
	err := app.Invoke(func(
		engine *gin.Engine,
		hProvider *v1.ProviderHandle,
		hChannel *v1.ChannelHandle,
		hTemplate *v1.TemplateHandle,
		hSend *v1.SendHandle,
		hMessage *v1.MessageHandle,
		hDashboard *v1.DashboardHandle,
		hWebhook *v1.WebhookHandle,
	) {
		gv1 := engine.Group("/api/v1")
		if gErr := app.Invoke(func(
			enforcer *casbin.SyncedEnforcer,
			jwtSvc *jwt.JWTService,
			logService *service.LogService,
			dataScopeSvc *service.DataScopeService,
		) {
			gv1 = middleware.ProtectedV1Group(engine, enforcer, jwtSvc, dataScopeSvc, logService)
		}); gErr != nil {
			owl.PanicIf(gErr)
		}
		registerSmsRoutes(appName, engine, gv1, hProvider, hChannel, hTemplate, hSend, hMessage, hDashboard, hWebhook)
	})
	owl.PanicIf(err)
}

func registerSmsRoutes(
	appName string,
	engine *gin.Engine,
	gv1 *gin.RouterGroup,
	hProvider *v1.ProviderHandle,
	hChannel *v1.ChannelHandle,
	hTemplate *v1.TemplateHandle,
	hSend *v1.SendHandle,
	hMessage *v1.MessageHandle,
	hDashboard *v1.DashboardHandle,
	hWebhook *v1.WebhookHandle,
) {

	// ====== 服务商管理 ======
	{
		r := router.NewRouteInfoBuilder(appName, hProvider, gv1, router.MenuOption{
			ComponentName: "SmsProvider",
			Path:          "/sms/provider/index",
			Icon:          "ep:setting",
		})
		r.Post("/sms/providers/list", router.AccessAuthorized, hProvider.List).Name("服务商列表").Build()
		r.Get("/sms/providers/types", router.AccessAuthorized, hProvider.Types).Name("服务商类型").Build()
		r.Post("/sms/providers", router.AccessAuthorized, hProvider.Create).Name("创建服务商").Build()
		r.Put("/sms/providers/:id", router.AccessAuthorized, hProvider.Update).Name("更新服务商").Build()
		r.Delete("/sms/providers/:id", router.AccessAuthorized, hProvider.Delete).Name("删除服务商").Build()
		r.Get("/sms/providers/:id", router.AccessAuthorized, hProvider.Detail).Name("服务商详情").Build()
		menuProvider = r.GetMenu()
	}

	// ====== 通道管理 ======
	{
		r := router.NewRouteInfoBuilder(appName, hChannel, gv1, router.MenuOption{
			ComponentName: "SmsChannel",
			Path:          "/sms/channel/index",
			Icon:          "ep:connection",
		})
		r.Post("/sms/channels/list", router.AccessAuthorized, hChannel.List).Name("通道列表").Build()
		r.Post("/sms/channels", router.AccessAuthorized, hChannel.Create).Name("创建通道").Build()
		r.Put("/sms/channels/:id", router.AccessAuthorized, hChannel.Update).Name("更新通道").Build()
		r.Delete("/sms/channels/:id", router.AccessAuthorized, hChannel.Delete).Name("删除通道").Build()
		r.Get("/sms/channels/:id", router.AccessAuthorized, hChannel.Detail).Name("通道详情").Build()
		menuChannel = r.GetMenu()
	}

	// ====== 模板管理 ======
	{
		r := router.NewRouteInfoBuilder(appName, hTemplate, gv1, router.MenuOption{
			ComponentName: "SmsTemplate",
			Path:          "/sms/template/index",
			Icon:          "ep:document-copy",
		})
		r.Post("/sms/templates/list", router.AccessAuthorized, hTemplate.List).Name("模板列表").Build()
		r.Post("/sms/templates", router.AccessAuthorized, hTemplate.Create).Name("创建模板").Build()
		r.Put("/sms/templates/:id", router.AccessAuthorized, hTemplate.Update).Name("更新模板").Build()
		r.Delete("/sms/templates/:id", router.AccessAuthorized, hTemplate.Delete).Name("删除模板").Build()
		r.Get("/sms/templates/:id", router.AccessAuthorized, hTemplate.Detail).Name("模板详情").Build()
		menuTemplate = r.GetMenu()
	}

	// ====== 短信发送 ======
	{
		r := router.NewRouteInfoBuilder(appName, hSend, gv1, router.MenuOption{
			ComponentName: "SmsSend",
			Path:          "/sms/send/index",
			Icon:          "ep:promotion",
		})
		r.Post("/sms/send", router.AccessAuthorized, hSend.Send).Name("发送短信").Build()
		r.Post("/sms/send/batch", router.AccessAuthorized, hSend.BatchSend).Name("批量发送").Build()
		menuSend = r.GetMenu()
	}

	// ====== 发送日志 ======
	{
		r := router.NewRouteInfoBuilder(appName, hMessage, gv1, router.MenuOption{
			ComponentName: "SmsMessage",
			Path:          "/sms/message/index",
			Icon:          "ep:list",
		})
		r.Post("/sms/messages/list", router.AccessAuthorized, hMessage.List).Name("发送日志列表").Build()
		r.Get("/sms/messages/:id", router.AccessAuthorized, hMessage.Detail).Name("消息详情").Build()
		r.Delete("/sms/messages/:id", router.AccessAuthorized, hMessage.Delete).Name("删除发送日志").Build()
		r.Post("/sms/messages/:id/resend", router.AccessAuthorized, hMessage.Resend).Name("重发短信").Build()
		menuMessage = r.GetMenu()
	}

	// ====== 统计看板 ======
	{
		r := router.NewRouteInfoBuilder(appName, hDashboard, gv1, router.MenuOption{
			ComponentName: "SmsDashboard",
			Path:          "/sms/dashboard/index",
			Icon:          "ep:data-analysis",
		})
		r.Get("/sms/dashboard", router.AccessAuthorized, hDashboard.Summary).Name("短信看板").Build()
		menuDashboard = r.GetMenu()
	}

	// ====== Webhook 回调（公开路由，无需认证）======
	{
		gPublic := engine.Group("/api/v1")
		gPublic.POST("/sms/webhook", hWebhook.Receive)
	}

	// ====== 菜单组装 ======
	menuRoot = &router.Menu{
		Path: "/sms",
		Name: "Sms",
		Meta: router.Meta{
			Title:      "短信管理",
			Icon:       "ep:message",
			ShowParent: true,
			ShowLink:   true,
		},
		MenuType: router.MenuTypeDir,
		Children: []*router.Menu{
			menuDashboard,
			menuProvider,
			menuChannel,
			menuTemplate,
			menuSend,
			menuMessage,
		},
	}
}
