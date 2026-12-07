<script setup lang="ts">
import type { SmsMessageRow } from "../../api/sms/message";
import { MESSAGE_STATUS_MAP, messageStatusTag } from "./types";

defineProps<{ row: SmsMessageRow }>();
</script>

<template>
  <el-descriptions :column="2" border size="small" label-width="108px" class="sms-message-detail">
    <el-descriptions-item label="ID" :span="2">{{ row.id }}</el-descriptions-item>
    <el-descriptions-item label="批次号" :span="2">{{ row.batchNo || "—" }}</el-descriptions-item>
    <el-descriptions-item label="手机号">{{ row.phone }}</el-descriptions-item>
    <el-descriptions-item label="模板编码">{{ row.templateCode }}</el-descriptions-item>
    <el-descriptions-item label="最终内容" :span="2">
      <span class="sms-message-detail__content">{{ row.finalContent || "—" }}</span>
    </el-descriptions-item>
    <el-descriptions-item label="服务商">{{ row.providerCode || "—" }}</el-descriptions-item>
    <el-descriptions-item label="服务商消息 ID">{{ row.providerMsgId || "—" }}</el-descriptions-item>
    <el-descriptions-item label="状态">
      <el-tag :type="messageStatusTag(row.status)" size="small">
        {{ MESSAGE_STATUS_MAP[row.status] ?? row.status }}
      </el-tag>
    </el-descriptions-item>
    <el-descriptions-item label="费用">{{ row.cost }} 元</el-descriptions-item>
    <el-descriptions-item label="重试次数">{{ row.retryCount ?? 0 }}</el-descriptions-item>
    <el-descriptions-item label="发送时间">{{ row.sentAt || "—" }}</el-descriptions-item>
    <el-descriptions-item v-if="row.errorMsg" label="错误信息" :span="2">
      <span class="sms-message-detail__error">{{ row.errorMsg }}</span>
    </el-descriptions-item>
    <el-descriptions-item label="创建时间">{{ row.createdAt }}</el-descriptions-item>
    <el-descriptions-item label="IP">{{ row.ip || "—" }}</el-descriptions-item>
  </el-descriptions>
</template>

<style scoped>
.sms-message-detail {
  width: 100%;
}

.sms-message-detail :deep(.el-descriptions__body),
.sms-message-detail :deep(.el-descriptions__table) {
  width: 100%;
  table-layout: fixed;
}

.sms-message-detail :deep(.el-descriptions__label) {
  width: 108px;
  min-width: 108px;
  white-space: nowrap;
  word-break: keep-all;
  font-weight: 500;
  color: var(--el-text-color-secondary);
}

.sms-message-detail :deep(.el-descriptions__content) {
  word-break: break-word;
}

.sms-message-detail :deep(.el-descriptions__cell) {
  vertical-align: top;
}

.sms-message-detail__content,
.sms-message-detail__error {
  display: block;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.sms-message-detail__error {
  color: var(--el-color-danger);
}
</style>
