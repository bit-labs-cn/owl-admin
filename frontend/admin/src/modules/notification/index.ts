import type { SubsystemDefinition } from "@bit-labs.cn/owl-ui";
import HeaderNotice from "./components/HeaderNotice.vue";
import AnnouncementHost from "./components/AnnouncementHost.vue";

/**
 * 通知中心在 admin 子系统里的视图与布局扩展。
 *
 * 本模块不单独注册子系统，由 `src/index.ts` 合并：
 * 视图键会改写到 `./views/notify/...`，最终解析成 `/system/notify/...`；
 * 铃铛和公告横幅挂到布局扩展位 `header2`、`banner`。
 */
const notificationModule: Pick<SubsystemDefinition, "viewModules" | "layoutSlots"> = {
  viewModules: import.meta.glob("./views/**/*.{vue,tsx}"),
  layoutSlots: {
    header2: HeaderNotice,
    banner: AnnouncementHost
  }
};

export default notificationModule;
