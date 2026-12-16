package subscribe

import (
	"context"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/tenant"
	contractEvent "bit-labs.cn/owl/contract/event"
	"bit-labs.cn/owl/contract/log"
	"bit-labs.cn/owl/provider/router"
	"github.com/casbin/casbin/v3"
	"github.com/spf13/cast"
)

// subscribeAssignMenuToRole 监听菜单分配给角色，把菜单权限同步成 Casbin 策略。
func subscribeAssignMenuToRole(
	bus contractEvent.EventBus,
	enforcer *casbin.SyncedEnforcer,
	menuRepo *router.MenuRepository,
	logger log.Logger,
) error {
	return bus.Subscribe(event.AssignMenuToRole, contractEvent.AsHandler(func(ctx context.Context, req *service.AssignMenuToRole) error {
		roleID := cast.ToString(req.RoleID)
		domain, err := tenant.PolicyDomain(ctx, enforcer)
		if err != nil {
			return err
		}
		permissions := menuRepo.GetPermissionsByMenuIDs(req.MenuIDs...)
		rules := make([][]string, 0, len(permissions))
		for _, permission := range permissions {
			rule := []string{roleID, permission}
			if domain != "" {
				rule = append(rule, domain)
			}
			rules = append(rules, rule)
		}
		filter := []string{roleID}
		if domain != "" {
			filter = append(filter, "", domain)
		}
		if _, err := enforcer.RemoveFilteredPolicy(0, filter...); err != nil {
			return err
		}
		if _, err := enforcer.AddPolicies(rules); err != nil {
			logger.Error("Casbin AddPolicies failed: ", err)
			return err
		}
		return nil
	}))
}
