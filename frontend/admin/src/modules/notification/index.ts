import type { SubsystemDefinition } from "@bit-labs.cn/owl-ui";

const notification: Pick<SubsystemDefinition, "viewModules" | "extensions"> = {
  viewModules: import.meta.glob("./views/**/*.{vue,tsx}"),
  extensions: [
    { key: "admin.notice", slot: "header.actions", order: 20,
      load: () => import("./components/HeaderNotice.vue") },
    { key: "admin.announcements", slot: "global.banner",
      load: () => import("./components/AnnouncementHost.vue") }
  ]
};

export default notification;
