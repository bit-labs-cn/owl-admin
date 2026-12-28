<script setup lang="ts">
import { computed } from "vue";

const props = defineProps<{
  title: string;
  icon: string;
  pending?: boolean;
  total: number;
  filtered: boolean;
  rows: { status: number }[];
  enabled: number;
  other: number;
  otherLabel: string;
  loading: boolean;
}>();

const scope = computed(() => props.total > props.rows.length ? "本页" : "");
const count = (status: number) => props.rows.filter(row => row.status === status).length;
</script>

<template>
  <section class="owl-list-summary" aria-label="查询结果统计" :aria-busy="loading">
    <article class="owl-stat">
      {{ filtered ? "查询结果" : title }}
      <strong>{{ loading ? "—" : total }}</strong>
      <IconifyIconOffline :icon="icon" class="owl-stat-icon" aria-hidden="true" />
    </article>
    <article class="owl-stat" data-tone="success">
      {{ scope }}已启用
      <strong>{{ loading ? "—" : count(enabled) }}</strong>
      <IconifyIconOffline icon="ri:checkbox-circle-line" class="owl-stat-icon" aria-hidden="true" />
    </article>
    <article class="owl-stat" :data-tone="pending ? 'warning' : 'muted'">
      {{ scope }}{{ otherLabel }}
      <strong>{{ loading ? "—" : count(other) }}</strong>
      <IconifyIconOffline
        :icon="pending ? 'ri:time-line' : 'ri:pause-circle-line'"
        class="owl-stat-icon"
        aria-hidden="true"
      />
    </article>
  </section>
</template>
