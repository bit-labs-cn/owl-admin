package v1

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

func setupOAuthTestEnv(t *testing.T) (*gin.Engine, *service.OAuthClientService, *service.OAuthServerService, *model.User) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatalf("init snowflake: %v", err)
	}

	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	if err := tx.AutoMigrate(&model.User{}, &model.OAuthClient{}, &model.OAuthGrant{}, &model.UserIdentity{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	user := &model.User{
		Username: "alice",
		Nickname: "Alice",
		Email:    "alice@bit-labs.cn",
		Phone:    "13800138000",
		Status:   1,
	}
	if err := tx.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	clientRepo := repository.NewOAuthClientRepository(tx)
	grantRepo := repository.NewOAuthGrantRepository(tx)
	userRepo := repository.NewUserRepository(tx)
	clientSvc := service.NewOAuthClientService(clientRepo)
	store := service.NewMemoryOAuthStore()
	grantSvc := service.NewOAuthGrantService(grantRepo, clientRepo, userRepo, nil, store)
	jwtSvc := jwt.NewJWTService(jwt.JWTOptions{
		SigningKey: "test-signing-key-32-bytes-minimum!",
		Expire:     3600,
		Issuer:     "",
	})
	serverSvc := service.NewOAuthServerService(clientRepo, clientSvc, userRepo, store, jwtSvc)
	serverSvc.SetGrantService(grantSvc)
	clientSvc.SetGrantService(grantSvc)
	serverHandle := NewOAuthServerHandle(serverSvc, nil)

	r := gin.New()
	r.GET("/.well-known/openid-configuration", serverHandle.Discovery)
	g := r.Group("/api/v1/oauth")
	{
		g.GET("/authorize", serverHandle.Authorize)
		g.POST("/authorize", serverHandle.AuthorizeConfirm)
		g.GET("/switch-account", serverHandle.SwitchAccount)
		g.POST("/token", serverHandle.Token)
		g.GET("/userinfo", serverHandle.UserInfo)
		g.POST("/revoke", serverHandle.Revoke)
	}

	return r, clientSvc, serverSvc, user
}

func TestOAuth2_StandardFlow_WithGolangXOAuth2(t *testing.T) {
	engine, clientSvc, serverSvc, user := setupOAuthTestEnv(t)
	srv := httptest.NewServer(engine)
	defer srv.Close()

	callbackURL := "http://client.local/callback"
	client, plainSecret, err := clientSvc.Create(context.Background(), &service.CreateOAuthClientReq{
		Name:         "OWL Forum",
		ClientType:   model.OAuthClientTypeConfidential,
		RedirectURIs: []string{callbackURL},
		SkipConsent:  true,
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	// 1. 验证 OIDC Discovery 端点
	discResp, err := http.Get(srv.URL + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatalf("get discovery: %v", err)
	}
	defer discResp.Body.Close()
	if discResp.StatusCode != http.StatusOK {
		t.Fatalf("discovery status=%d", discResp.StatusCode)
	}
	var disc map[string]any
	if err := json.NewDecoder(discResp.Body).Decode(&disc); err != nil {
		t.Fatalf("decode discovery: %v", err)
	}
	if disc["token_endpoint"] != srv.URL+"/api/v1/oauth/token" {
		t.Fatalf("unexpected token_endpoint: %v", disc["token_endpoint"])
	}

	// 2. 创建 IdP 全局 SSO 会话
	sid, err := serverSvc.CreateSSOSession(context.Background(), user.ID, "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("create sso session: %v", err)
	}

	// 3. 使用标准 golang.org/x/oauth2 发起 PKCE S256 授权请求
	conf := &oauth2.Config{
		ClientID:     client.ClientID,
		ClientSecret: plainSecret,
		RedirectURL:  callbackURL,
		Scopes:       []string{"openid", "profile", "email"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  srv.URL + "/api/v1/oauth/authorize",
			TokenURL: srv.URL + "/api/v1/oauth/token",
		},
	}
	verifier := oauth2.GenerateVerifier()
	authURL := conf.AuthCodeURL("xyz-state", oauth2.S256ChallengeOption(verifier))

	noRedirectClient := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	authReq, _ := http.NewRequest(http.MethodGet, authURL, nil)
	authReq.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
	authResp, err := noRedirectClient.Do(authReq)
	if err != nil {
		t.Fatalf("authorize request: %v", err)
	}
	defer authResp.Body.Close()
	if authResp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 redirect, got %d", authResp.StatusCode)
	}
	loc, err := url.Parse(authResp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if loc.Query().Get("state") != "xyz-state" {
		t.Fatalf("state mismatch: %s", loc.Query().Get("state"))
	}
	code := loc.Query().Get("code")
	if code == "" {
		t.Fatal("missing authorization code")
	}

	// 4. 使用标准 golang.org/x/oauth2 Exchange 换取 Token（含 PKCE code_verifier）
	tok, err := conf.Exchange(context.Background(), code, oauth2.VerifierOption(verifier))
	if err != nil {
		t.Fatalf("oauth2 exchange: %v", err)
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" || tok.TokenType != "Bearer" {
		t.Fatalf("unexpected token response: %+v", tok)
	}
	if idTok, ok := tok.Extra("id_token").(string); !ok || idTok == "" {
		t.Fatal("expected id_token for openid scope")
	}

	// 5. 验证授权码一次性消费（重放攻击必须失败）
	if _, err := conf.Exchange(context.Background(), code, oauth2.VerifierOption(verifier)); err == nil {
		t.Fatal("expected replay exchange to fail")
	}

	// 6. 使用 AccessToken 调用标准 UserInfo 端点
	uiReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/oauth/userinfo", nil)
	uiReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	uiResp, err := http.DefaultClient.Do(uiReq)
	if err != nil {
		t.Fatalf("userinfo request: %v", err)
	}
	defer uiResp.Body.Close()
	if uiResp.StatusCode != http.StatusOK {
		t.Fatalf("userinfo status=%d", uiResp.StatusCode)
	}
	var claims map[string]any
	if err := json.NewDecoder(uiResp.Body).Decode(&claims); err != nil {
		t.Fatalf("decode userinfo: %v", err)
	}
	if claims["preferred_username"] != "alice" || claims["email"] != "alice@bit-labs.cn" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if _, hasPhone := claims["phone_number"]; hasPhone {
		t.Fatal("phone_number should not be returned when phone scope was not granted")
	}

	// 7. 验证 RFC 7009 Revoke 撤销 AccessToken 后 UserInfo 返回 401 + WWW-Authenticate
	revokeForm := url.Values{
		"token":           {tok.AccessToken},
		"token_type_hint": {"access_token"},
	}
	revReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/oauth/revoke", strings.NewReader(revokeForm.Encode()))
	revReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	revReq.SetBasicAuth(client.ClientID, plainSecret)
	revResp, err := http.DefaultClient.Do(revReq)
	if err != nil {
		t.Fatalf("revoke request: %v", err)
	}
	revResp.Body.Close()
	if revResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from revoke, got %d", revResp.StatusCode)
	}

	uiReq2, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/oauth/userinfo", nil)
	uiReq2.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	uiResp2, err := http.DefaultClient.Do(uiReq2)
	if err != nil {
		t.Fatalf("userinfo after revoke: %v", err)
	}
	defer uiResp2.Body.Close()
	if uiResp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoke, got %d", uiResp2.StatusCode)
	}
	if !strings.Contains(uiResp2.Header.Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("missing WWW-Authenticate Bearer header: %s", uiResp2.Header.Get("WWW-Authenticate"))
	}
}

func TestOAuth2_InvalidRedirectURI_MustNotRedirect(t *testing.T) {
	engine, clientSvc, _, _ := setupOAuthTestEnv(t)
	srv := httptest.NewServer(engine)
	defer srv.Close()

	client, _, err := clientSvc.Create(context.Background(), &service.CreateOAuthClientReq{
		Name:         "Evil Test",
		ClientType:   model.OAuthClientTypeConfidential,
		RedirectURIs: []string{"https://app.example.com/callback"},
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	u := srv.URL + "/api/v1/oauth/authorize?response_type=code&client_id=" + client.ClientID + "&redirect_uri=" + url.QueryEscape("https://evil.example.com/steal")
	resp, err := noRedirect.Get(u)
	if err != nil {
		t.Fatalf("get authorize: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 400 direct error without redirect, got %d body=%s", resp.StatusCode, string(body))
	}
}

func TestUserIdentity_MultiLoginBinding(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatalf("init snowflake: %v", err)
	}
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := tx.AutoMigrate(&model.User{}, &model.UserIdentity{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	userRepo := repository.NewUserRepository(tx)
	idRepo := repository.NewUserIdentityRepository(tx)
	idSvc := service.NewUserIdentityService(idRepo, userRepo)
	ctx := context.Background()

	// 1. 首次使用 GitHub 登录，创建统一用户
	u1, err := idSvc.ResolveOrBindOnLogin(ctx, "github", "gh-1001", "bit_dev", "BitDev", "dev@bit-labs.cn", "", "{}", "pwd")
	if err != nil {
		t.Fatalf("github login: %v", err)
	}
	// 2. 同一用户绑定 Gitee 和 Google
	if err := idSvc.BindIdentity(ctx, u1.ID, "gitee", "gt-2002", "dev@bit-labs.cn", "BitDev", "", "{}"); err != nil {
		t.Fatalf("bind gitee: %v", err)
	}
	if err := idSvc.BindIdentity(ctx, u1.ID, "google", "gg-3003", "dev@bit-labs.cn", "BitDev", "", "{}"); err != nil {
		t.Fatalf("bind google: %v", err)
	}

	// 3. 用 Gitee 或 Google 登录时，必须解析到同一个 user_id
	uFromGitee, err := idSvc.ResolveOrBindOnLogin(ctx, "gitee", "gt-2002", "ignored", "ignored", "", "", "{}", "pwd")
	if err != nil || uFromGitee.ID != u1.ID {
		t.Fatalf("expected same user_id=%d from gitee, got=%v err=%v", u1.ID, uFromGitee, err)
	}
	uFromGoogle, err := idSvc.ResolveOrBindOnLogin(ctx, "google", "gg-3003", "ignored", "ignored", "", "", "{}", "pwd")
	if err != nil || uFromGoogle.ID != u1.ID {
		t.Fatalf("expected same user_id=%d from google, got=%v err=%v", u1.ID, uFromGoogle, err)
	}

	list, err := idSvc.ListByUserID(ctx, u1.ID)
	if err != nil || len(list) != 3 {
		t.Fatalf("expected 3 bound identities, got %d err=%v", len(list), err)
	}
}

func TestOAuth2_ConsentPageShowsUserInfoAndSwitchAccount(t *testing.T) {
	engine, clientSvc, serverSvc, user := setupOAuthTestEnv(t)
	srv := httptest.NewServer(engine)
	defer srv.Close()

	callbackURL := "http://client.local/callback"
	client, _, err := clientSvc.Create(context.Background(), &service.CreateOAuthClientReq{
		Name:         "CICD",
		ClientType:   model.OAuthClientTypeConfidential,
		RedirectURIs: []string{callbackURL},
		SkipConsent:  false,
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	sid, err := serverSvc.CreateSSOSession(context.Background(), user.ID, "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("create sso session: %v", err)
	}

	authURL := srv.URL + "/api/v1/oauth/authorize?response_type=code&client_id=" + client.ClientID +
		"&redirect_uri=" + url.QueryEscape(callbackURL) +
		"&scope=" + url.QueryEscape("openid profile email phone") +
		"&state=s1"
	req, _ := http.NewRequest(http.MethodGet, authURL, nil)
	req.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get authorize: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 consent page, got %d", resp.StatusCode)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	body := string(bodyBytes)
	for _, want := range []string{"Alice", "@alice", "alice@bit-labs.cn", "CICD", "/api/v1/oauth/switch-account"} {
		if !strings.Contains(body, want) {
			t.Fatalf("consent page missing %q", want)
		}
	}
}

func TestOAuth2_UnauthenticatedRedirectsToSSOSiteAndSwitchAccount(t *testing.T) {
	t.Setenv("OWL_SSO_LOGIN_URL", "http://192.168.0.9:3001/login")
	engine, clientSvc, serverSvc, user := setupOAuthTestEnv(t)
	srv := httptest.NewServer(engine)
	defer srv.Close()

	callbackURL := "http://client.local/callback"
	client, _, err := clientSvc.Create(context.Background(), &service.CreateOAuthClientReq{
		Name:         "CICD",
		ClientType:   model.OAuthClientTypeConfidential,
		RedirectURIs: []string{callbackURL},
		SkipConsent:  false,
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	authURL := srv.URL + "/api/v1/oauth/authorize?response_type=code&client_id=" + client.ClientID +
		"&redirect_uri=" + url.QueryEscape(callbackURL) + "&scope=openid"
	resp, err := noRedirect.Get(authURL)
	if err != nil {
		t.Fatalf("get authorize: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 redirect, got %d", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if loc.Host != "192.168.0.9:3001" || loc.Path != "/login" {
		t.Fatalf("unexpected login redirect: %s", loc.String())
	}
	redirParam := loc.Query().Get("redirect")
	if !strings.HasPrefix(redirParam, srv.URL+"/api/v1/oauth/authorize") {
		t.Fatalf("expected full redirect back to authorize, got %q", redirParam)
	}

	// SwitchAccount clears session cookie and redirects to sso-site login
	sid, err := serverSvc.CreateSSOSession(context.Background(), user.ID, "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("create sso session: %v", err)
	}
	swReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/oauth/switch-account?redirect="+url.QueryEscape("/api/v1/oauth/authorize?client_id="+client.ClientID), nil)
	swReq.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
	swResp, err := noRedirect.Do(swReq)
	if err != nil {
		t.Fatalf("switch-account: %v", err)
	}
	swResp.Body.Close()
	if swResp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 from switch-account, got %d", swResp.StatusCode)
	}
	if _, err := serverSvc.GetSSOSession(context.Background(), sid); err == nil {
		t.Fatal("expected sso session to be deleted on switch-account")
	}
}

func TestOAuth2_GrantRecord_ConsentRemember_And_Revoke(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatalf("init snowflake: %v", err)
	}
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := tx.AutoMigrate(&model.User{}, &model.OAuthClient{}, &model.OAuthGrant{}, &model.UserIdentity{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	user := &model.User{Username: "bob", Nickname: "Bob", Email: "bob@bit-labs.cn", Status: 1}
	if err := tx.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	clientRepo := repository.NewOAuthClientRepository(tx)
	grantRepo := repository.NewOAuthGrantRepository(tx)
	userRepo := repository.NewUserRepository(tx)
	clientSvc := service.NewOAuthClientService(clientRepo)
	store := service.NewMemoryOAuthStore()
	grantSvc := service.NewOAuthGrantService(grantRepo, clientRepo, userRepo, nil, store)
	jwtSvc := jwt.NewJWTService(jwt.JWTOptions{SigningKey: "test-signing-key-32-bytes-minimum!", Expire: 3600})
	serverSvc := service.NewOAuthServerService(clientRepo, clientSvc, userRepo, store, jwtSvc)
	serverSvc.SetGrantService(grantSvc)
	clientSvc.SetGrantService(grantSvc)

	serverHandle := NewOAuthServerHandle(serverSvc, nil)
	r := gin.New()
	g := r.Group("/api/v1/oauth")
	g.GET("/authorize", serverHandle.Authorize)
	g.POST("/authorize", serverHandle.AuthorizeConfirm)
	g.POST("/token", serverHandle.Token)
	g.GET("/userinfo", serverHandle.UserInfo)

	srv := httptest.NewServer(r)
	defer srv.Close()

	callbackURL := srv.URL + "/cb"
	client, plainSecret, err := clientSvc.Create(context.Background(), &service.CreateOAuthClientReq{
		Name:         "GrantApp",
		ClientType:   model.OAuthClientTypeConfidential,
		RedirectURIs: []string{callbackURL},
		SkipConsent:  false,
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	sid, err := serverSvc.CreateSSOSession(context.Background(), user.ID, "127.0.0.1", "ua-test")
	if err != nil {
		t.Fatalf("create sso session: %v", err)
	}
	sessions, err := grantSvc.ListSSOSessions(context.Background(), 0)
	if err != nil || len(sessions) != 1 || sessions[0].Username != "bob" {
		t.Fatalf("expected 1 active sso session for bob, got %+v, err=%v", sessions, err)
	}

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 1. First authorize -> renders consent page (200 HTML)
	authURL := srv.URL + "/api/v1/oauth/authorize?response_type=code&client_id=" + client.ClientID +
		"&redirect_uri=" + url.QueryEscape(callbackURL) + "&scope=openid+profile+offline_access&state=st1"
	req1, _ := http.NewRequest(http.MethodGet, authURL, nil)
	req1.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
	resp1, err := noRedirect.Do(req1)
	if err != nil {
		t.Fatalf("get authorize 1: %v", err)
	}
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 consent page on first authorize, got %d", resp1.StatusCode)
	}

	// 2. Confirm consent -> 302 with code & creates OAuthGrant
	form := url.Values{
		"response_type": {"code"},
		"client_id":     {client.ClientID},
		"redirect_uri":  {callbackURL},
		"scope":         {"openid profile offline_access"},
		"state":         {"st1"},
		"decision":      {"allow"},
	}
	req2, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/oauth/authorize", strings.NewReader(form.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
	resp2, err := noRedirect.Do(req2)
	if err != nil {
		t.Fatalf("post authorize: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 after consent, got %d", resp2.StatusCode)
	}
	loc2, _ := url.Parse(resp2.Header.Get("Location"))
	code := loc2.Query().Get("code")
	if code == "" {
		t.Fatal("expected authorization code")
	}

	// 3. Exchange code -> access_token + refresh_token
	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {callbackURL},
		"client_id":     {client.ClientID},
		"client_secret": {plainSecret},
	}
	tokResp, err := http.PostForm(srv.URL+"/api/v1/oauth/token", tokenForm)
	if err != nil {
		t.Fatalf("post token: %v", err)
	}
	defer tokResp.Body.Close()
	var tokPayload service.TokenResponse
	if err := json.NewDecoder(tokResp.Body).Decode(&tokPayload); err != nil {
		t.Fatalf("decode token: %v", err)
	}
	if tokPayload.AccessToken == "" || tokPayload.RefreshToken == "" {
		t.Fatalf("expected access and refresh token, got %+v", tokPayload)
	}

	// 4. Subsequent authorize with subset scope -> auto-skips consent (302)
	req3, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/oauth/authorize?response_type=code&client_id="+client.ClientID+
		"&redirect_uri="+url.QueryEscape(callbackURL)+"&scope=openid+profile", nil)
	req3.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
	resp3, err := noRedirect.Do(req3)
	if err != nil {
		t.Fatalf("get authorize 2: %v", err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 auto-consent on remembered grant, got %d", resp3.StatusCode)
	}

	// 5. Verify grant record exists & revoke it
	total, grants, err := grantSvc.Retrieve(context.Background(), &service.OAuthGrantQuery{ClientID: client.ClientID})
	if err != nil || total != 1 || len(grants) != 1 {
		t.Fatalf("expected 1 grant record, got total=%d, err=%v", total, err)
	}
	if err := grantSvc.RevokeGrant(context.Background(), grants[0].ID, user.ID, "test revoke"); err != nil {
		t.Fatalf("revoke grant: %v", err)
	}

	// 6. AccessToken should now be rejected at /userinfo
	uiReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/oauth/userinfo", nil)
	uiReq.Header.Set("Authorization", "Bearer "+tokPayload.AccessToken)
	uiResp, err := http.DefaultClient.Do(uiReq)
	if err != nil {
		t.Fatalf("get userinfo: %v", err)
	}
	uiResp.Body.Close()
	if uiResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on userinfo after grant revocation, got %d", uiResp.StatusCode)
	}

	// 7. RefreshToken should now be rejected at /token
	rtResp, err := http.PostForm(srv.URL+"/api/v1/oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokPayload.RefreshToken},
		"client_id":     {client.ClientID},
		"client_secret": {plainSecret},
	})
	if err != nil {
		t.Fatalf("post refresh token: %v", err)
	}
	rtResp.Body.Close()
	if rtResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid_grant on refresh after revocation, got %d", rtResp.StatusCode)
	}

	// 8. Authorize again -> consent page should reappear (200)
	req4, _ := http.NewRequest(http.MethodGet, authURL, nil)
	req4.AddCookie(&http.Cookie{Name: service.SSOSessionCookieName, Value: sid})
	resp4, err := noRedirect.Do(req4)
	if err != nil {
		t.Fatalf("get authorize after revoke: %v", err)
	}
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 consent page after revocation, got %d", resp4.StatusCode)
	}
}
