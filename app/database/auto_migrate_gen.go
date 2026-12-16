// generate by auto_migrate Do not edit it
package database

import (
	. "bit-labs.cn/owl-admin/app/model"
)

// Models 返回待自动迁移的 model 列表。
func Models() []any {
	return []any{
		&Dict{},
		&DictItem{},

		&Api{},

		&Menu{},
		&Role{},
		&Tenant{},
		&TenantUser{},
		&TenantManager{},
		&User{},
		&UserRole{},
		&RoleMenu{},
		&RoleDept{},
		&UserMenu{},
		&Dept{},
		&Area{},
		&Position{},
		&LoginLog{},
		&OperationLog{},

		&AppVersion{},
		&UserGroup{},
		&UserGroupUser{},
		&UserDept{},
		&TrustedDevice{},
		&LegalDocument{},
		&LegalVersion{},
		&LegalScene{},
		&LegalSceneItem{},
		&LegalEvent{},
		&Setting{},
		&OAuthClient{},
		&OAuthGrant{},
		&UserIdentity{},
	}
}
