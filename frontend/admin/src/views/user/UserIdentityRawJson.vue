<script setup lang="ts">
import { computed } from "vue";
import { message } from "@bit-labs.cn/owl-ui/ui";

const props = defineProps<{
  provider?: string;
  nickname?: string;
  rawJson?: string;
}>();

const formattedJson = computed(() => {
  const raw = props.rawJson?.trim();
  if (!raw) return "";
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
});

async function copyJson() {
  if (!formattedJson.value) return;
  try {
    await navigator.clipboard.writeText(formattedJson.value);
    message("已复制原始 JSON", { type: "success" });
  } catch {
    message("复制失败，请手动选择文本", { type: "error" });
  }
}
</script>

<template>
  <div class="raw-json-viewer">
    <div class="mb-3 flex items-center justify-between gap-2">
      <div class="text-sm text-[var(--el-text-color-secondary)]">
        <span v-if="provider">平台：{{ provider }}</span>
        <span v-if="nickname" class="ml-3">第三方昵称：{{ nickname }}</span>
      </div>
      <OwlButton
        intent="copy"
        v-if="formattedJson"
        size="small"
        type="primary"
        plain
        @click="copyJson"
      >
        复制 JSON
      </OwlButton>
    </div>

    <pre v-if="formattedJson" class="json-code">{{ formattedJson }}</pre>
    <el-empty v-else description="暂无第三方原始数据" :image-size="64" />
  </div>
</template>

<style scoped>
.json-code {
  margin: 0;
  max-height: 460px;
  padding: 12px 14px;
  overflow: auto;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  background: var(--el-fill-color-light);
  color: var(--el-text-color-primary);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
