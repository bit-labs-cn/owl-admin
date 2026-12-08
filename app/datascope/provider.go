package datascope

import (
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/db"
	"go.uber.org/dig"
	"gorm.io/gorm"
)

var _ foundation.ServiceProvider = (*Provider)(nil)

// Provider 把数据范围插件注册进框架的 gorm 插件分组。
type Provider struct {
	app foundation.Application
}

// Description 返回服务描述。
func (p *Provider) Description() string {
	return "数据权限 GORM 插件（clause 语法树注入）"
}

// Register 注册策略表，并把插件挂到 gorm_plugins 分组。
// 插件在 *gorm.DB 首次构建时安装，因此这里只登记构造函数。
func (p *Provider) Register() {
	p.app.Register(NewRegistry)

	p.app.Provide(func(registry *Registry) gorm.Plugin {
		return NewPlugin(registry)
	}, dig.Group(db.GormPluginGroup))
}

// Boot 不需要额外启动动作。
func (p *Provider) Boot() {

}

// Conf 不需要独立配置文件。
func (p *Provider) Conf() map[string]string {
	return map[string]string{}
}
