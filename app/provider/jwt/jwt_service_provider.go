package jwt

import (
	_ "embed"

	"bit-labs.cn/owl/contract/foundation"
	"bit-labs.cn/owl/provider/conf"
	"gorm.io/gorm"
)

type JwtServiceProvider struct {
	app foundation.Application
}

func (s *JwtServiceProvider) Description() string {
	return "JWT 生成与校验"
}

func (s *JwtServiceProvider) Register() {
	s.app.Register(func(c *conf.Configure, db *gorm.DB) *JWTService {
		var opt JWTOptions
		_ = c.GetConfig("jwt", &opt)

		service := NewJWTService(JWTOptions{
			SigningKey: opt.SigningKey,
			Expire:     opt.Expire,
			Issuer:     opt.Issuer,
		})
		service.db = db
		return service
	})
}
func (s *JwtServiceProvider) Boot() {

}

//go:embed jwt.yaml
var exampleConf string

func (s *JwtServiceProvider) Conf() map[string]string {
	return map[string]string{
		"jwt.yaml": exampleConf,
	}
}
