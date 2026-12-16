package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type UserRepositoryInterface interface {
	FindById(id any) (*model.User, error)
	// Unique 用于唯一性判断：当存在与 (username, source, source_id) 匹配的其他记录时返回 true。
	// id > 0 时会排除自身（id != ?），用于 update 场景。source_id 为空时与本地账号、邮箱注册一致。
	Unique(id uint, username string, source string, sourceID string) bool
	Save(user *model.User) error
	// SaveBatch 在同一事务中批量保存用户及其角色/部门关联。
	SaveBatch(users []*model.User) error
	// FindVisibleIDs 批量校验并返回当前上下文可见的用户 ID。
	FindVisibleIDs(ids []uint) ([]uint, error)
	// ReplaceRoles 仅替换指定用户的角色关联，不改写用户主表或部门/用户组关联。
	ReplaceRoles(userIDs []uint, roleIDs []uint) error
	// ReplaceDept 仅替换指定用户的归属部门关联，不改写用户主表或角色/用户组关联。
	ReplaceDept(userIDs []uint, deptID uint) error
	// ExistingUsernames 返回 (username, source) 已存在的用户名集合。
	ExistingUsernames(usernames []string, source string) (map[string]struct{}, error)
	// UpdateStatusByIDs 按 ID 列表批量更新状态。
	UpdateStatusByIDs(ids []uint, status int) error
	Delete(ids ...any) error
	Retrieve(page, pageSize int, fn func(db *gorm.DB)) (count int64, list []model.User, err error)
	GetByName(name string) (model.User, error)
	GetByEmail(email string) (model.User, error)
	GetByPhone(phone string) (model.User, error)
	CountByEmail(email string) (int64, error)
	CountByPhone(phone string) (int64, error)
	UniqueByEmail(id uint, email string) bool
	UniqueByPhone(id uint, phone string) bool
	GetByNameAndThirdProvider(name string, provider string, sourceID string) (model.User, error)
	// UpdateSourceRaw 写入第三方登录带回的原始用户资料。
	UpdateSourceRaw(id uint, raw string) error
	// UpdateAuthColumn 以全局用户上下文仅更新单个认证字段，不触发租户关联表替换。
	UpdateAuthColumn(id uint, column string, value any) error
	// ListSources 按 source 分组，返回已经出现过的来源。空字符串表示本地用户。
	ListSources() ([]string, error)
	contract.WithContext[UserRepositoryInterface]
}

var _ UserRepositoryInterface = (*UserRepository)(nil)

type UserRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.User]
}

func NewUserRepository(tx *gorm.DB) UserRepositoryInterface {
	return &UserRepository{
		db:             tx,
		BaseRepository: db.NewBaseRepository[model.User](tx),
	}
}

func (i *UserRepository) WithContext(ctx context.Context) UserRepositoryInterface {
	// 返回副本而不是原地改 db：仓储在容器里是单例，原地改会让并发请求互相覆盖上下文。
	cloned := *i
	cloned.db = i.db.WithContext(ctx)
	cloned.ctx = ctx
	cloned.BaseRepository.WithContext(ctx)
	return &cloned
}

// bypass 返回跳过数据范围的查询句柄：身份查询仍受当前租户或全局用户上下文控制。
func (i *UserRepository) bypass() *gorm.DB {
	return i.db.WithContext(datascope.WithBypass(i.ctx))
}

// globalBypass 返回全局用户维度的跳过句柄，用于全库账号唯一性校验。
func (i *UserRepository) globalBypass() *gorm.DB {
	return i.db.WithContext(tenant.WithGlobalUser(datascope.WithBypass(i.ctx)))
}

func (i *UserRepository) Save(user *model.User) error {
	return i.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Roles", "Groups", "Depts", "Menus").Save(user).Error; err != nil {
			return err
		}
		if tenant.IsGlobalUser(i.ctx) {
			return nil
		}
		if _, hasTenant := tenant.ID(i.ctx); hasTenant {
			var existing model.TenantUser
			err := tx.Where("user_id = ?", user.ID).First(&existing).Error
			if err == gorm.ErrRecordNotFound {
				if err := tx.Create(&model.TenantUser{
					UserID: user.ID,
					Status: model.TenantStatusEnabled,
				}).Error; err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
		}
		if err := db.ReplaceJoinTable(tx, user, "Roles", user.Roles); err != nil {
			return err
		}
		if err := db.ReplaceJoinTable(tx, user, "Groups", user.Groups); err != nil {
			return err
		}
		return db.ReplaceJoinTable(tx, user, "Depts", user.Depts)
	})
}

