package database

import (
	"bit-labs.cn/owl-admin/app-sms/model"
)

// Models 返回待自动迁移的 model 列表。
func Models() []any {
	return []any{
		&model.Provider{},
		&model.Channel{},
		&model.Template{},
		&model.Message{},
	}
}
