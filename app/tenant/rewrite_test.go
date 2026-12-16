package tenant

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func newTestRewriter(t *testing.T) *Rewriter {
	t.Helper()
	rw, err := NewRewriter("public", []string{"orders", "customers"}, []string{"catalog"})
	if err != nil {
		t.Fatal(err)
	}
	return rw
}

func TestRewriteTenantSQL(t *testing.T) {
	rw := newTestRewriter(t)
	ctx := WithID(context.Background(), "42")
	tests := []struct {
		name string
		sql  string
		args []any
		want []string
	}{
		{
			name: "existing OR and nullable join side",
			sql:  "SELECT o.id, c.name FROM orders o LEFT JOIN customers c ON c.id=o.customer_id WHERE o.n=$1 OR o.n=$2",
			args: []any{1, 2},
			want: []string{"public.orders o LEFT JOIN public.customers c ON c.id = o.customer_id AND c.tenant_id = $3", "WHERE (o.n = $1 OR o.n = $2) AND o.tenant_id = $3"},
		},
		{
			name: "CTE, UNION and correlated subquery",
			sql:  "WITH orders AS (SELECT id FROM public.orders) SELECT id FROM orders UNION ALL SELECT id FROM customers c WHERE EXISTS (SELECT 1 FROM public.orders o WHERE o.customer_id=c.id)",
			want: []string{"WITH orders AS (SELECT id FROM public.orders WHERE orders.tenant_id = $1)", "SELECT id FROM orders UNION ALL", "o.customer_id = c.id AND o.tenant_id = $1", "AND c.tenant_id = $1"},
		},
		{
			name: "update from and returning",
			sql:  "UPDATE orders AS o SET n=$1 FROM customers c WHERE c.id=o.customer_id RETURNING o.id",
			args: []any{3},
			want: []string{"UPDATE public.orders o SET n = $1 FROM public.customers c", "o.tenant_id = $2 AND c.tenant_id = $2 RETURNING o.id"},
		},
		{
			name: "delete using",
			sql:  "DELETE FROM orders o USING customers c WHERE o.customer_id=c.id",
			want: []string{"DELETE FROM public.orders o USING public.customers c", "o.tenant_id = $1 AND c.tenant_id = $1"},
		},
		{
			name: "batch insert and default values",
			sql:  "INSERT INTO orders (n) VALUES ($1), (DEFAULT), ($2) ON CONFLICT DO NOTHING RETURNING id",
			args: []any{7, 8},
			want: []string{"INSERT INTO public.orders (n, tenant_id) VALUES ($1, $3), (DEFAULT, $3), ($2, $3) ON CONFLICT DO NOTHING RETURNING id"},
		},
		{
			name: "insert on conflict do update scopes target row",
			sql:  "INSERT INTO orders (id, n) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET n = EXCLUDED.n",
			args: []any{1, 9},
			want: []string{"INSERT INTO public.orders (id, n, tenant_id) VALUES ($1, $2, $3) ON CONFLICT (id) DO UPDATE SET n = excluded.n WHERE orders.tenant_id = $3"},
		},
		{
			name: "insert select appends tenant param and filters source",
			sql:  "INSERT INTO orders (n) SELECT id FROM customers WHERE name = $1",
			args: []any{"acme"},
			want: []string{"INSERT INTO public.orders (n, tenant_id) SELECT id, $2 FROM public.customers WHERE name = $1 AND customers.tenant_id = $2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, args, err := rw.Rewrite(ctx, tt.sql, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range tt.want {
				if !strings.Contains(got, fragment) {
					t.Errorf("SQL = %q; want fragment %q", got, fragment)
				}
			}
			wantArgs := append(append([]any(nil), tt.args...), "42")
			if !reflect.DeepEqual(args, wantArgs) {
				t.Errorf("args = %#v; want %#v", args, wantArgs)
			}
		})
	}
}

func TestRewriteRejectsUnsafeStatements(t *testing.T) {
	rw := newTestRewriter(t)
	ctx := WithID(context.Background(), "42")
	for _, query := range []string{
		"SELECT * FROM other.orders",
		"SELECT * FROM unknown",
		"SELECT * FROM orders; DELETE FROM orders",
		"SELECT * INTO copied_orders FROM orders",
		"SELECT * FROM orders o FULL JOIN customers c ON c.id=o.customer_id",
		"SELECT * FROM catalog LEFT JOIN customers USING (id)",
		"SELECT * FROM orders o(tenant_id)",
		"UPDATE orders SET tenant_id=2",
		"INSERT INTO orders (tenant_id) VALUES (2)",
		"INSERT INTO orders (id) VALUES ($1) ON CONFLICT (id) DO UPDATE SET tenant_id=2",
		"TRUNCATE orders",
	} {
		t.Run(query, func(t *testing.T) {
			if _, _, err := rw.Rewrite(ctx, query, nil); !errors.Is(err, ErrUnsupportedSQL) {
				t.Errorf("Rewrite(%q) error = %v; want ErrUnsupportedSQL", query, err)
			}
		})
	}
}

