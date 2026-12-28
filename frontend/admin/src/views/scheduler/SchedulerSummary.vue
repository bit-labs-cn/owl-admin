<script setup lang="ts">
import type { SchedulerStats } from "./types";

defineProps<{
  stats: SchedulerStats | null;
  loading: boolean;
}>();

const items = [
  { label: "任务总数", key: "jobTotal", icon: "ri:calendar-schedule-line", tone: "primary" },
  { label: "已启用", key: "jobEnabled", icon: "ri:checkbox-circle-line", tone: "success" },
  { label: "已停用", key: "jobDisabled", icon: "ri:pause-circle-line", tone: "muted" },
  { label: "待执行", key: "pending", icon: "ri:time-line", tone: "warning" },
  { label: "执行中", key: "running", icon: "ri:play-circle-line", tone: "primary" },
  { label: "今日成功", key: "successToday", icon: "ri:calendar-check-line", tone: "success" },
  { label: "今日失败", key: "failedToday", icon: "ri:close-circle-line", tone: "danger" }
] as const;
</script>

<template>
  <section class="scheduler-summary" aria-label="定时任务汇总" :aria-busy="loading">
    <article v-for="item in items" :key="item.key" class="owl-stat" :data-tone="item.tone">
      <span>{{ item.label }}</span>
      <IconifyIconOffline :icon="item.icon" class="owl-stat-icon" aria-hidden="true" />
      <strong>{{ stats?.[item.key] ?? "—" }}</strong>
    </article>
  </section>
</template>

<style scoped>
.scheduler-summary {
  flex: none;
  display: grid;
  grid-template-columns: repeat(7, minmax(130px, 1fr));
  overflow-x: auto;
  gap: 12px;
  padding: 2px;
  margin: -2px -2px 14px;
}
.scheduler-summary article {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  gap: 4px 6px;
  padding: 10px 14px;
  font-size: var(--owl-text-sm);
  color: var(--el-text-color-secondary);
}
.scheduler-summary article .owl-stat-icon {
  width: 26px;
  height: 26px;
  padding: 5px;
}
.scheduler-summary strong {
  grid-column: 1 / -1;
  color: var(--el-text-color-primary);
  font-size: var(--owl-text-lg);
  line-height: 1.2;
}
</style>
