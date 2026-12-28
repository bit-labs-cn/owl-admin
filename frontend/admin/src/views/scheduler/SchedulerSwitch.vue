<script setup lang="ts">
defineProps<{
  modelValue: "jobs" | "runs";
}>();

const emit = defineEmits<{
  (e: "update:modelValue", value: "jobs" | "runs"): void;
}>();
</script>

<template>
  <el-tabs
    :model-value="modelValue"
    class="owl-view-tabs"
    @update:model-value="value => emit('update:modelValue', value as 'jobs' | 'runs')"
  >
    <el-tab-pane label="任务" name="jobs" />
    <el-tab-pane label="执行记录" name="runs" />
  </el-tabs>
</template>
