<script setup lang="ts">
const visible = defineModel<boolean>({ required: true });

withDefaults(
  defineProps<{
    title: string;
    width?: string;
  }>(),
  { width: "640px" }
);
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="title"
    :width="width"
    append-to-body
    align-center
    class="pure-dialog sms-admin-dialog"
    destroy-on-close
  >
    <slot />
    <template v-if="$slots.footer" #footer>
      <slot name="footer" />
    </template>
  </el-dialog>
</template>

<style scoped>
.sms-admin-dialog :deep(.el-dialog__body) {
  width: 100%;
}

.sms-admin-dialog :deep(.el-form-item__label) {
  white-space: nowrap;
}
</style>
