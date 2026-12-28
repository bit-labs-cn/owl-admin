<script setup lang="ts">
import { inject, type Ref } from "vue";

const tab = inject<Ref<string>>("legalTab")!;
</script>

<template>
  <el-tabs v-model="tab" class="owl-view-tabs">
    <el-tab-pane label="条款" name="document" />
    <el-tab-pane label="版本" name="version" />
    <el-tab-pane label="场景" name="scene" />
    <el-tab-pane label="同意记录" name="event" />
  </el-tabs>
</template>
