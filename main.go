package main

import (
	"bit-labs.cn/owl"
	admin "bit-labs.cn/owl-admin/app"
	sms "bit-labs.cn/owl-admin/app-sms"
)

func main() {
	var subApps = []owl.SubApp{
		&sms.SubAppSms{},
		&admin.SubAppAdmin{IdentityCenter: true},
	}
	owl.NewApp(subApps...).WebShell()
}
