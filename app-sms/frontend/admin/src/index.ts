import { defineSubsystem } from "@bit-labs.cn/owl-ui";

export default defineSubsystem({
  name: "sms",
  viewModulesPathPrefix: "/sms",
  viewModules: import.meta.glob("./views/**/*.{vue,tsx}")
});