func TestRewriteRequiresTenantOnlyForTenantTables(t *testing.T) {
	rw := newTestRewriter(t)
	ctx := context.Background()
	if _, _, err := rw.Rewrite(ctx, "SELECT * FROM orders", nil); !errors.Is(err, ErrMissingID) {
		t.Errorf("query without tenant error = %v; want ErrMissingID", err)
	}
	got, args, err := rw.Rewrite(ctx, "SELECT * FROM catalog", nil)
	if err != nil || got != "SELECT * FROM public.catalog" || len(args) != 0 {
		t.Errorf("platform query = (%q, %v, %v); want unscoped registered table", got, args, err)
	}
	if _, _, err := rw.Rewrite(ctx, "SELECT column_name FROM information_schema.columns WHERE table_name = $1", []any{"orders"}); err != nil {
		t.Errorf("information_schema read error = %v", err)
	}
}

func TestAdminPlatformCatalogWritePermissions(t *testing.T) {
	rw, err := NewAdminRewriter("public", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	tenantCtx := WithID(context.Background(), "12")
	for _, query := range []string{
		"UPDATE admin_setting SET value = 'changed'",
		"DELETE FROM admin_menu",
		"WITH purge AS (DELETE FROM admin_oauth_client RETURNING id) SELECT * FROM purge",
	} {
		if _, _, err := rw.Rewrite(tenantCtx, query, nil); !errors.Is(err, ErrUnsupportedSQL) {
			t.Errorf("tenant platform write %q error = %v; want ErrUnsupportedSQL", query, err)
		}
	}
	if _, _, err := rw.Rewrite(tenantCtx, "SELECT id FROM admin_menu", nil); err != nil {
		t.Errorf("platform catalog read error = %v", err)
	}

	platformCtx := WithPlatformAdmin(WithID(context.Background(), "default"))
	if _, _, err := rw.Rewrite(platformCtx, "UPDATE admin_setting SET value = 'changed'", nil); err != nil {
		t.Errorf("platform admin write error = %v", err)
	}
}

type sampleTenantModel struct {
	Owned
	ID int64
}

func (sampleTenantModel) TableName() string { return "sample_items" }

type samplePlatformModel struct {
	ID int64
}

func (samplePlatformModel) TableName() string { return "sample_catalog" }

func TestNewRewriterFromModelsClassifiesTables(t *testing.T) {
	rw, err := NewRewriterFromModels("public", []any{&sampleTenantModel{}, &samplePlatformModel{}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rw.tables["sample_items"] {
		t.Errorf("sample_items should be tenant-owned")
	}
	if owned, exists := rw.tables["sample_catalog"]; !exists || owned {
		t.Errorf("sample_catalog = (%v, %v); want (false, true)", owned, exists)
	}
}

func TestAdminUserMembershipScopeAndGlobalLookup(t *testing.T) {
	rw, err := NewAdminRewriter("public", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	tenantCtx := WithID(context.Background(), "7")

	got, args, err := rw.Rewrite(tenantCtx, "SELECT id, username FROM admin_user u WHERE u.username = $1 OR u.email = $2", []any{"alice", "a@b.com"})
	if err != nil {
		t.Fatal(err)
	}
	wantSub := "WHERE (u.username = $1 OR u.email = $2) AND EXISTS (SELECT 1 FROM public.admin_tenant_user _owl_tu WHERE _owl_tu.user_id = u.id AND _owl_tu.tenant_id = $3 AND _owl_tu.status = 1 AND _owl_tu.deleted_at IS NULL)"
	if !strings.Contains(got, wantSub) || len(args) != 3 || args[2] != "7" {
		t.Errorf("admin_user scoped query = (%q, %#v); want fragment %q", got, args, wantSub)
	}

	upd, updArgs, err := rw.Rewrite(tenantCtx, "UPDATE admin_user SET nickname = $1 WHERE id = $2", []any{"Ali", 9})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(upd, "EXISTS (SELECT 1 FROM public.admin_tenant_user _owl_tu WHERE _owl_tu.user_id = admin_user.id AND _owl_tu.tenant_id = $3") || len(updArgs) != 3 {
		t.Errorf("admin_user scoped update = (%q, %#v)", upd, updArgs)
	}

	globalCtx := WithGlobalUser(context.Background())
	globalSQL, globalArgs, err := rw.Rewrite(globalCtx, "SELECT id FROM admin_user WHERE username = $1", []any{"alice"})
	if err != nil || globalSQL != "SELECT id FROM public.admin_user WHERE username = $1" || len(globalArgs) != 1 {
		t.Errorf("global admin_user lookup = (%q, %#v, %v)", globalSQL, globalArgs, err)
	}

	if _, _, err := rw.Rewrite(globalCtx, "INSERT INTO admin_tenant_user (user_id) VALUES ($1)", []any{1}); !errors.Is(err, ErrMissingID) {
		t.Errorf("write to admin_tenant_user without tenant ID = %v; want ErrMissingID", err)
	}

	// 全局查找成员（tenantID="" 且 WithGlobalUser）可跨租户查询 admin_tenant_user；一旦绑定了具体租户，即使保留 WithGlobalUser（JOIN admin_user 所需），admin_tenant_user 仍强制隔离。
	crossSQL, crossArgs, err := rw.Rewrite(globalCtx, "SELECT tenant_id FROM admin_tenant_user WHERE user_id = $1", []any{1})
	if err != nil || crossSQL != "SELECT tenant_id FROM public.admin_tenant_user WHERE user_id = $1" || len(crossArgs) != 1 {
		t.Errorf("cross-tenant admin_tenant_user lookup = (%q, %#v, %v)", crossSQL, crossArgs, err)
	}
	scopedMemberCtx := WithGlobalUser(WithID(context.Background(), "AAA"))
	scopedMemberSQL, scopedMemberArgs, err := rw.Rewrite(scopedMemberCtx, "SELECT tu.id, u.username FROM admin_tenant_user tu JOIN admin_user u ON u.id = tu.user_id WHERE tu.deleted_at IS NULL", nil)
	if err != nil || !strings.Contains(scopedMemberSQL, "tu.tenant_id = $1") || len(scopedMemberArgs) != 1 || scopedMemberArgs[0] != "AAA" {
		t.Errorf("scoped ListMembers query = (%q, %#v, %v); want tu.tenant_id = $1 with AAA", scopedMemberSQL, scopedMemberArgs, err)
	}

	// 平台管理员在平台全局态（TenantID=0）下写审计日志记 tenant_id=0，且可全局查看审计日志，但业务表仍拒绝。
	platformCtx := WithPlatformAdmin(context.Background())
	auditInsSQL, auditInsArgs, err := rw.Rewrite(platformCtx, "INSERT INTO admin_operation_log (path) VALUES ($1)", []any{"/api/v1/tenants"})
	if err != nil || auditInsSQL != "INSERT INTO public.admin_operation_log (path, tenant_id) VALUES ($1, $2)" || len(auditInsArgs) != 2 || auditInsArgs[1] != "" {
		t.Errorf("platform audit INSERT = (%q, %#v, %v)", auditInsSQL, auditInsArgs, err)
	}
	auditSelSQL, auditSelArgs, err := rw.Rewrite(platformCtx, "SELECT id FROM admin_login_log WHERE user_id = $1", []any{1})
	if err != nil || auditSelSQL != "SELECT id FROM public.admin_login_log WHERE user_id = $1" || len(auditSelArgs) != 1 {
		t.Errorf("platform audit SELECT = (%q, %#v, %v)", auditSelSQL, auditSelArgs, err)
	}
	if _, _, err := rw.Rewrite(platformCtx, "SELECT id FROM admin_role", nil); !errors.Is(err, ErrMissingID) {
		t.Errorf("platform global business SELECT without tenant ID = %v; want ErrMissingID", err)
	}
	if _, _, err := rw.Rewrite(tenantCtx, "INSERT INTO admin_tenant_manager (user_id, tenant_code) VALUES ($1, $2)", []any{1, "default"}); !errors.Is(err, ErrUnsupportedSQL) {
		t.Errorf("tenant write to admin_tenant_manager = %v; want ErrUnsupportedSQL", err)
	}
	if _, _, err := rw.Rewrite(platformCtx, "INSERT INTO admin_tenant_manager (user_id, tenant_code) VALUES ($1, $2)", []any{1, "default"}); err != nil {
		t.Errorf("platform write to admin_tenant_manager error = %v", err)
	}
}
