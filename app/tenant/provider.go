package tenant

import (
	"fmt"

	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/contract/tenantctx"
	"bit-labs.cn/owl/provider/conf"
	"bit-labs.cn/owl/provider/db"
	"go.uber.org/dig"
	"gorm.io/gorm"
)

var _ foundation.ServiceProvider = (*Provider)(nil)

// Provider 把多租户 AST 隔离插件注册进框架的 gorm_plugins 分组。
type Provider struct {
	app foundation.Application
}

// Description 返回服务描述。
func (p *Provider) Description() string {
	return "多租户 SQL AST 隔离 GORM 插件"
}

type providerParams struct {
	dig.In

	Conf   *conf.Configure
	Models tenantctx.MigrateModels `optional:"true"`
}

// Register 根据注册模型自动分类租户表与平台表，并将插件挂到 gorm_plugins 分组。
func (p *Provider) Register() {
	err := p.app.Provide(func(params providerParams) (gorm.Plugin, error) {
		var opt db.Options
		if params.Conf != nil {
			if err := params.Conf.GetConfig("database", &opt); err != nil {
				return nil, fmt.Errorf("read tenant database configuration: %w", err)
			}
		}
		schemaName := opt.Schema
		if schemaName == "" {
			schemaName = "public"
		}
		rewriter, err := NewRewriterFromModels(schemaName, params.Models, nil, nil)
		if err != nil {
			return nil, err
		}
		return NewPlugin(rewriter), nil
	}, dig.Group(db.GormPluginGroup))
	if err != nil {
		panic(err)
	}
}

// Boot 不需要额外启动动作。
func (p *Provider) Boot() {}

// Conf 不需要独立配置文件。
func (p *Provider) Conf() map[string]string {
	return map[string]string{}
}