func (i *UserRepository) SaveBatch(users []*model.User) error {
	if len(users) == 0 {
		return nil
	}

	return i.db.Transaction(func(tx *gorm.DB) error {
		repo := &UserRepository{
			db:             tx,
			ctx:            i.ctx,
			BaseRepository: db.NewBaseRepository[model.User](tx),
		}
		for _, user := range users {
			if err := repo.Save(user); err != nil {
				return err
			}
		}

		return nil
	})
}

func (i *UserRepository) ExistingUsernames(usernames []string, source string) (map[string]struct{}, error) {
	out := map[string]struct{}{}
	if len(usernames) == 0 {
		return out, nil
	}
	var found []string
	err := i.globalBypass().Model(&model.User{}).
		Where("username IN ? AND source = ?", usernames, source).
		Pluck("username", &found).Error
	if err != nil {
		return nil, err
	}
	for _, name := range found {
		out[name] = struct{}{}
	}
	return out, nil
}

func (i *UserRepository) UpdateStatusByIDs(ids []uint, status int) error {
	if len(ids) == 0 {
		return nil
	}
	return i.db.Model(&model.User{}).Where("id IN ?", ids).Update("status", status).Error
}

func (i *UserRepository) scopedDB() *gorm.DB {
	if i.ctx != nil {
		return i.db.WithContext(i.ctx)
	}
	return i.db
}

func (i *UserRepository) FindVisibleIDs(ids []uint) ([]uint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var found []uint
	err := i.scopedDB().Model(&model.User{}).Where("id IN ?", ids).Pluck("id", &found).Error
	return found, err
}

func (i *UserRepository) ReplaceRoles(userIDs []uint, roleIDs []uint) error {
	if len(userIDs) == 0 {
		return nil
	}
	return i.scopedDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id IN ?", userIDs).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		if len(roleIDs) == 0 {
			return nil
		}
		rows := make([]model.UserRole, 0, len(userIDs)*len(roleIDs))
		for _, uid := range userIDs {
			for _, rid := range roleIDs {
				rows = append(rows, model.UserRole{UserID: uid, RoleID: rid})
			}
		}
		return tx.Create(&rows).Error
	})
}

func (i *UserRepository) ReplaceDept(userIDs []uint, deptID uint) error {
	if len(userIDs) == 0 {
		return nil
	}
	return i.scopedDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id IN ?", userIDs).Delete(&model.UserDept{}).Error; err != nil {
			return err
		}
		if deptID == 0 {
			return nil
		}
		rows := make([]model.UserDept, 0, len(userIDs))
		for _, uid := range userIDs {
			rows = append(rows, model.UserDept{UserID: uid, DeptID: deptID})
		}
		return tx.Create(&rows).Error
	})
}

func (i *UserRepository) Unique(id uint, username string, source string, sourceID string) bool {
	base := i.BaseRepository
	base.WithContext(tenant.WithGlobalUser(i.ctx))
	_, exists := base.Unique(id, func(db *gorm.DB) {
		db.Where("username", username).Where("source", source).Where("source_id", sourceID)
	})
	return exists
}
func (i *UserRepository) skipTenantPreloads() bool {
	_, hasTenant := tenant.ID(i.ctx)
	return !hasTenant && tenant.IsGlobalUser(i.ctx)
}

func (i *UserRepository) FindById(id any) (*model.User, error) {
	var user model.User
	if i.skipTenantPreloads() {
		err := i.globalBypass().Where("id = ?", id).First(&user).Error
		return &user, err
	}
	err := i.db.Where("id = ?", id).Preload("Roles").Preload("Groups").Preload("Depts").First(&user).Error
	return &user, err
}
func (i *UserRepository) GetByName(name string) (model.User, error) {
	var user model.User
	if i.skipTenantPreloads() {
		err := i.globalBypass().Where("username = ?", name).Omit("Avatar").First(&user).Error
		return user, err
	}
	err := i.bypass().Where("username = ?", name).Preload("Roles").Omit("Avatar").Preload("Depts").First(&user).Error
	return user, err
}

