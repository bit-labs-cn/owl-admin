import { createFlexAdmin } from "@bit-labs.cn/owl-ui/bootstrap";
import adminSubsystem from "@bit-labs.cn/owl-admin-ui";
import smsSubsystem from "@bit-labs.cn/owl-sms-ui";

createFlexAdmin({
  subsystems: [adminSubsystem, smsSubsystem]
}).then(app => app.mount("#app"));
