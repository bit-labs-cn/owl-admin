<script setup lang="ts">
import { computed } from "vue";
import Close from "@iconify-icons/ri/close-line";

const props = defineProps<{
  query: Record<string, string>;
  labels: Record<string, string>;
  statuses: { value: string; label: string }[];
  sources?: { value: string; label: string }[];
  department?: string;
}>();
const emit = defineEmits<{ remove: [key: string] }>();

const items = computed(() => Object.entries(props.labels).flatMap(([key, label]) => {
  const raw = props.query[key];
  if (!raw) return [];
  let value: string | undefined = raw;
  if (key === "status") value = props.statuses.find(item => item.value === raw)?.label;
  if (key === "source") value = props.sources?.find(item => item.value === raw)?.label;
  if (key === "deptId") value = props.department;
  return value ? [{ key, text: label + " · " + value }] : [];
}));
</script>

<template>
  <div v-if="items.length" class="owl-applied-filters">
    <span>已筛选</span>
    <button
      v-for="item in items"
      :key="item.key"
      type="button"
      :aria-label="'移除' + item.text"
      :title="item.text"
      @click="emit('remove', item.key)"
    >
      <span>{{ item.text }}</span>
      <IconifyIconOffline :icon="Close" />
    </button>
  </div>
</template>
