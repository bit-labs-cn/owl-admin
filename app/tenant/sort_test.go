package tenant

import (
	"slices"
	"testing"

	"bit-labs.cn/owl/provider/db/pagesort"
	"bit-labs.cn/owl/provider/db/sortplugin"
	"gorm.io/gorm"
)

// Both tenants have rows. Only the selected tenant's records may participate
// in ordering, including when the old order and pagination use parameters.
func checkSortedOrders(t *testing.T, conn *gorm.DB, tenantID string, want []int64) {
	t.Helper()
	if err := conn.Use(sortplugin.Plugin{}); err != nil {
		t.Fatal(err)
	}
	ctx, err := pagesort.Result("orders", "id", "name").Bind(WithID(t.Context(), tenantID), "name", pagesort.Desc)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for index := range want {
		var rows []testOrder
		err := conn.WithContext(ctx).Raw("SELECT o.id, o.name FROM orders o WHERE o.name <> ? ORDER BY CASE WHEN o.name = ? THEN 0 ELSE 1 END, o.id LIMIT ? OFFSET ?", "missing", "second", 1, index).Scopes(pagesort.Target).Scan(&rows).Error
		if err != nil || len(rows) != 1 {
			t.Fatalf("sorted page %d = %+v, %v", index, rows, err)
		}
		got = append(got, rows[0].ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("ordered ids = %v, want %v", got, want)
	}
	var ids []int64
	idCtx, err := pagesort.Result("orders", "id", "id").Bind(ctx, "id", pagesort.Desc)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WithContext(idCtx).Model(&testOrder{}).Select("id").Group("id").Order("id").Scopes(pagesort.Target).Pluck("id", &ids).Error; err != nil || len(ids) != 2 || ids[0] <= ids[1] {
		t.Fatalf("grouped keys=%v, %v", ids, err)
	}

	var totals []struct{ Total int }
	ctx, err = pagesort.Result("orders", "name", "total").Bind(ctx, "total", pagesort.Asc)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WithContext(ctx).Table("orders o").Select("o.name, COUNT(*) AS total").Group("o.name").Scopes(pagesort.Target).Scan(&totals).Error; err != nil || len(totals) != len(want) {
		t.Fatalf("aggregates = %+v, %v", totals, err)
	}
}
