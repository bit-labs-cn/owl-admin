package middleware

import "testing"

func TestIdentityManagementRequiresTenant(t *testing.T) {
	for _, path := range []string{"/api/v1/oauth-clients", "/api/v1/oauth-clients/1/reset-secret", "/api/v1/oauth-grants/1/revoke", "/api/v1/sso-sessions", "/api/v1/sso-sessions/revoke-all"} {
		for _, method := range []string{"GET", "POST", "DELETE", "PUT"} {
			if platformRoute(path, method) || platformModeAllowedRoute(path, method) {
				t.Errorf("%s %s must require a tenant", method, path)
			}
		}
	}
}
