package sms

import (
	"bit-labs.cn/owl"
	"bit-labs.cn/owl-admin/app-sms/database"
	v1 "bit-labs.cn/owl-admin/app-sms/handle/v1"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl-admin/app-sms/route"
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/router"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
)

type SubAppSms struct {
	app foundation.Application
}

var _ owl.SubApp = (*SubAppSms)(nil)

func (i *SubAppSms) Name() string { return "sms" }

func (i *SubAppSms) ServiceProviders() []foundation.ServiceProvider {
	return []foundation.ServiceProvider{}
}

// Binds 顺序：repository → service → handle
func (i *SubAppSms) Binds() []any {
	return []any{
		// repositories
		repository.NewProviderRepository,
		repository.NewChannelRepository,
		repository.NewTemplateRepository,
		repository.NewMessageRepository,

		// services
		service.NewProviderService,
		service.NewChannelService,
		service.NewTemplateService,
		service.NewSendService,
		service.NewMessageService,
		service.NewDashboardService,

		// handles
		v1.NewProviderHandle,
		v1.NewChannelHandle,
		v1.NewTemplateHandle,
		v1.NewSendHandle,
		v1.NewMessageHandle,
		v1.NewDashboardHandle,
		v1.NewWebhookHandle,
	}
}

func (i *SubAppSms) RegisterRouters() {
	route.InitAPI(i.app, i.Name())
}

func (i *SubAppSms) RegisterMenus() []*router.Menu {
	return route.InitMenu()
}

func (i *SubAppSms) RegisterCommands() []*cobra.Command { return nil }

func (i *SubAppSms) Bootstrap() {}

func (i *SubAppSms) RegisterMigrate() []any { return database.Models() }

func (i *SubAppSms) BeforeMigrate(db *gorm.DB) error { return nil }

func (i *SubAppSms) AfterMigrate(db *gorm.DB) error { return nil }
