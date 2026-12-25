package oauth2

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/ssocookie"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
	socketio "github.com/googollee/go-socket.io"
)

type oauthReturnEntry struct {
	returnBase string
	mode       string
	expiresAt  time.Time
}

type Handle struct {
	app            foundation.Application
	catalog        *Catalog
	userSvc        *service.UserService
	sio            *socketio.Server
	jwtSvc         *jwt.JWTService
	identitySvc    *service.UserIdentityService
	oauthServerSvc *service.OAuthServerService
	pendingSvc     *service.OAuthPendingService
	returnTargets  sync.Map
}

func (h *Handle) SetIdentityServices(
	idSvc *service.UserIdentityService,
	ssoSvc *service.OAuthServerService,
	pendingSvc *service.OAuthPendingService,
) {
	h.identitySvc = idSvc
	h.oauthServerSvc = ssoSvc
	h.pendingSvc = pendingSvc
}

func (i *Handle) ModuleName() (en string, zh string) {
	return "oauth", "oauth"
}

var _ router.Handler = (*Handle)(nil)

func NewOauthHandle(
	app foundation.Application,
	catalog *Catalog,
	userService *service.UserService,
	sio *socketio.Server,
	jwtSvc *jwt.JWTService) *Handle {
	return &Handle{
		app:     app,
		catalog: catalog,
		userSvc: userService,
		sio:     sio,
		jwtSvc:  jwtSvc,
	}
}

// @Summary		已启用的第三方登录
// @Description	返回已启用提供方的标识和显示名称，供登录页展示
// @Tags			OAuth认证
// @Produce		json
// @Success		200	{object}	router.Resp	"操作成功"
// @Router			/oauth2/providers [GET]
func (i *Handle) Providers(c *gin.Context) {
	router.Success(c, i.catalog.List())
}

// @Summary		第三方登录
// @Description	通过第三方平台（GitHub、Google、Gitee、owl-oauth）进行 OAuth 登录
// @Tags			OAuth认证
// @Produce		json
// @Param			provider	path	string	true	"第三方平台"	Enums(github,google,gitee,owl)
// @Param			state		query	string	false	"状态参数"
// @Success		302			"重定向到第三方授权页面"
// @Failure		400			{object}	router.Resp	"参数错误"
// @Router			/oauth2/{provider}/login [GET]
const (
	oauthReturnCookieName = "owl_oauth_return"
	oauthModeCookieName   = "owl_oauth_mode"
)

func sanitizeReturnBase(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return "/"
	}
	if strings.HasPrefix(val, "/") && !strings.HasPrefix(val, "//") {
		return val
	}
	if u, err := url.Parse(val); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return strings.SplitN(val, "#", 2)[0]
	}
	return "/"
}

func buildReturnPrefix(returnBase, mode string) string {
	base := sanitizeReturnBase(returnBase)
	if mode == "history" {
		if base == "/" {
			return "/"
		}
		return strings.TrimRight(base, "/") + "/"
	}
	return base + "#/"
}

func popOAuthReturnPrefix(c *gin.Context) string {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	raw, err := c.Cookie(oauthReturnCookieName)
	if err == nil && raw != "" {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(oauthReturnCookieName, "", -1, "/", "", secure, true)
	}
	mode, mErr := c.Cookie(oauthModeCookieName)
	if mErr == nil && mode != "" {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(oauthModeCookieName, "", -1, "/", "", secure, true)
	}
	return buildReturnPrefix(raw, mode)
}

func (i *Handle) saveReturnTarget(c *gin.Context, state, ret, mode string) {
	if ret == "" && mode == "" {
		return
	}
	if state != "" {
		i.returnTargets.Store(state, oauthReturnEntry{
			returnBase: sanitizeReturnBase(ret),
			mode:       mode,
			expiresAt:  time.Now().Add(10 * time.Minute),
		})
	}
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	if ret != "" {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(oauthReturnCookieName, sanitizeReturnBase(ret), 300, "/", "", secure, true)
	}
	if mode == "history" || mode == "hash" {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(oauthModeCookieName, mode, 300, "/", "", secure, true)
	}
}

