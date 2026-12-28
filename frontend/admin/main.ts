import { createOwlApp } from "@bit-labs.cn/owl-ui";
import defaultLayout from "@bit-labs.cn/owl-ui/layouts/default";
import adminSubsystem from "@bit-labs.cn/owl-admin-ui";
import smsSubsystem from "@bit-labs.cn/owl-sms-ui";

createOwlApp({
  layout: defaultLayout,
  tabAccounts: true,
  subsystems: [adminSubsystem, smsSubsystem]
}).then(app => app.mount("#app"));
