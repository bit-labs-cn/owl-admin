package tenant

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func TestAnonymousDialects(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testAnonymousDB(t, sqlite.Open(":memory:")) })
	t.Run("mysql", func(t *testing.T) {
		dsn := os.Getenv("OWL_MYSQL_TEST_DSN")
		if dsn == "" {
			t.Skip("OWL_MYSQL_TEST_DSN is not set")
		}
		testAnonymousDB(t, mysql.Open(dsn))
	})
}

func testAnonymousDB(t *testing.T, dialect gorm.Dialector) {
	db, err := gorm.Open(dialect, &gorm.Config{PrepareStmt: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	tableType := "TEMPORARY "
	if dialect.Name() == "sqlite" {
		tableType = ""
	}
	execTest(t, db, "CREATE "+tableType+"TABLE orders (id BIGINT PRIMARY KEY, tenant_id VARCHAR(64) NOT NULL, name VARCHAR(64))")
	execTest(t, db, "CREATE TEMPORARY TABLE admin_tenant (code VARCHAR(64) PRIMARY KEY, name VARCHAR(128), status INT, is_platform BOOLEAN, created_at TIMESTAMP, updated_at TIMESTAMP, deleted_at TIMESTAMP NULL)")
	rw, err := NewAdminRewriter("public", []string{"orders"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Use(NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}
	if dialect.Name() == "sqlite" && !Maintenance(db).Migrator().HasTable("orders") {
		t.Fatal("orders table missing")
	}
	ctx := context.Background()
	if code, err := EnsureDefault(ctx, db, "default", "Default"); err != nil || code != "default" {
		t.Fatalf("EnsureDefault = %q, %v", code, err)
	}
	a := db.WithContext(WithID(ctx, "a"))
	b := db.WithContext(WithID(ctx, "b"))
	if err := a.Create(&[]testOrder{{ID: 1, Name: "first"}, {ID: 2, Name: "second"}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := b.Create(&testOrder{ID: 3, Name: "third"}).Error; err != nil {
		t.Fatal(err)
	}
	checkSortedOrders(t, db, "a", []int64{2, 1})
	var names []string
	if err := a.Raw("SELECT o.name FROM orders o LEFT JOIN admin_tenant t ON t.code = ? WHERE o.id = ? AND o.name <> ?", "default", 2, "other").Scan(&names).Error; err != nil || len(names) != 1 || names[0] != "second" {
		t.Fatalf("join = %v, %v", names, err)
	}
	var got []testOrder
	if err := a.Where("name <> ?", "other").Order("id").Offset(1).Limit(1).Find(&got).Error; err != nil || len(got) != 1 || got[0].ID != 2 || got[0].TenantID != "a" {
		t.Fatalf("page = %+v, %v", got, err)
	}
	if err := a.Save(&testOrder{ID: 2, Name: "updated"}).Error; err != nil {
		t.Fatal(err)
	}
	upsert := clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.Assignments(map[string]any{"name": "replaced"})}
	if err := a.Clauses(upsert).Create(&testOrder{ID: 2, Name: "other"}).Error; err != nil {
		t.Fatal(err)
	}
	var name string
	if err := a.Raw("SELECT name FROM orders WHERE id = ? AND '?' = '?'", 2).Row().Scan(&name); err != nil || name != "replaced" {
		t.Fatalf("upsert = %q, %v", name, err)
	}
	if err := a.Transaction(func(tx *gorm.DB) error {
		return tx.Transaction(func(n *gorm.DB) error { return n.Delete(&testOrder{}, 1).Error })
	}); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback")
	if err := a.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&testOrder{ID: 4, Name: "temp"}).Error; err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatalf("transaction = %v, want rollback", err)
	}
	var count int64
	if err := a.Model(&testOrder{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("count = %d, %v", count, err)
	}
}
