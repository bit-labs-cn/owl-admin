package tenant

import (
	"context"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
)

// NewPolicyModel loads the Casbin model used by tenant-aware admin authorization.
// Both rule types store their tenant domain in casbin_rule.v2.
func NewPolicyModel() (model.Model, error) {
	return model.NewModelFromString(`
[request_definition]
r = sub, act, dom

[policy_definition]
p = sub, act, dom

[role_definition]
g = _, _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = r.dom == p.dom && g(r.sub, p.sub, r.dom) && r.act == p.act
`)
}

// PolicyDomain returns the tenant domain required by a domain-aware enforcer.
func PolicyDomain(ctx context.Context, enforcer *casbin.SyncedEnforcer) (string, error) {
	if len(enforcer.GetModel()["r"]["r"].Tokens) != 3 {
		return "", nil
	}
	id, ok := ID(ctx)
	if !ok {
		return "", ErrMissingID
	}
	return id, nil
}
