// 抽离可公用的工具函数等用于系统管理页面逻辑
import { computed } from "vue";
import { useDark } from "@pureadmin/utils";

export function usePublicHooks() {
  const { isDark } = useDark();

  const switchStyle = computed(() => ({
    "--el-switch-on-color": "var(--el-color-success)",
    "--el-switch-off-color": "var(--el-color-info)"
  }));

  return {
    /** 当前网页是否为`dark`模式 */
    isDark,
    switchStyle
  };
}