func (i *Handle) popOAuthReturnPrefix(c *gin.Context, state string) string {
	cookiePrefix := popOAuthReturnPrefix(c)
	if state != "" {
		if raw, ok := i.returnTargets.LoadAndDelete(state); ok {
			if entry, ok := raw.(oauthReturnEntry); ok && time.Now().Before(entry.expiresAt) {
				return buildReturnPrefix(entry.returnBase, entry.mode)
			}
		}
	}
	return cookiePrefix
}

func (i *Handle) Login(c *gin.Context) {
	p := i.catalog.Find(c.Param("provider"))
	if p == nil {
		c.JSON(http.StatusBadRequest, router.Resp{Success: false, Msg: "Unsupported provider"})
		return
	}
	state := c.Query("state")
	ret := strings.TrimSpace(c.Query("redirect"))
	mode := strings.TrimSpace(c.Query("mode"))
	i.saveReturnTarget(c, state, ret, mode)
	c.Redirect(http.StatusTemporaryRedirect, p.AuthCodeURL(state))
}

// @Summary		第三方授权回调
// @Description	处理第三方平台的 OAuth 授权回调，完成用户登录
// @Tags			OAuth认证
// @Produce		json
// @Param			provider	path		string		true	"第三方平台"	Enums(github,google,gitee,owl)
// @Param			code		query		string		true	"授权码"
// @Param			state		query		string		false	"状态参数"
// @Success		200			{string}	string		"登录成功页面"
// @Failure		400			{object}	router.Resp	"参数错误"
// @Failure		500			{object}	router.Resp	"服务器内部错误"
// @Router			/oauth2/{provider}/callback [GET]
func (i *Handle) Callback(c *gin.Context) {
	returnBase := i.popOAuthReturnPrefix(c, c.Query("state"))
	if strings.TrimSpace(c.Query("error")) == "access_denied" {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, renderAccessDenied(returnBase))
		return
	}

	provider := c.Param("provider")
	p := i.catalog.Find(provider)
	if p == nil {
		c.JSON(http.StatusBadRequest, router.Resp{Success: false, Msg: "Unsupported provider"})
		return
	}

	id, err := p.Identity(c.Request.Context(), c.Query("code"))
	if err != nil {
		msg := "Failed to get user info"
		if errors.Is(err, ErrExchange) {
			msg = "Token exchange failed"
		}
		c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: msg, Data: err.Error()})
		return
	}

	password, err := randomPassword()
	if err != nil {
		c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: err.Error()})
		return
	}

	state := c.Query("state")

	// 已登录用户发起的第三方账号绑定流程（state 以 "bind:" 开头）
	if i.identitySvc != nil && i.oauthServerSvc != nil && strings.HasPrefix(state, "bind:") {
		if sid, cErr := c.Cookie(service.SSOSessionCookieName); cErr == nil {
			if sess, sErr := i.oauthServerSvc.GetSSOSession(c.Request.Context(), sid); sErr == nil {
				if err := i.identitySvc.BindIdentity(c.Request.Context(), sess.UserID, provider, id.SourceID, id.Email, id.NickName, "", id.Raw); err != nil {
					c.JSON(http.StatusBadRequest, router.Resp{Success: false, Msg: err.Error()})
					return
				}
				c.Header("Content-Type", "text/html; charset=utf-8")
				c.String(http.StatusOK, renderLoginSuccess("", state, returnBase))
				return
			}
		}
	}

	var accessToken string
	var resolvedUserID uint
	var resolvedTenant string
	if i.identitySvc != nil {
		u, rErr := i.identitySvc.FindExistingBinding(c.Request.Context(), provider, id.SourceID)
		if rErr == nil && u != nil {
			login, lErr := i.userSvc.CompleteLogin(c.Request.Context(), u, true, &service.LoginContext{
				IP:        c.ClientIP(),
				UserAgent: c.GetHeader("User-Agent"),
			}, "")
			if lErr != nil {
				c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: lErr.Error()})
				return
			}
			if login.MFARequired {
				c.Header("Content-Type", "text/html; charset=utf-8")
				c.String(http.StatusOK, renderMFAChallenge(login.MFATicket, state, returnBase))
				return
			}
			accessToken = login.AccessToken
			if login.User != nil {
				resolvedUserID = login.ID
				resolvedTenant = login.TenantID
			}
		} else if i.pendingSvc != nil {
			pendingToken, pErr := i.pendingSvc.CreatePending(
				c.Request.Context(),
				provider,
				p.DisplayName(),
				id.SourceID,
				id.Username,
				id.NickName,
				id.Email,
				id.Phone,
				id.Raw,
			)
			if pErr != nil {
				c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: pErr.Error()})
				return
			}
			c.Header("Content-Type", "text/html; charset=utf-8")
			c.String(http.StatusOK, renderPendingCallback(pendingToken, state, returnBase))
			return
		} else {
			u, rErr := i.identitySvc.ResolveOrBindOnLogin(c.Request.Context(), provider, id.SourceID, id.Username, id.NickName, id.Email, "", id.Raw, password)
			if rErr != nil {
				c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: rErr.Error()})
				return
			}
			tok, tErr := i.jwtSvc.GenerateToken(u)
			if tErr != nil {
				c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: tErr.Error()})
				return
			}
			accessToken = tok
			resolvedUserID = u.ID
		}
	} else {
		createUser := &service.CreateUserReq{
			UserBatchFields: service.UserBatchFields{
				Username: id.Username,
				NickName: id.NickName,
				Email:    id.Email,
				Phone:    id.Phone,
				Remark:   id.Remark,
				Status:   model.UserStatusEnabled,
				Sex:      model.UserSexUnknown,
				Source:   provider,
				SourceID: id.SourceID,
			},
			Password:  password,
			SourceRaw: id.Raw,
		}
		err = i.userSvc.CreateUser(c.Request.Context(), createUser)
		if err != nil {
			var bizErr *errContract.BizError
			if errors.As(err, &bizErr) && bizErr.Code == service.CodeUserExists {
				// 用户已存在：忽略错误，继续进行第三方登录流程。
			} else {
				c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: err.Error()})
				return
			}
		}

		generateToken, err := i.userSvc.LoginByThirdParty(c.Request.Context(), createUser.Username, provider, createUser.SourceID, id.Raw)
		if err != nil {
			c.JSON(http.StatusInternalServerError, router.Resp{Success: false, Msg: err.Error()})
			return
		}
		if generateToken.MFARequired {
			c.Header("Content-Type", "text/html; charset=utf-8")
			c.String(http.StatusOK, renderMFAChallenge(generateToken.MFATicket, state, returnBase))
			return
		}
		accessToken = generateToken.AccessToken
		if generateToken.User != nil {
			resolvedUserID = generateToken.ID
			resolvedTenant = generateToken.TenantID
		}
	}

	if i.oauthServerSvc != nil && resolvedUserID > 0 {
		if sid, sErr := i.oauthServerSvc.CreateSSOSession(tenant.WithID(c.Request.Context(), resolvedTenant), resolvedUserID, c.ClientIP(), c.GetHeader("User-Agent")); sErr == nil {
			ssocookie.Set(c, i.oauthServerSvc, resolvedTenant, resolvedUserID, sid, 7*24*3600)
		}
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, renderLoginSuccess(accessToken, state, returnBase))
}

