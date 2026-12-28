<script setup lang="ts">
import { ref } from "vue";
import JobPane from "./JobPane.vue";
import RunPane from "./RunPane.vue";
import SchedulerSummary from "./SchedulerSummary.vue";
import { useSchedulerStats } from "./useStats";
import type { SchedulerJobRow } from "./types";

defineOptions({ name: "SystemScheduler" });

const tab = ref<"jobs" | "runs">("jobs");
const runFilter = ref<{ jobId: string; jobCode: string } | null>(null);
const { stats, loading, load } = useSchedulerStats();

function openRuns(row: SchedulerJobRow) {
  runFilter.value = { jobId: row.id, jobCode: row.code };
  tab.value = "runs";
}

function refreshStats() {
  load();
}
</script>

<template>
  <div class="owl-list-page">
    <JobPane
      v-if="tab === 'jobs'"
      :tab="tab"
      @update:tab="tab = $event"
      @open-runs="openRuns"
      @changed="refreshStats"
    >
      <template v-if="stats || loading" #summary>
        <SchedulerSummary :stats="stats" :loading="loading" />
      </template>
    </JobPane>
    <RunPane
      v-else
      :key="runFilter?.jobId ?? 'all'"
      :tab="tab"
      :job-filter="runFilter"
      @update:tab="tab = $event"
      @changed="refreshStats"
    >
      <template v-if="stats || loading" #summary>
        <SchedulerSummary :stats="stats" :loading="loading" />
      </template>
    </RunPane>
  </div>
</template>
