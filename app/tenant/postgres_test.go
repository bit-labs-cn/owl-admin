package tenant

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type testOrder struct {
	Owned
	ID   int64 `gorm:"primaryKey"`
	Name string
}

func (testOrder) TableName() string { return "orders" }

type testCustomer struct {
	Owned
	ID   int64 `gorm:"primaryKey"`
	Name string
}

func (testCustomer) TableName() string { return "customers" }

type testAutoRole struct {
	Owned
	ID        int64 `gorm:"primaryKey"`
	Name      string
	DataScope int `gorm:"not null;default:0"`
}

func (testAutoRole) TableName() string { return "test_roles" }

func postgresFixture(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	dsn := os.Getenv("OWL_TENANT_TEST_DSN")
	if dsn == "" {
		t.Skip("OWL_TENANT_TEST_DSN is not set")
	}
	maintenance, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := maintenance.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	namespace := fmt.Sprintf("owl_tenant_test_%d", time.Now().UnixNano())
	execTest(t, maintenance, `CREATE SCHEMA "`+namespace+`"`)
	t.Cleanup(func() {
		execTest(t, maintenance, `DROP SCHEMA "`+namespace+`" CASCADE`)
	})
	return maintenance, namespace
}

func execTest(t *testing.T, db *gorm.DB, query string, args ...any) {
	t.Helper()
	if err := db.Exec(query, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func TestPostgresPluginScopesReadsWritesAndTransactions(t *testing.T) {
	maintenance, namespace := postgresFixture(t)
	execTest(t, maintenance, `CREATE TABLE "`+namespace+`".orders (id BIGINT PRIMARY KEY, tenant_id VARCHAR(64) NOT NULL DEFAULT '', name TEXT)`)
	execTest(t, maintenance, `CREATE TABLE "`+namespace+`".customers (id BIGINT PRIMARY KEY, tenant_id VARCHAR(64) NOT NULL DEFAULT '', name TEXT)`)
	execTest(t, maintenance, `CREATE TABLE "`+namespace+`".test_roles (id BIGSERIAL PRIMARY KEY, tenant_id VARCHAR(64) NOT NULL DEFAULT '', name TEXT, data_scope INT NOT NULL DEFAULT 0)`)
	execTest(t, maintenance, `INSERT INTO "`+namespace+`".customers VALUES (1, 't20', 'private')`)
	pool, err := maintenance.DB()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{PrepareStmt: true})
	if err != nil {
		t.Fatal(err)
	}
	rw, err := NewRewriterFromModels(namespace, []any{&testOrder{}, &testCustomer{}, &testAutoRole{}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Use(NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}
	a := runtime.WithContext(WithID(context.Background(), "t10"))
	b := runtime.WithContext(WithID(context.Background(), "t20"))

	if err := a.Create(&testOrder{ID: 1, Name: "one"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := b.Create(&[]testOrder{{ID: 2, Name: "two"}, {ID: 3, Name: "three"}}).Error; err != nil {
		t.Fatal(err)
	}
	checkSortedOrders(t, runtime, "t20", []int64{2, 3})
	for db, want := range map[*gorm.DB][]int64{a: {1}, b: {2, 3}} {
		var ids []int64
		if err := db.Model(&testOrder{}).Order("id").Pluck("id", &ids).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(ids, want) {
			t.Errorf("ids = %v; want %v", ids, want)
		}
	}
	var names []string
	if err := a.Raw(`SELECT COALESCE(c.name, o.name) FROM orders o LEFT JOIN customers c ON c.id = o.id`).Scan(&names).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"one"}) {
		t.Errorf("outer join result = %v; want [one]", names)
	}
	if err := runtime.Find(&[]testOrder{}).Error; !errors.Is(err, ErrMissingID) {
		t.Errorf("missing context error = %v; want ErrMissingID", err)
	}
	var name string
	if err := a.Raw("SELECT name FROM orders WHERE id = ?", 1).Row().Scan(&name); err != nil || name != "one" {
		t.Errorf("scoped Row scan = (%q, %v); want one", name, err)
	}
	if err := runtime.Raw("SELECT name FROM orders").Row().Scan(&name); !errors.Is(err, ErrMissingID) {
		t.Errorf("unscoped Row error = %v; want ErrMissingID", err)
	}
	if result := a.Model(&testOrder{}).Where("id = ?", 2).Update("name", "changed"); result.Error != nil || result.RowsAffected != 0 {
		t.Errorf("cross-tenant update = (%d, %v); want zero rows", result.RowsAffected, result.Error)
	}
	if result := a.Exec("DELETE FROM orders WHERE id = ?", 2); result.Error != nil || result.RowsAffected != 0 {
		t.Errorf("cross-tenant DELETE = (%d, %v); want zero rows", result.RowsAffected, result.Error)
	}
	// GORM Save 触发 ON CONFLICT DO UPDATE 时，由于 WHERE orders.tenant_id = $N 过滤，跨租户行不会被覆盖。
	if result := a.Save(&testOrder{ID: 2, Name: "changed"}); result.Error != nil || result.RowsAffected != 0 {
		t.Errorf("cross-tenant Save = (%d, %v); want zero rows", result.RowsAffected, result.Error)
	}
	var row2Name string
	if err := b.Model(&testOrder{}).Where("id = ?", 2).Pluck("name", &row2Name).Error; err != nil || row2Name != "two" {
		t.Errorf("tenant B row 2 after cross-tenant Save = (%q, %v); want two", row2Name, err)
	}
	// 新建时调用 Save（主键为 0）与读取含非零 TenantID 的记录后再次 Save（Select("*") 更新），均应成功并保持租户归属不变。
	savedOrder := &testOrder{ID: 5, Name: "saved-init"}
	if err := a.Omit("NonExistent").Save(&testOrder{ID: 6, Name: "saved-new"}).Error; err != nil {
		t.Fatalf("Save new record with primary key failed: %v", err)
	}
	if err := a.Exec(`INSERT INTO orders (id, name) VALUES (?, ?)`, savedOrder.ID, savedOrder.Name).Error; err != nil {
		t.Fatalf("insert baseline order failed: %v", err)
	}
	var loaded testOrder
	if err := a.First(&loaded, savedOrder.ID).Error; err != nil {
		t.Fatalf("load order for Save failed: %v", err)
	}
	if loaded.TenantID != "t10" {
		t.Fatalf("loaded TenantID = %q; want t10", loaded.TenantID)
	}
	loaded.Name = "saved-updated"
	if err := a.Save(&loaded).Error; err != nil {
		t.Fatalf("Save existing record with non-zero TenantID failed: %v", err)
	}
	var updatedOrder testOrder
	if err := a.First(&updatedOrder, savedOrder.ID).Error; err != nil || updatedOrder.Name != "saved-updated" || updatedOrder.TenantID != "t10" {
		t.Fatalf("reloaded order = (%+v, %v); want Name=saved-updated TenantID=t10", updatedOrder, err)
	}
	// 显式尝试写入或选择 tenant_id 时仍必须被 AST 重写器拒绝。
	if err := a.Model(&testOrder{}).Where("id = ?", 1).Update("tenant_id", "t20").Error; !errors.Is(err, ErrUnsupportedSQL) {
		t.Errorf("explicit Update(tenant_id) = %v; want ErrUnsupportedSQL", err)
	}
	if err := a.Model(&testOrder{}).Where("id = ?", 1).Updates(map[string]any{"tenant_id": "t20"}).Error; !errors.Is(err, ErrUnsupportedSQL) {
		t.Errorf("explicit Updates(map tenant_id) = %v; want ErrUnsupportedSQL", err)
	}
	if err := a.Table("orders").Create(map[string]any{"id": 9, "tenant_id": "t20", "name": "spoof"}).Error; !errors.Is(err, ErrUnsupportedSQL) {
		t.Errorf("explicit Create(map tenant_id) = %v; want ErrUnsupportedSQL", err)
	}
	if err := a.Select("tenant_id", "name").Create(&testOrder{ID: 10, Owned: Owned{TenantID: "t20"}, Name: "spoof"}).Error; !errors.Is(err, ErrUnsupportedSQL) {
		t.Errorf("explicit Select(tenant_id).Create = %v; want ErrUnsupportedSQL", err)
	}
	// 模拟 RoleRepository.Save / DeptRepository.Create：主键为 0 且含 default:'' 字段时走 Save() 新建与再次 Save() 更新。
	roleA := &testAutoRole{Name: "role-a"}
	if err := a.Omit("NonExistent").Save(roleA).Error; err != nil {
		t.Fatalf("Save zero-PK record failed: %v", err)
	}
	if roleA.ID <= 0 {
		t.Fatalf("expected generated ID > 0, got %d", roleA.ID)
	}
	roleA.Name = "role-a-v2"
	if err := a.Save(roleA).Error; err != nil {
		t.Fatalf("Save existing roleA failed: %v", err)
	}
	var reloadedRole testAutoRole
	if err := a.First(&reloadedRole, roleA.ID).Error; err != nil || reloadedRole.Name != "role-a-v2" || reloadedRole.TenantID != "t10" {
		t.Fatalf("reloaded role = (%+v, %v); want Name=role-a-v2 TenantID=t10", reloadedRole, err)
	}
	rollback := errors.New("rollback nested transaction")
	if err := a.Transaction(func(tx *gorm.DB) error {
		err := tx.Transaction(func(nested *gorm.DB) error {
			if err := nested.Create(&testOrder{ID: 4, Name: "rolled back"}).Error; err != nil {
				return err
			}
			return rollback
		})
		if !errors.Is(err, rollback) {
			return fmt.Errorf("nested transaction = %v; want %v", err, rollback)
		}
		var count int64
		if err := tx.Model(&testOrder{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 3 {
			return fmt.Errorf("tenant row count after nested rollback = %d; want 3", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureDefaultCreatesOrRestoresDefaultWhenOtherTenantsExist(t *testing.T) {
	maintenance, namespace := postgresFixture(t)
	execTest(t, maintenance, `CREATE TABLE "`+namespace+`".admin_tenant (code VARCHAR(64) PRIMARY KEY, name VARCHAR(128) NOT NULL, status INT NOT NULL DEFAULT 1, is_platform BOOLEAN NOT NULL DEFAULT FALSE, created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ, deleted_at TIMESTAMPTZ)`)
	execTest(t, maintenance, `INSERT INTO "`+namespace+`".admin_tenant (code, name, status, is_platform) VALUES ('AAA', 'AAA', 1, FALSE)`)

	pool, err := maintenance.DB()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	rw, err := NewAdminRewriter(namespace, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Use(NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}

	got, err := EnsureDefault(context.Background(), runtime, "default", "默认租户")
	if err != nil || got != "default" {
		t.Fatalf("EnsureDefault with AAA existing = (%q, %v); want (default, nil)", got, err)
	}
	var isPlat bool
	if err := runtime.Table("admin_tenant").Select("is_platform").Where("code = ?", "default").Scan(&isPlat).Error; err != nil || !isPlat {
		t.Fatalf("default is_platform = (%v, %v); want true", isPlat, err)
	}

	// Simulate soft-delete and verify EnsureDefault restores default idempotently.
	execTest(t, maintenance, `UPDATE "`+namespace+`".admin_tenant SET deleted_at = CURRENT_TIMESTAMP, status = 2 WHERE code = 'default'`)
	got, err = EnsureDefault(context.Background(), runtime, "default", "默认租户")
	if err != nil || got != "default" {
		t.Fatalf("EnsureDefault after soft-delete = (%q, %v); want (default, nil)", got, err)
	}
	var activeCount int64
	if err := runtime.Table("admin_tenant").Where("code = ? AND status = 1 AND deleted_at IS NULL", "default").Count(&activeCount).Error; err != nil || activeCount != 1 {
		t.Fatalf("restored active default count = (%d, %v); want 1", activeCount, err)
	}

	// Existing active default preserves custom name without overwriting.
	execTest(t, maintenance, `UPDATE "`+namespace+`".admin_tenant SET name = '自定义名称' WHERE code = 'default'`)
	if _, err := EnsureDefault(context.Background(), runtime, "default", "默认租户"); err != nil {
		t.Fatalf("idempotent EnsureDefault = %v", err)
	}
	var name string
	if err := runtime.Table("admin_tenant").Select("name").Where("code = ?", "default").Scan(&name).Error; err != nil || name != "自定义名称" {
		t.Fatalf("existing default name = (%q, %v); want 自定义名称", name, err)
	}
}