func randomPassword() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func renderMFAChallenge(ticket, state, returnPrefix string) string {
	ticketJSON, _ := json.Marshal(ticket)
	stateJSON, _ := json.Marshal(state)
	baseJSON, _ := json.Marshal(returnPrefix)
	var buf bytes.Buffer
	_ = mfaChallengeTmpl.Execute(&buf, struct {
		Ticket     template.JS
		State      template.JS
		ReturnBase template.JS
	}{
		Ticket:     template.JS(ticketJSON),
		State:      template.JS(stateJSON),
		ReturnBase: template.JS(baseJSON),
	})
	return buf.String()
}

func renderLoginSuccess(token, state, returnPrefix string) string {
	raw, err := json.Marshal(map[string]string{
		"source": "owl-oauth",
		"token":  token,
		"state":  state,
	})
	if err != nil {
		raw = []byte("null")
	}
	baseJSON, _ := json.Marshal(returnPrefix)
	var buf bytes.Buffer
	_ = loginSuccessTmpl.Execute(&buf, struct {
		Message    template.JS
		ReturnBase template.JS
	}{
		Message:    template.JS(raw),
		ReturnBase: template.JS(baseJSON),
	})
	return buf.String()
}

func renderPendingCallback(pendingToken, state, returnPrefix string) string {
	raw, err := json.Marshal(map[string]string{
		"source":       "owl-oauth",
		"pendingToken": pendingToken,
		"state":        state,
	})
	if err != nil {
		raw = []byte("null")
	}
	baseJSON, _ := json.Marshal(returnPrefix)
	var buf bytes.Buffer
	_ = loginSuccessTmpl.Execute(&buf, struct {
		Message    template.JS
		ReturnBase template.JS
	}{
		Message:    template.JS(raw),
		ReturnBase: template.JS(baseJSON),
	})
	return buf.String()
}

