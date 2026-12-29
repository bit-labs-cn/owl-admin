import { defineSubsystem } from "@bit-labs.cn/owl-ui";
import notification from "./modules/notification";

// 通知的视图键形如 ./views/announcement/index.vue，先改写到 ./views/notify/...，
// 再由 viewModulesPathPrefix "/system" 解析成 /system/notify/... 与后端菜单 path 对齐。
const notifyViewModules = Object.fromEntries(
  Object.entries(notification.viewModules ?? {}).map(([path, loader]) => [
    path.replace(/^\.\/views/, "./views/notify"),
    loader
  ])
);

export default defineSubsystem({
  name: "admin",
  menuIcons: {
    "/system/login-log/index": "login-log",
    "/system/operation-log/index": "operation-log"
  },
  viewModulesPathPrefix: "/system",
  viewModules: {
    ...import.meta.glob("./views/**/*.{vue,tsx}"),
    ...notifyViewModules
  },
  extensions: notification.extensions
});