func (i *UserRepository) GetByEmail(email string) (model.User, error) {
	var user model.User
	if i.skipTenantPreloads() {
		err := i.globalBypass().Where("email = ?", email).First(&user).Error
		return user, err
	}
	err := i.bypass().Where("email = ?", email).Preload("Roles").Preload("Depts").First(&user).Error
	return user, err
}

func (i *UserRepository) UniqueByEmail(id uint, email string) bool {
	if email == "" {
		return false
	}
	base := i.BaseRepository
	base.WithContext(tenant.WithGlobalUser(i.ctx))
	_, exists := base.Unique(id, func(db *gorm.DB) {
		db.Where("email = ?", email)
	})
	return exists
}

func (i *UserRepository) UniqueByPhone(id uint, phone string) bool {
	if phone == "" {
		return false
	}
	base := i.BaseRepository
	base.WithContext(tenant.WithGlobalUser(i.ctx))
	_, exists := base.Unique(id, func(db *gorm.DB) {
		db.Where("phone = ?", phone)
	})
	return exists
}

func (i *UserRepository) GetByNameAndThirdProvider(name string, provider string, sourceID string) (model.User, error) {
	var user model.User
	if i.skipTenantPreloads() {
		err := i.globalBypass().Where("username = ?", name).Where("source = ?", provider).Where("source_id = ?", sourceID).First(&user).Error
		return user, err
	}
	err := i.bypass().Where("username = ?", name).Where("source = ?", provider).Where("source_id = ?", sourceID).Preload("Roles").First(&user).Error
	return user, err
}

func (i *UserRepository) UpdateSourceRaw(id uint, raw string) error {
	return i.db.Model(&model.User{}).Where("id = ?", id).Update("source_raw", raw).Error
}

func (i *UserRepository) UpdateAuthColumn(id uint, column string, value any) error {
	return i.db.WithContext(tenant.WithGlobalUser(i.ctx)).
		Model(&model.User{}).
		Where("id = ?", id).
		Update(column, value).Error
}

func (i *UserRepository) ListSources() ([]string, error) {
	type sourceRow struct {
		Source string `gorm:"column:source"`
	}
	var rows []sourceRow
	err := i.globalBypass().Model(&model.User{}).
		Select("COALESCE(source, '') AS source").
		Group("COALESCE(source, '')").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(rows))
	for _, row := range rows {
		sources = append(sources, row.Source)
	}
	return sources, nil
}

func (i *UserRepository) GetByPhone(phone string) (model.User, error) {
	var user model.User
	if i.skipTenantPreloads() {
		err := i.globalBypass().Where("phone = ?", phone).First(&user).Error
		return user, err
	}
	err := i.bypass().Where("phone = ?", phone).Preload("Roles").First(&user).Error
	return user, err
}

func (i *UserRepository) CountByEmail(email string) (int64, error) {
	var count int64
	err := i.globalBypass().Model(&model.User{}).Where("email = ?", email).Count(&count).Error
	return count, err
}

func (i *UserRepository) CountByPhone(phone string) (int64, error) {
	var count int64
	err := i.globalBypass().Model(&model.User{}).Where("phone = ?", phone).Count(&count).Error
	return count, err
}

func (i *UserRepository) Delete(ids ...any) error {
	if len(ids) == 0 {
		return nil
	}
	return i.db.Transaction(func(tx *gorm.DB) error {
		if _, hasTenant := tenant.ID(i.ctx); hasTenant {
			if err := tx.Where("user_id IN ?", ids).Delete(&model.TenantUser{}).Error; err != nil {
				return err
			}
			for _, join := range []any{&model.UserRole{}, &model.UserDept{}, &model.UserMenu{}, &model.UserGroupUser{}} {
				if err := tx.Where("user_id IN ?", ids).Delete(join).Error; err != nil {
					return err
				}
			}
			return nil
		}
		if tenant.Maintenance(tx).Migrator().HasTable(&model.UserIdentity{}) {
			if err := tx.Unscoped().Where("user_id IN ?", ids).Delete(&model.UserIdentity{}).Error; err != nil {
				return err
			}
		}
		base := db.NewBaseRepository[model.User](tx)
		return base.Delete(ids...)
	})
}
