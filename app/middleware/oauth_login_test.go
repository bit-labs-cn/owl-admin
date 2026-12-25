package middleware

import "testing"

func TestOAuthLoginContext(t *testing.T) {
	for _, path := range []string{"/oauth2/github/callback", "/oauth2/google/callback", "/api/v1/oauth/pending/example", "/api/v1/oauth/pending/send-bind-code", "/api/v1/oauth/pending/bind", "/api/v1/oauth/pending/create"} {
		if !publicTenantLogin(path) || !allowGlobalAuthRoute(path) {
			t.Errorf("%s requires the same sign-in context as password login", path)
		}
	}
	for _, path := range []string{"/api/v1/users/register", "/api/v1/oauth-grants", "/api/v1/oauth/pending/bind/extra", "/oauth2/github/login", "/oauth2/github/extra/callback", "/api/v1/users/me/identities/github"} {
		if allowGlobalAuthRoute(path) {
			t.Errorf("%s outside public sign-in scope", path)
		}
	}
}
