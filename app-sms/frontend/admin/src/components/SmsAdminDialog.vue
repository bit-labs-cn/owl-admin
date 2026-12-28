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
  <OwlDialog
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
  </OwlDialog>
</template>
