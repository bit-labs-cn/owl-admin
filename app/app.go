package admin

import (
	"bit-labs.cn/owl"
	"bit-labs.cn/owl-admin/app/cmd"
	"bit-labs.cn/owl-admin/app/database"
	"bit-labs.cn/owl-admin/app/database/seeder"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/route"
	"bit-labs.cn/owl-admin/app/subscribe"
	"bit-labs.cn/owl/contract/foundation"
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
}

func (i *SubAppAdmin) Name() string {
	return "admin"
}

func (i *SubAppAdmin) Bootstrap() {
	subscribe.Init(i.app)
}

func (i *SubAppAdmin) RegisterMigrate() []any { return database.Models() }

func (i *SubAppAdmin) BeforeMigrate(db *gorm.DB) error { return nil }

func (i *SubAppAdmin) AfterMigrate(db *gorm.DB) error {
	go seeder.InitAllDictData(db)
	go seeder.InitAdminAreaData(db)
	go seeder.InitLegalData(db)
	return nil
}

func (i *SubAppAdmin) ServiceProviders() []foundation.ServiceProvider {
	return []foundation.ServiceProvider{
		&permission.GuardProvider{},
		&router.RouterServiceProvider{},
		&db.DBServiceProvider{},
		&jwt.JwtServiceProvider{},
		&redis.RedisServiceProvider{},
		&socketio.SocketIOServiceProvider{},
		&captcha.CaptchaServiceProvider{},
		&storage.StorageServiceProvider{},
		&mailer.MailerServiceProvider{},
	}
}
func (i *SubAppAdmin) RegisterMenus() []*router.Menu {
	return route.InitMenu()
}

func (i *SubAppAdmin) RegisterConfigs() setting.Catalog {
	return service.AdminSettingCatalog()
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
}

func (i *SubAppAdmin) Binds() []any {
	return []any{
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
	}
}
