<script setup lang="ts">
defineProps<{
  statuses: { label: string; value: string }[];
  active: string;
}>();
defineEmits<{ select: [value: string] }>();
</script>

<template>
  <div class="owl-quick-views" role="group" aria-label="按状态查看">
    <button
      v-for="item in [{ label: '全部', value: '' }, ...statuses]"
      :key="item.value"
      type="button"
      :aria-pressed="active === item.value"
      @click="$emit('select', item.value)"
    >
      {{ item.label }}
    </button>
  </div>
</template>