func renderAccessDenied(returnPrefix string) string {
	baseJSON, _ := json.Marshal(returnPrefix)
	var buf bytes.Buffer
	_ = accessDeniedTmpl.Execute(&buf, struct {
		ReturnBase template.JS
	}{ReturnBase: template.JS(baseJSON)})
	return buf.String()
}

var accessDeniedTmpl = template.Must(template.New("access-denied").Parse(`<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <script>
        (function () {
            if (window.opener && !window.opener.closed) {
                window.close();
                return;
            }
            var returnBase = {{.ReturnBase}};
            window.location.replace(returnBase + "login?local=1");
        })();
    </script>
</head>
<body></body>
</html>`))

var mfaChallengeTmpl = template.Must(template.New("mfa-challenge").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>双因素认证</title>
    <style>
        * { box-sizing: border-box; }
        body { margin: 0; min-height: 100vh; font-family: "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif; color: #0f172a; background: #f3f8fc; }
        .auth { min-height: 100vh; display: grid; grid-template-columns: minmax(320px, 1.05fr) minmax(360px, .95fr); }
        .brand { position: relative; overflow: hidden; color: #fff; padding: 48px 56px; display: flex; flex-direction: column; justify-content: center; background: linear-gradient(160deg, #0369a1 0%, #0284c7 42%, #14b8a6 100%); }
        .brand:before { content: ""; position: absolute; inset: 0; background-image: linear-gradient(rgba(255,255,255,.08) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,.08) 1px, transparent 1px); background-size: 42px 42px; mask-image: radial-gradient(circle at 30% 40%, #000 20%, transparent 75%); }
        .brand-inner { position: relative; z-index: 1; max-width: 460px; }
        .mark { width: 42px; height: 42px; border-radius: 12px; display: grid; place-items: center; background: rgba(255,255,255,.16); margin-bottom: 22px; }
        .eyebrow { display: inline-flex; align-items: center; gap: 6px; font-size: 13px; font-weight: 700; letter-spacing: .04em; opacity: .92; }
        h1 { margin: 14px 0 10px; font-size: 42px; line-height: 1.15; letter-spacing: -.03em; }
        h1 em { font-style: normal; color: #d1fae5; }
        .brand p { margin: 0; max-width: 380px; color: rgba(255,255,255,.86); font-size: 15px; line-height: 1.7; }
        .panel { display: flex; align-items: center; justify-content: center; padding: 32px 24px; }
        form { width: min(420px, 100%); }
        .logo { display: flex; align-items: center; gap: 10px; font-weight: 800; margin-bottom: 28px; }
        .logo i { width: 32px; height: 32px; border-radius: 10px; display: grid; place-items: center; color: #fff; background: linear-gradient(135deg, #0284c7, #14b8a6); }
        h2 { margin: 0 0 8px; font-size: 28px; letter-spacing: -.03em; }
        .sub { margin: 0 0 22px; color: #64748b; font-size: 14px; line-height: 1.6; }
        label { display: block; margin-bottom: 8px; font-size: 13px; font-weight: 700; color: #334155; }
        input { width: 100%; height: 52px; border: 1px solid #dbe7f0; border-radius: 14px; padding: 0 16px; font-size: 16px; background: #fff; outline: none; }
        input:focus { border-color: #38bdf8; box-shadow: 0 0 0 4px rgba(14,165,233,.15); }
        button { margin-top: 18px; width: 100%; height: 52px; border: 0; border-radius: 14px; color: #fff; font-size: 16px; font-weight: 800; cursor: pointer; background: linear-gradient(135deg, #0284c7 0%, #0ea5e9 55%, #14b8a6 100%); box-shadow: 0 10px 24px rgba(2,132,199,.28); }
        .err { min-height: 22px; margin-top: 10px; color: #dc2626; font-size: 13px; }
        @media (max-width: 860px) { .auth { grid-template-columns: 1fr; } .brand { min-height: 220px; padding: 32px 24px; } h1 { font-size: 32px; } }
    </style>
</head>
<body>
    <main class="auth">
        <section class="brand">
            <div class="brand-inner">
                <div class="mark">
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none"><path d="M12 2l2.6 5.6L20 9l-4 4 1 6-5-2.8L7 19l1-6-4-4 5.4-1.4z" fill="#fff"/></svg>
                </div>
                <div class="eyebrow">统一身份认证平台</div>
                <h1>一次登录<br/>畅行 <em>所有应用</em></h1>
                <p>这一步只确认是你本人。动态码来自验证器，恢复码是开启时保存的那两条。</p>
            </div>
        </section>
        <section class="panel">
            <form id="mfa">
                <div class="logo">
                    <i><svg width="16" height="16" viewBox="0 0 24 24" fill="none"><path d="M12 2l2.6 5.6L20 9l-4 4 1 6-5-2.8L7 19l1-6-4-4 5.4-1.4z" fill="#fff"/></svg></i>
                    Aurora
                </div>
                <h2>双因素认证</h2>
                <p class="sub">输入验证器上的 6 位动态码，或一条一次性恢复码。</p>
                <label for="code">动态码或恢复码</label>
                <input id="code" autocomplete="one-time-code" inputmode="numeric" required>
                <div class="err" id="err"></div>
                <button type="submit">验证并继续</button>
            </form>
        </section>
    </main>
    <script>
        var ticket = {{.Ticket}};
        var state = {{.State}};
        var returnBase = {{.ReturnBase}};
        document.getElementById("mfa").addEventListener("submit", function (event) {
            event.preventDefault();
            var code = document.getElementById("code").value.trim();
            var button = event.target.querySelector("button");
            button.disabled = true;
            fetch("/api/v1/users/mfa/verify", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                credentials: "include",
                body: JSON.stringify({ ticket: ticket, code: code })
            }).then(function (res) { return res.json(); }).then(function (body) {
                if (!body || !body.success || !body.data || !body.data.accessToken) {
                    document.getElementById("err").textContent = (body && body.msg) || "验证失败";
                    button.disabled = false;
                    return;
                }
                var msg = { source: "owl-oauth", token: body.data.accessToken, state: state };
                try {
                    if (window.opener && !window.opener.closed) {
                        window.opener.postMessage(msg, "*");
                        setTimeout(function () { window.close(); }, 600);
                        return;
                    }
                } catch (e) {}
                window.location.replace(returnBase + "login?oauth_token=" + encodeURIComponent(body.data.accessToken));
            }).catch(function () {
                document.getElementById("err").textContent = "验证失败，请稍后重试";
                button.disabled = false;
            });
        });
    </script>
</body>
</html>`))

var loginSuccessTmpl = template.Must(template.New("login-success").Parse(`<!DOCTYPE html>
<html>
<head>
    <title>登录成功</title>
    <script>
        (function () {
            var msg = {{.Message}};
            var returnBase = {{.ReturnBase}};
            try {
                if (window.opener && !window.opener.closed) {
                    window.opener.postMessage(msg, "*");
                    setTimeout(function () { window.close(); }, 600);
                    return;
                }
            } catch (e) {}
            if (msg && msg.pendingToken) {
                window.location.replace(returnBase + "oauth-callback?pending_token=" + encodeURIComponent(msg.pendingToken));
            } else if (msg && msg.token) {
                window.location.replace(returnBase + "login?oauth_token=" + encodeURIComponent(msg.token));
            } else {
                window.location.replace(returnBase);
            }
        })();
    </script>
    <style>
        body {
            display: flex;
            justify-content: center;
            align-items: center;
            height: 100vh;
            margin: 0;
            font-family: "PingFang SC", "Microsoft YaHei", sans-serif;
            background: #f4f7fb;
            color: #0f172a;
        }
        .success-box {
            text-align: center;
            padding: 28px 32px;
            border-radius: 16px;
            background: #fff;
            box-shadow: 0 12px 32px rgba(15, 23, 42, 0.08);
        }
        h2 { margin: 0 0 8px; font-size: 20px; }
        p { margin: 0; color: #64748b; font-size: 14px; }
    </style>
</head>
<body>
    <div class="success-box">
        <h2>登录成功</h2>
        <p>正在返回，窗口将自动关闭</p>
    </div>
</body>
</html>`))
