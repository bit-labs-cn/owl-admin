import { defineSubsystem } from "@bit-labs.cn/owl-ui";

export default defineSubsystem({
  name: "sms",
  viewModulesPathPrefix: "/sms",
  viewModules: import.meta.glob("./views/**/*.{vue,tsx}"),
  login: {
    title: "短信管理平台",
    subtitle: "多服务商智能短信引擎",
    primaryColor: "#409EFF"
  }
});