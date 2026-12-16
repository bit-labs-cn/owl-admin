// Package notification 是 admin 子应用内的通知中心模块。
//
// 它不再单独实现 owl.SubApp：由 admin 子应用在生命周期钩子里调用本文件的
// Bindings / InitRouters / Menus / Models / AfterMigrate / SettingCatalog / Actions，
// 因此任何注册了 admin 子应用的系统都自动具备通知能力。
package notification

import (
	"context"

	"bit-labs.cn/owl-admin/app/notification/contract"
	"bit-labs.cn/owl-admin/app/notification/database"
	v1 "bit-labs.cn/owl-admin/app/notification/handle/v1"
	"bit-labs.cn/owl-admin/app/notification/repository"
	"bit-labs.cn/owl-admin/app/notification/route"
	"bit-labs.cn/owl-admin/app/notification/service"
	"bit-labs.cn/owl-admin/app/notification/service/plugins"
	"bit-labs.cn/owl-admin/app/notification/subscribe"
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/contract/log"
	"bit-labs.cn/owl/provider/mailer"
	"bit-labs.cn/owl/provider/router"
	"bit-labs.cn/owl/provider/setting"
)

// Bindings 返回通知模块的仓库、服务与处理器，由 admin 子应用注册进容器。
func Bindings() []any {
	return []any{
		repository.NewMessageRepository,
		repository.NewAnnouncementRepository,
		repository.NewCatalogRepository,
		service.NewHub,
		service.NewNotificationService,
		service.NewWorker,
		v1.NewAnnouncementHandle,
		v1.NewMessageHandle,
		v1.NewTypeHandle,
		v1.NewTemplateHandle,
		v1.NewDeliveryHandle,
		v1.NewSendHandle,
		v1.NewScheduleHandle,
		v1.NewMessageAdminHandle,
	}
}

// Bootstrap 在依赖就绪后注册渠道插件、启动实时推送、登记 Notifier 单例并订阅事件。
func Bootstrap(app foundation.Application) error {
	return app.Invoke(func(
		notifSvc *service.NotificationService,
		hub *service.Hub,
		mail *mailer.MailerManager,
	) error {
		// 1. 注册默认渠道插件（如邮件）
		if mail != nil {
			notifSvc.RegisterChannel(plugins.NewEmailPlugin(mail))
		}
		notifSvc.RegisterChannel(plugins.NewWeComPlugin(""))
		// 2. 启动 Redis SSE 实时推送 Hub（命令行模式不启动常驻订阅）
		if !app.IsRunningInConsole() {
			hub.Start()
		}
		// 3. 注册全局 contract.Notifier 单例供各业务域直接使用
		contract.Register(notifSvc)
		// 4. 初始化事件总线监听
		return subscribe.Init(app)
	})
}

// InitRouters 注册通知中心路由；appName 决定权限标识里的子系统前缀（admin）。
func InitRouters(app foundation.Application, appName string) {
	route.InitAPI(app, appName)
}

// Menus 返回通知中心菜单，依赖 InitRouters 已生成的菜单节点。
func Menus() []*router.Menu {
	return route.InitMenu()
}

// Models 返回通知模块待 AutoMigrate 的表模型。
func Models() []any {
	return database.Models()
}

// SettingCatalog 返回通知模块写进系统设置的配置项。
func SettingCatalog() setting.Catalog {
	return service.NotifySettingCatalog()
}

// AfterMigrate 补齐内置消息类型并在常驻模式下启动后台任务。
func AfterMigrate(app foundation.Application) error {
	return app.Invoke(func(
		notifSvc *service.NotificationService,
		worker *service.Worker,
		logger log.Logger,
	) error {
		if err := notifSvc.EnsureBuiltinTypes(context.Background()); err != nil {
			logger.Error("notify: seed builtin types failed: ", err)
			return err
		}
		if !app.IsRunningInConsole() {
			worker.Start()
		}
		return nil
	})
}

// Shutdown 按顺序优雅停止后台调度与实时推送连接。
func Shutdown(app foundation.Application, ctx context.Context) error {
	if app == nil {
		return nil
	}
	return app.Invoke(func(worker *service.Worker, hub *service.Hub) error {
		var firstErr error
		if worker != nil {
			if err := worker.StopWithContext(ctx); err != nil {
				firstErr = err
			}
		}
		if hub != nil {
			if err := hub.StopWithContext(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		return firstErr
	})
}
