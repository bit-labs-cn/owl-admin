<script setup lang="ts">
import { inject, type Ref } from "vue";

const tab = inject<Ref<string>>("eventLogTab")!;
</script>

<template>
  <el-tabs v-model="tab" class="owl-view-tabs">
    <el-tab-pane label="发件箱" name="outbox" />
    <el-tab-pane label="收件箱" name="inbox" />
  </el-tabs>
</template>
