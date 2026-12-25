package v1

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"bit-labs.cn/owl-admin/app/service"
	"github.com/gin-gonic/gin"
)

type pickerItem struct{ Name, Username, Initial, Choice string }

func (h *OAuthServerHandle) renderAccountPicker(c *gin.Context, v *service.AuthorizeValidated, accounts []browserAccount) {
	dest, _ := url.Parse(v.RedirectURI)
	switchQuery := url.Values{"redirect": {c.Request.URL.RequestURI()}, "tenant": {v.Client.TenantID}}
	items := make([]pickerItem, 0, len(accounts))
	for _, a := range accounts {
		name := strings.TrimSpace(a.user.Nickname)
		if name == "" {
			name = a.user.Username
		}
		initial := "?"
		if name != "" {
			initial = strings.ToUpper(string([]rune(name)[0]))
		}
		items = append(items, pickerItem{name, a.user.Username, initial, a.choice("select|"+c.Request.URL.RawQuery, choiceTime())})
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(http.StatusOK)
	if err := accountPicker.Execute(c.Writer, gin.H{"App": v.Client.Name, "Host": dest.Host, "Accounts": items, "Switch": "/api/v1/oauth/switch-account?" + switchQuery.Encode()}); err != nil {
		_ = c.Error(err)
	}
}

var accountPicker = template.Must(template.New("accounts").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>选择账号 · {{.App}}</title>
<style>
*{box-sizing:border-box}
body{margin:0;display:grid;place-items:center;min-height:100vh;min-height:100dvh;padding:20px;background:radial-gradient(ellipse at 20% 0,#e2f3ff,transparent 65%),#f3f6fc;color:#17243c;font:15px/1.55 system-ui,"Microsoft YaHei",sans-serif}
main{width:min(456px,100%);min-width:0;padding:clamp(20px,5vw,36px);background:white;border:1px solid #dee7f4;border-radius:22px;box-shadow:0 18px 54px #1a407410;overflow-wrap:anywhere}
header{display:flex;align-items:center;gap:9px;color:#245bc2;font-size:14px;font-weight:600}
h1{font-size:26px;line-height:1.3;margin:23px 0 6px}p{margin:0;color:#57667f}strong{color:#192f51}form{margin:24px 0 12px;display:grid;gap:10px}
button,a{display:flex;align-items:center;text-align:left;gap:14px;padding:14px;width:100%;min-width:0;background:white;border:1px solid #dce4ee;border-radius:13px;color:inherit;font:inherit;text-decoration:none;cursor:pointer}
button:hover,a:hover,button:focus-visible,a:focus-visible{outline:none;border-color:#4278dc;background:#f5f9ff}
b{flex:none;display:grid;place-items:center;width:42px;height:42px;border-radius:50%;color:#245bc2;background:#e9f2ff;font-size:18px}
span{min-width:0;flex:1;font-weight:600}small{display:block;color:#65748e;font-weight:400;font-size:13px}
button:after{content:"›";font-size:24px;color:#687b98}a{color:#245bc2;border-color:transparent}a b{font-size:24px;font-weight:400}
footer{border-top:1px solid #e6ecf5;padding-top:16px;margin-top:14px;font-size:13px;color:#62718b}
</style></head><body><main>
<header><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 2 3 6v6q1 7 9 10 8-3 9-10V6Z"/><path d="m8 12 3 3 5-6"/></svg>统一身份认证</header>
<h1>选择账号</h1><p>选择要用于登录 <strong>{{.App}}</strong> 的账号</p>
<form method="post">{{range .Accounts}}
<button type="submit" name="choice" value="{{.Choice}}"><b aria-hidden="true">{{.Initial}}</b><span>{{.Name}}<small>@{{.Username}}</small></span></button>{{end}}</form>
<a href="{{.Switch}}"><b aria-hidden="true">+</b>使用其他账号</a>
<footer>使用其他账号不会退出已登录的账号。{{if .Host}}<br>登录后将返回 {{.Host}}{{end}}</footer>
</main></body></html>`))
