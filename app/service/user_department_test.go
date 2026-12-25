package service

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/datascope"
)

func TestOptionalUserDepartment(t *testing.T) {
	svc := new(UserService)
	for _, department := range []string{"", "0", " "} {
		for _, tc := range []struct {
			name    string
			ctx     context.Context
			allowed bool
		}{
			{"missing", t.Context(), false},
			{"restricted", datascope.WithScope(t.Context(), datascope.Scope{UserID: 1}), false},
			{"all", datascope.WithScope(t.Context(), datascope.Scope{Unrestricted: true}), true},
		} {
			err := svc.ensureDeptVisible(tc.ctx, department)
			if (err == nil) != tc.allowed {
				t.Errorf("%s department %q: got %v, allowed %v", tc.name, department, err, tc.allowed)
			}
		}
	}
}
