package admin

import (
	"bit-labs.cn/owl"
	"bit-labs.cn/owl-admin/app/cmd"
	"bit-labs.cn/owl-admin/app/database"
	"bit-labs.cn/owl-admin/app/database/seeder"
	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/notification"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/provider/oauth2"
	"bit-labs.cn/owl-admin/app/route"
	"bit-labs.cn/owl-admin/app/subscribe"
	"bit-labs.cn/owl/contract/foundation"
	schedulerContract "bit-labs.cn/owl/contract/scheduler"
	"bit-labs.cn/owl/provider/captcha"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/mailer"
	"bit-labs.cn/owl/provider/permission"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	"bit-labs.cn/owl/provider/setting"
	"bit-labs.cn/owl/provider/socketio"
	"bit-labs.cn/owl/provider/storage"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	v1 "bit-labs.cn/owl-admin/app/handle/v1"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
)

var _ owl.SubApp = (*SubAppAdmin)(nil)

type SubAppAdmin struct {
	app foundation.Application
	// IdentityCenter 标记当前部署是统一身份认证中心，只有中心展示「统一身份」菜单。
	// 业务系统保持零值 false，菜单在注册阶段直接不产生。
	IdentityCenter bool
}

func (i *SubAppAdmin) Name() string {
	return "admin"
}

func (i *SubAppAdmin) Bootstrap() {
	subscribe.Init(i.app)
	notification.Bootstrap(i.app)
}

func (i *SubAppAdmin) RegisterMigrate() []any {
	return append(database.Models(), notification.Models()...)
}

func (i *SubAppAdmin) BeforeMigrate(db *gorm.DB) error { return nil }

func (i *SubAppAdmin) AfterMigrate(db *gorm.DB) error {
	// 超管是登录入口，先同步创建，再异步补其他基础数据。
	seeder.InitSuperAdmin(db)
	go seeder.InitAllDictData(db)
	go seeder.InitAdminAreaData(db)
	go seeder.InitLegalData(db)
	return notification.AfterMigrate(i.app)
}

func (i *SubAppAdmin) ServiceProviders() []foundation.ServiceProvider {
	return []foundation.ServiceProvider{
		&permission.GuardProvider{},
		&router.RouterServiceProvider{},
		&db.DBServiceProvider{},
		&datascope.Provider{},
		&jwt.JwtServiceProvider{},
		&redis.RedisServiceProvider{},
		&socketio.SocketIOServiceProvider{},
		&captcha.CaptchaServiceProvider{},
		&storage.StorageServiceProvider{},
		&mailer.MailerServiceProvider{},
		&oauth2.Oauth2ServiceProvider{},
	}
}
func (i *SubAppAdmin) RegisterMenus() []*router.Menu {
	menus := append(notification.Menus(), route.InitMenu()...)
	if !i.IdentityCenter {
		menus = route.WithoutIdentityMenus(menus)
	}
	return menus
}

func (i *SubAppAdmin) RegisterConfigs() setting.Catalog {
	catalog := service.AdminSettingCatalog()
	catalog.Groups = append(catalog.Groups, notification.SettingCatalog().Groups...)
	return catalog
}

func (i *SubAppAdmin) RegisterCommands() []*cobra.Command {
	return []*cobra.Command{
		cmd.Version,
		cmd.GenPwd,
	}
}

func (i *SubAppAdmin) RegisterRouters() {
	route.InitWeb(i.app)
	route.InitApi(i.app, i.Name())
	notification.InitRouters(i.app, i.Name())
}

// RegisterActions 登记 admin 子应用内的可调用方法，目前只有通知中心的「发送通知」。
func (i *SubAppAdmin) RegisterActions() []schedulerContract.Action {
	return notification.Actions(i.app)
}

func (i *SubAppAdmin) Binds() []any {
	return append([]any{
		v1.NewApiHandle,
		v1.NewAppVersionHandle,
		storage.NewFileHandle,
		v1.NewDeptHandle,
		v1.NewDictHandle,
		v1.NewMenuHandle,
		v1.NewRoleHandle,
		v1.NewPositionHandle,
		v1.NewAreaHandle,
		v1.NewLogHandle,
		v1.NewUserHandle,
		v1.NewUserGroupHandle,
		v1.NewLegalHandle,
		service.NewDeptService,
		service.NewDictService,
		service.NewRoleService,
		service.NewDataScopeService,
		service.NewLogService,
		service.NewUserService,
		service.NewAreaService,
		service.NewAppVersionService,
		repository.NewLogRepository,
		repository.NewDeptRepository,
		repository.NewDictRepository,
		repository.NewRoleRepository,
		repository.NewPositionRepository,
		repository.NewUserRepository,
		repository.NewTrustedDeviceRepository,
		repository.NewAreaRepository,
		repository.NewAppVersionRepository,
		service.NewPositionService,
		service.NewUserGroupService,
		repository.NewUserGroupRepository,
		repository.NewLegalRepository,
		service.NewLegalService,
		repository.NewSettingRepository,
		service.NewSettingService,
		v1.NewSettingHandle,
		service.NewPasswordToolService,
		v1.NewPasswordToolHandle,
		service.NewServerMonitorService,
		v1.NewServerMonitorHandle,
		repository.NewEventRepository,
		service.NewEventService,
		v1.NewEventHandle,
		repository.NewSchedulerRepository,
		service.NewSchedulerService,
		v1.NewSchedulerHandle,
		repository.NewOAuthClientRepository,
		repository.NewOAuthGrantRepository,
		repository.NewUserIdentityRepository,
		service.NewRedisOAuthStore,
		service.NewOAuthClientService,
		service.NewOAuthGrantService,
		service.NewOAuthServerService,
		service.NewUserIdentityService,
		service.NewOAuthPendingService,
		v1.NewOAuthServerHandle,
		v1.NewOAuthClientHandle,
		v1.NewOAuthGrantHandle,
		v1.NewOAuthPendingHandle,
	}, notification.Bindings()...)
}
