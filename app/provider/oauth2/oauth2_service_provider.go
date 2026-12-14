package oauth2

import (
	_ "embed"

	"context"
	"encoding/json"
	"strings"

	"bit-labs.cn/owl"
	smsModel "bit-labs.cn/owl-admin/app-sms/model"
	smsRepo "bit-labs.cn/owl-admin/app-sms/repository"
	smsService "bit-labs.cn/owl-admin/app-sms/service"
	middleware2 "bit-labs.cn/owl-admin/app/middleware"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/conf"
	"bit-labs.cn/owl/provider/router"
	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Oauth2ServiceProvider 登记第三方登录，并在首次启动时生成 oauth2.yaml。
type Oauth2ServiceProvider struct {
	app foundation.Application
}

var _ foundation.ServiceProvider = (*Oauth2ServiceProvider)(nil)

func (s *Oauth2ServiceProvider) Description() string {
	return "第三方 OAuth2 登录"
}

func (s *Oauth2ServiceProvider) Register() {
	s.app.Register(func(c *conf.Configure) *Catalog {
		return NewCatalog(c)
	})
	s.app.Register(NewOauthHandle)
}

func (s *Oauth2ServiceProvider) Boot() {
	err := s.app.Invoke(func(
		oauthHandle *Handle,
		engine *gin.Engine,
		enforcer *casbin.SyncedEnforcer,
		jwtSvc *jwt.JWTService,
		logService *service.LogService,
		dataScopeSvc *service.DataScopeService,
	) {
		g := engine.Group("/oauth2", middleware2.PermissionCheck(enforcer, jwtSvc), middleware2.DataScope(dataScopeSvc))
		g.Use(middleware2.OperationLog(logService))

		r := router.NewRouteInfoBuilder("admin", oauthHandle, g, router.MenuOption{})
		r.Get("/providers", router.AccessPublic, oauthHandle.Providers).Name("第三方登录提供方").WithoutOperateLog().Build()
		r.Get("/:provider/login", router.AccessPublic, oauthHandle.Login).Name("第三方登录").Build()
		r.Get("/:provider/callback", router.AccessPublic, oauthHandle.Callback).Name("第三方登录回调").Build()

		_ = s.app.Invoke(func(idSvc *service.UserIdentityService, ssoSvc *service.OAuthServerService, pendingSvc *service.OAuthPendingService, userSvc *service.UserService) {
			oauthHandle.SetIdentityServices(idSvc, ssoSvc, pendingSvc)
			_ = s.app.Invoke(func(smsSend *smsService.SendService, tplRepo smsRepo.TemplateRepositoryInterface) {
				if smsSend == nil {
					return
				}
				sender := func(ctx context.Context, phone, code string) error {
					tplCode := "verify_code"
					vars := map[string]string{"code": code}
					if tplRepo != nil {
						_, list, lErr := tplRepo.WithContext(ctx).Retrieve(1, 10, func(tx *gorm.DB) {
							tx.Where("status = ?", smsModel.TemplateStatusActive).
								Order("CASE WHEN code IN ('verify_code','bind_code','login_code') THEN 0 WHEN category = 'verification' THEN 1 ELSE 2 END, id ASC")
						})
						if lErr == nil && len(list) > 0 {
							tplCode = list[0].Code
							if rawVars := strings.TrimSpace(list[0].Variables); rawVars != "" {
								var keys []string
								if json.Unmarshal([]byte(rawVars), &keys) == nil {
									codeAssigned := false
									for _, k := range keys {
										if k == "code" {
											codeAssigned = true
										}
									}
									for _, k := range keys {
										kl := strings.ToLower(k)
										switch {
										case kl == "min" || kl == "minutes" || kl == "time" || kl == "expire":
											vars[k] = "10"
										case !codeAssigned:
											vars[k] = code
											codeAssigned = true
										}
									}
								}
							}
						}
					}
					_, err := smsSend.Send(ctx, &smsService.SendReq{
						TemplateCode: tplCode,
						Phone:        phone,
						Variables:    vars,
					})
					return err
				}
				pendingSvc.SetSMSSender(sender)
				userSvc.SetSMSSender(sender)
			})
		})
	})
	owl.PanicIf(err)
}

//go:embed oauth2.yaml
var oauthYAML string

//go:embed sso.yaml
var ssoYAML string

func (s *Oauth2ServiceProvider) Conf() map[string]string {
	return map[string]string{
		"oauth2.yaml": oauthYAML,
		"sso.yaml":    ssoYAML,
	}
}
