package datascope_test

import (
	"context"
	"strings"
	"testing"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	notificationmodel "bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// fixture 造三个部门和三个用户：dev1 在研发部，devSub1 在研发一组，market1 在市场部。
type fixture struct {
	db      *gorm.DB
	dev     model.Dept
	devSub  model.Dept
	market  model.Dept
	dev1    model.User
	devSub1 model.User
	market1 model.User
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatal(err)
	}

	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&model.User{}, &model.Dept{}, &model.LoginLog{}, &notificationmodel.NotifyMessage{}, &notificationmodel.NotifyRecipient{}); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Use(datascope.NewPlugin(datascope.NewRegistry())); err != nil {
		t.Fatal(err)
	}

	f := &fixture{db: gdb}
	f.dev = model.Dept{Name: "研发"}
	f.market = model.Dept{Name: "市场"}
	for _, dept := range []*model.Dept{&f.dev, &f.market} {
		if err := gdb.Create(dept).Error; err != nil {
			t.Fatal(err)
		}
	}
	f.devSub = model.Dept{Name: "研发一组", ParentId: int(f.dev.ID)}
	if err := gdb.Create(&f.devSub).Error; err != nil {
		t.Fatal(err)
	}

	f.dev1 = model.User{Username: "dev1", Depts: []model.Dept{f.dev}}
	f.devSub1 = model.User{Username: "devsub1", Depts: []model.Dept{f.devSub}}
	f.market1 = model.User{Username: "market1", Depts: []model.Dept{f.market}}
	for _, user := range []*model.User{&f.dev1, &f.devSub1, &f.market1} {
		if err := gdb.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// scopeCtx 直接构造数据范围，不依赖角色解析，专注验证插件行为。
func scopeCtx(scope datascope.Scope) context.Context {
	return datascope.WithScope(context.Background(), scope)
}

func TestPluginFiltersSelect(t *testing.T) {
	f := newFixture(t)
	ctx := scopeCtx(datascope.Scope{UserID: f.dev1.ID, DeptIDs: []uint{f.dev.ID}, IncludeSelf: true})

	var users []model.User
	if err := f.db.WithContext(ctx).Model(&model.User{}).Order("id asc").Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	got := map[uint]struct{}{}
	for _, user := range users {
		got[user.ID] = struct{}{}
	}
	if _, ok := got[f.dev1.ID]; !ok {
		t.Fatal("本人应始终可见")
	}
	if _, ok := got[f.market1.ID]; ok {
		t.Fatal("范围外部门的用户不应出现")
	}
	if _, ok := got[f.devSub1.ID]; ok {
		t.Fatal("未包含下级时子部门用户不应出现")
	}
	if len(got) != 1 {
		t.Fatalf("可见用户=%v，期望只有本人", got)
	}
}

func TestPluginDeniesEmptyScope(t *testing.T) {
	f := newFixture(t)
	// 既没有部门范围也没有本人可见，插件注入恒假条件，不能退化成查全表。
	ctx := scopeCtx(datascope.Scope{})

	var users []model.User
	if err := f.db.WithContext(ctx).Model(&model.User{}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 0 {
		t.Fatalf("空范围应查不到数据，got %d", len(users))
	}
}

func TestPluginSkipsWithoutScope(t *testing.T) {
	f := newFixture(t)
	var users []model.User
	if err := f.db.WithContext(context.Background()).Model(&model.User{}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 3 {
		t.Fatalf("没有范围时插件不应介入，got %d", len(users))
	}
}

// 已登录但没有范围，说明 DataScope 中间件漏挂：必须拒绝，不能退化成查全表。
func TestPluginDeniesAuthenticatedWithoutScope(t *testing.T) {
	f := newFixture(t)
	ctx := context.WithValue(context.Background(), datascope.ContextKeyUserID, f.dev1.ID)

	var users []model.User
	if err := f.db.WithContext(ctx).Model(&model.User{}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 0 {
		t.Fatalf("漏挂范围中间件时应查不到数据，got %d", len(users))
	}

	res := f.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", f.dev1.ID).Update("nickname", "hacked")
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if res.RowsAffected != 0 {
		t.Fatalf("漏挂范围中间件时更新也应被拦住，rows=%d", res.RowsAffected)
	}
}

// 显式绕过优先于「已登录必须带范围」，登录与唯一性校验这类内部查询照常。
func TestPluginAuthenticatedBypass(t *testing.T) {
	f := newFixture(t)
	ctx := context.WithValue(context.Background(), datascope.ContextKeyUserID, f.dev1.ID)

	var users []model.User
	if err := f.db.WithContext(datascope.WithBypass(ctx)).Model(&model.User{}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 3 {
		t.Fatalf("绕过时应看到全部，got %d", len(users))
	}
}

func TestPluginSkipsUnrestricted(t *testing.T) {
	f := newFixture(t)
	ctx := scopeCtx(datascope.Scope{Unrestricted: true})
	var users []model.User
	if err := f.db.WithContext(ctx).Model(&model.User{}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 3 {
		t.Fatalf("不限制时应看到全部，got %d", len(users))
	}
}

func TestPluginBypass(t *testing.T) {
	f := newFixture(t)
	ctx := scopeCtx(datascope.Scope{UserID: f.dev1.ID, DeptIDs: []uint{f.dev.ID}, IncludeSelf: true})
	bypassCtx := datascope.WithBypass(ctx)

	var users []model.User
	if err := f.db.WithContext(bypassCtx).Model(&model.User{}).Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 3 {
		t.Fatalf("绕过范围应看到全部，got %d", len(users))
	}
}

func TestPluginFiltersUpdateAndDelete(t *testing.T) {
	f := newFixture(t)
	ctx := scopeCtx(datascope.Scope{UserID: f.dev1.ID, DeptIDs: []uint{f.dev.ID}, IncludeSelf: true})

	res := f.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", f.market1.ID).Update("nickname", "hacked")
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if res.RowsAffected != 0 {
		t.Fatalf("范围外用户的更新应被拦住，rows=%d", res.RowsAffected)
	}

	res = f.db.WithContext(ctx).Where("id = ?", f.market1.ID).Delete(&model.User{})
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if res.RowsAffected != 0 {
		t.Fatalf("范围外用户的删除应被拦住，rows=%d", res.RowsAffected)
	}

	var market model.User
	if err := f.db.WithContext(datascope.WithBypass(context.Background())).
		Where("id = ?", f.market1.ID).First(&market).Error; err != nil {
		t.Fatalf("范围外用户应仍然存在: %v", err)
	}

	res = f.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", f.dev1.ID).Update("nickname", "me")
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if res.RowsAffected != 1 {
		t.Fatalf("本人应可更新，rows=%d", res.RowsAffected)
	}
}

func TestPluginFiltersAliasTable(t *testing.T) {
	f := newFixture(t)

	rows := []notificationmodel.NotifyMessage{
		{Title: "dev", SenderID: f.dev1.ID},
		{Title: "market", SenderID: f.market1.ID},
	}
	for n := range rows {
		if err := f.db.WithContext(context.Background()).Create(&rows[n]).Error; err != nil {
			t.Fatal(err)
		}
	}

	ctx := scopeCtx(datascope.Scope{UserID: f.dev1.ID, DeptIDs: []uint{f.dev.ID}, IncludeSelf: true})
	var list []notificationmodel.NotifyMessage
	if err := f.db.WithContext(ctx).Table("notification_message m").Order("m.id asc").Find(&list).Error; err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].SenderID != f.dev1.ID {
		t.Fatalf("别名主表应按 sender_id 过滤，got %+v", list)
	}
}

func TestPluginDeptPolicyKeepsOwnDept(t *testing.T) {
	f := newFixture(t)
	// 仅本人范围没有部门，插件应仍让用户看到自己的部门，否则个人资料里的部门会消失。
	ctx := scopeCtx(datascope.Scope{UserID: f.dev1.ID, IncludeSelf: true, OwnDeptIDs: []uint{f.dev.ID}})

	var depts []model.Dept
	if err := f.db.WithContext(ctx).Model(&model.Dept{}).Order("id asc").Find(&depts).Error; err != nil {
		t.Fatal(err)
	}
	if len(depts) != 1 || depts[0].ID != f.dev.ID {
		t.Fatalf("只应看到自己的部门，got %+v", depts)
	}
}

// dryRunSQL 用指定方言构建 SQL，但不连数据库。
func dryRunSQL(t *testing.T, dialector gorm.Dialector, ctx context.Context) string {
	t.Helper()
	gdb, err := gorm.Open(dialector, &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
		DisableAutomaticPing:                     true,
		DryRun:                                   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Use(datascope.NewPlugin(datascope.NewRegistry())); err != nil {
		t.Fatal(err)
	}

	var users []model.User
	tx := gdb.WithContext(ctx).Model(&model.User{}).Where("nickname = ?", "x").Find(&users)
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	return tx.Statement.SQL.String()
}

// normalizeSQL 去掉方言差异的引号，方便断言同一段结构。
func normalizeSQL(sql string) string {
	sql = strings.ReplaceAll(sql, "`", "")
	sql = strings.ReplaceAll(sql, "\"", "")
	return sql
}

func TestPluginDryRunDialects(t *testing.T) {
	ctx := scopeCtx(datascope.Scope{UserID: 7, DeptIDs: []uint{2, 3}})

	dialects := map[string]gorm.Dialector{
		"mysql":    mysql.New(mysql.Config{DSN: "user:pass@tcp(127.0.0.1:3306)/db", SkipInitializeWithVersion: true}),
		"postgres": postgres.New(postgres.Config{DSN: "host=127.0.0.1 user=u dbname=d sslmode=disable"}),
		"sqlite":   sqlite.Open("file:dryrun?mode=memory&cache=shared"),
	}

	for name, dialector := range dialects {
		t.Run(name, func(t *testing.T) {
			sql := normalizeSQL(dryRunSQL(t, dialector, ctx))
			if !strings.Contains(sql, "admin_user.id =") {
				t.Fatalf("用户条件缺失: %s", sql)
			}
			if !strings.Contains(sql, "IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN") {
				t.Fatalf("部门子查询缺失: %s", sql)
			}
			if !strings.Contains(sql, "nickname =") {
				t.Fatalf("业务条件应保留: %s", sql)
			}
		})
	}
}

func TestPluginDryRunUnrestricted(t *testing.T) {
	ctx := scopeCtx(datascope.Scope{Unrestricted: true})
	sql := normalizeSQL(dryRunSQL(t, sqlite.Open("file:dryrun2?mode=memory&cache=shared"), ctx))
	if strings.Contains(sql, "admin_user_dept") {
		t.Fatalf("不限制时不应注入部门条件: %s", sql)
	}
}
