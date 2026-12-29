// Package sorttest exercises real paginated handlers without starting an HTTP server.
package sorttest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/db/pagesort"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Check runs both sort directions for each advertised key. It also checks
// that the page scope is consumed exactly once per request.
func Check(t *testing.T, db *gorm.DB, handlers map[string]gin.HandlerFunc) {
	t.Helper()
	var statements int
	observe := func(tx *gorm.DB) {
		if _, ok := pagesort.Selected(tx); ok {
			statements++
		}
	}
	if err := db.Callback().Query().After("gorm:query").Register("test:sort", observe); err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Row().After("gorm:row").Register("test:sort", observe); err != nil {
		t.Fatal(err)
	}
	for name, handler := range handlers {
		t.Run(name, func(t *testing.T) {
			type response struct {
				Success        bool
				Total          int
				SortableFields []string
				Data           struct{ List []map[string]any }
			}
			load := func(field, dir string, page, size int) response {
				t.Helper()
				params := url.Values{"page": {fmt.Sprint(page)}, "pageSize": {fmt.Sprint(size)}}
				if name == "versions" {
					params.Set("documentId", "1")
				}
				if field != "" {
					params.Set("sortField", field)
					params.Set("sortOrder", dir)
				}
				ctx := tenant.WithID(t.Context(), "qa")
				req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/?"+params.Encode(), nil)
				if name == "login" || name == "operation" {
					payload, err := json.Marshal(map[string]any{"page": page, "pageSize": size, "sortField": field, "sortOrder": dir})
					if err != nil {
						t.Fatal(err)
					}
					req = httptest.NewRequestWithContext(ctx, http.MethodPost, "/", bytes.NewReader(payload))
					req.Header.Set("Content-Type", "application/json")
				}
				out := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(out)
				c.Request = req
				c.Set("user_id", uint(7))
				statements = 0
				handler(c)
				var result response
				if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil || out.Code != http.StatusOK || !result.Success {
					t.Fatalf("%s %s: HTTP %d %s (%v)", field, dir, out.Code, out.Body.String(), err)
				}
				if field != "" && statements != 1 {
					t.Fatalf("%s %s: got %d marked statements, want 1", field, dir, statements)
				}
				return result
			}
			baseline := load("", "", 1, 20)
			if len(baseline.SortableFields) == 0 || baseline.Total < 2 || baseline.Total != len(baseline.Data.List) {
				t.Fatalf("invalid fixture or missing fields: %+v", baseline)
			}
			empty := load("", "", 99, 20)
			if len(empty.Data.List) != 0 || !slices.Equal(empty.SortableFields, baseline.SortableFields) {
				t.Fatalf("empty page metadata: %+v", empty)
			}
			for _, field := range baseline.SortableFields {
				for _, dir := range []string{"asc", "desc"} {
					res := load(field, dir, 1, 20)
					if !slices.Equal(res.SortableFields, baseline.SortableFields) || res.Total != baseline.Total || len(res.Data.List) != res.Total {
						t.Fatalf("%s %s changed results: %+v", field, dir, res)
					}
					// The fixtures use increasing dates/names and a deliberately reversed channel count.
					if name == "users" && field == "createdAt" || name == "tenants" && field == "name" || name == "managers" && field == "username" {
						key := field
						if name == "users" {
							key = "nickname"
						}
						first := "a"
						if dir == "desc" {
							first = "b"
						}
						if res.Data.List[0][key] != first {
							t.Fatalf("%s %s: first %s=%v, want %v", field, dir, key, res.Data.List[0][key], first)
						}
					}
					if name == "delivery" && field == "channelCount" {
						first := float64(1)
						if dir == "desc" {
							first = 2
						}
						if res.Data.List[0][field] != first {
							t.Fatalf("%s %s: first=%v, want %v", field, dir, res.Data.List[0][field], first)
						}
					}
					for i, row := range res.Data.List {
						if !slices.ContainsFunc(baseline.Data.List, func(item map[string]any) bool { return reflect.DeepEqual(item, row) }) {
							t.Fatalf("%s %s changed result set", field, dir)
						}
						page := load(field, dir, i+1, 1)
						if len(page.Data.List) != 1 || !reflect.DeepEqual(page.Data.List[0], row) {
							t.Fatalf("%s %s page %d: got %+v, want %+v", field, dir, i+1, page.Data.List, row)
						}
					}
				}
			}
			if got := load("", "", 1, 20); !reflect.DeepEqual(baseline, got) {
				t.Fatalf("default order changed: %+v", got)
			}
			t.Logf("verified %d fields: %v", len(baseline.SortableFields), baseline.SortableFields)
		})
	}
}
