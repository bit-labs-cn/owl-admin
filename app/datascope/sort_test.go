package datascope_test

import (
	"testing"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/db/pagesort"
	"bit-labs.cn/owl/provider/db/sortplugin"
)

func TestResultSortRespectsDataScope(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Use(sortplugin.Plugin{}); err != nil {
		t.Fatal(err)
	}
	list := pagesort.Model[model.User]("username")
	allowed := datascope.Scope{UserID: f.dev1.ID, IncludeSelf: true, DeptIDs: []uint{f.dev.ID, f.devSub.ID}}
	for _, scope := range []datascope.Scope{allowed, {}} {
		ctx, err := list.Bind(scopeCtx(scope), "username", pagesort.Desc)
		if err != nil {
			t.Fatal(err)
		}
		var users []model.User
		if err := f.db.WithContext(ctx).Model(&model.User{}).Scopes(db.Paginate(1, 10)).Find(&users).Error; err != nil {
			t.Fatal(err)
		}
		if len(scope.DeptIDs) == 0 {
			if len(users) != 0 {
				t.Fatalf("empty scope returned %d users", len(users))
			}
			continue
		}
		if len(users) != 2 || users[0].ID != f.devSub1.ID || users[1].ID != f.dev1.ID {
			t.Fatalf("expected only the two visible users in descending order, got %d", len(users))
		}
	}
}
