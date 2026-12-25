package v1

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/ssocookie"
	"bit-labs.cn/owl-admin/app/tenant"
	"github.com/gin-gonic/gin"
)

func TestBrowserAccountSelection(t *testing.T) {
	bob := &model.User{Username: "bob", Nickname: "Bob", Email: "bob@example.invalid", Phone: "13800138001", Status: model.UserStatusEnabled}
	disabled := &model.User{Username: "disabled", Email: "disabled@example.invalid", Phone: "13800138002", Status: model.UserStatusDisabled}
	engine, clients, svc, alice := setupOAuthTestEnv(t, bob, disabled)
	ctx := t.Context()
	const callback = "http://client.local/callback"
	client, secret, err := clients.Create(ctx, &service.CreateOAuthClientReq{Name: "Picker", RedirectURIs: []string{callback}, SkipConsent: true})
	if err != nil {
		t.Fatal(err)
	}
	var cookies []*http.Cookie
	add := func(user *model.User, tid string) string {
		sid, err := svc.CreateSSOSession(tenant.WithID(ctx, tid), user.ID, "127.0.0.1", "test")
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "https://idp.test/", nil)
		ssocookie.Set(c, svc, tid, user.ID, sid, 0)
		for _, cookie := range rec.Result().Cookies() {
			if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatal("incorrect cookie attributes")
			}
			if cookie.Name != service.SSOSessionCookieName {
				cookies = append(cookies, cookie)
			}
		}
		return sid
	}
	aliceSID := add(alice, "")
	bobSID := add(bob, "")
	add(disabled, "")
	add(alice, "other")
	active := &http.Cookie{Name: service.SSOSessionCookieName, Value: aliceSID}
	cookies = append(cookies, active)
	target := "/api/v1/oauth/authorize?response_type=code&scope=openid&client_id=" + client.ClientID + "&redirect_uri=" + url.QueryEscape(callback) + "&state=pick"
	request := func(path, choice string) *httptest.ResponseRecorder {
		method := http.MethodGet
		if choice != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(url.Values{"choice": {choice}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, r)
		return out
	}
	h := &UserHandle{oauthSvc: svc}
	engine.GET("/api/v1/users/login/accounts", h.LoginAccounts)
	direct := request("/api/v1/users/login/accounts", "")
	if direct.Code != http.StatusOK || strings.Count(direct.Body.String(), `"choice"`) != 2 || strings.Contains(direct.Body.String(), aliceSID) || strings.Contains(direct.Body.String(), "disabled") {
		t.Fatal("direct login must only list the two eligible accounts")
	}
	page := request(target, "")
	body := page.Body.String()
	choices := regexp.MustCompile(`name="choice" value="([^"]+)"`).FindAllStringSubmatch(body, -1)
	if page.Code != 200 || len(choices) != 2 || !strings.Contains(body, "@alice") || !strings.Contains(body, "@bob") || strings.Contains(body, aliceSID) || strings.Contains(body, bobSID) || strings.Contains(body, "disabled@") {
		t.Fatal("expected exactly two valid accounts without session identifiers")
	}
	silent := request(target+"&prompt=none", "")
	if !strings.Contains(silent.Header().Get("Location"), "account_selection_required") {
		t.Fatal("silent login must not succeed")
	}
	if request(target+"&prompt=consent", choices[1][1]).Code != 401 {
		t.Fatal("authorization parameters changed")
	}
	selected := request(target, choices[1][1])
	location, err := url.Parse(selected.Header().Get("Location"))
	if err != nil || selected.Code != 302 || location.Query().Get("state") != "pick" {
		t.Fatalf("selection status %d", selected.Code)
	}
	token, oauthErr := svc.ExchangeToken(ctx, "http://example.com", &service.TokenRequest{GrantType: "authorization_code", Code: location.Query().Get("code"), ClientID: client.ClientID, ClientSecret: secret, RedirectURI: callback})
	if oauthErr != nil {
		t.Fatal(oauthErr.Code)
	}
	claims, err := svc.ParseAccessToken(ctx, token.AccessToken)
	if err != nil || claims.Subject != strconv.FormatUint(uint64(bob.ID), 10) {
		t.Fatal("wrong account after token exchange")
	}
	// 即使当前 Cookie 已切到 Bob，Alice 的已认证退出也只能结束 Alice 的会话。
	active.Value = bobSID
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/users/me/logout", nil)
	for _, cookie := range cookies {
		c.Request.AddCookie(cookie)
	}
	c.Set("user", alice)
	h.LogoutAccount(c)
	if _, err := svc.GetSSOSession(ctx, aliceSID); err == nil {
		t.Fatal("Alice still online")
	}
	if _, err := svc.GetSSOSession(ctx, bobSID); err != nil {
		t.Fatal("Bob logged out unexpectedly")
	}
	if request(target, choices[0][1]).Code != http.StatusUnauthorized {
		t.Fatal("revoked choice must expire")
	}
	single := request(target, "")
	if single.Code != 200 || strings.Contains(single.Body.String(), "@alice") || !strings.Contains(single.Body.String(), "@bob") {
		t.Fatal("single account must still be selected")
	}
}

func TestForceLoginReturnsToPicker(t *testing.T) {
	engine, clients, svc, user := setupOAuthTestEnv(t)
	ctx := t.Context()
	const callback = "http://client.local/callback"
	client, _, err := clients.Create(ctx, &service.CreateOAuthClientReq{Name: "Fresh", RedirectURIs: []string{callback}, SkipConsent: true})
	if err != nil {
		t.Fatal(err)
	}
	visit := func(path string) *httptest.ResponseRecorder {
		sid, err := svc.CreateSSOSession(ctx, user.ID, "127.0.0.1", "test")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, req)
		return out
	}
	for _, param := range []string{"prompt=login", "max_age=0"} {
		path := "/api/v1/oauth/authorize?response_type=code&scope=openid&client_id=" + client.ClientID + "&redirect_uri=" + url.QueryEscape(callback) + "&state=repeat&" + param
		login := visit(path)
		location, err := url.Parse(login.Header().Get("Location"))
		if err != nil || login.Code != http.StatusFound || location.Query().Get("switch") != "1" {
			t.Fatalf("missing explicit login for %s", param)
		}
		back := visit(location.Query().Get("redirect"))
		if back.Code != http.StatusOK || !strings.Contains(back.Body.String(), "选择账号") {
			t.Fatalf("login loop for %s", param)
		}
	}
}
