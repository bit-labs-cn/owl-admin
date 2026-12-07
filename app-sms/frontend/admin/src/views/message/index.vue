<script setup lang="ts">
import {ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { ElMessage } from "element-plus";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import type { SmsMessageRow } from "../../api/sms/message";
import { smsMessageAPI } from "../../api/sms/message";
import { createMessageColumns } from "./columns";
import { useMessageList } from "./useMessageList";
import MessageDetail from "./MessageDetail.vue";
import SmsAdminDialog from "../../components/SmsAdminDialog.vue";
import { MESSAGE_STATUS_MAP, canResendMessage, messageStatusTag } from "./types";

defineOptions({ name: "SmsMessage" });

const formRef = ref<FormInstance>();
const columns = computed(() => createMessageColumns(pagination));
const {
  form,
  dataList,
  loading,
  pagination,
  onSearch,
  resetForm,
  handleSizeChange,
  handleCurrentChange
} = useMessageList();

const detailVisible = ref(false);
const detailData = ref<SmsMessageRow | null>(null);
const resendingId = ref<string | number | null>(null);

function resetSearchForm() {
  resetForm(formRef.value);
}

function showDetail(row: SmsMessageRow) {
  detailData.value = row;
  detailVisible.value = true;
}

async function handleDelete(row: SmsMessageRow) {
  await smsMessageAPI.remove(row.id);
  ElMessage.success("删除成功");
  await onSearch();
}

async function handleResend(row: SmsMessageRow) {
  resendingId.value = row.id;
  try {
    await smsMessageAPI.resend(row.id);
    ElMessage.success("重新发送成功");
    await onSearch();
  } finally {
    resendingId.value = null;
  }
}
</script>

<template>
  <div class="main">
    <el-form ref="formRef" :inline="true" :model="form" class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto">
      <el-form-item label="手机号" prop="phone">
        <el-input v-model="form.phone" placeholder="手机号" clearable class="!w-[160px]" @keyup.enter="onSearch" />
      </el-form-item>
      <el-form-item label="状态" prop="status">
        <el-select v-model="form.status" placeholder="全部" clearable class="!w-[120px]">
          <el-option v-for="(label, key) in MESSAGE_STATUS_MAP" :key="key" :label="label" :value="key" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :icon="useRenderIcon('ri:search-line')" :loading="loading" @click="onSearch">查询</el-button>
        <el-button :icon="useRenderIcon('ep:refresh')" @click="resetSearchForm">重置</el-button>
      </el-form-item>
    </el-form>

    <PureTableBar title="发送日志" :columns="columns" @refresh="onSearch">
      <template v-slot="{ size, dynamicColumns }">
        <pure-table
          border
          adaptive
          align-whole="center"
          show-overflow-tooltip
          :loading="loading"
          :size="size"
          :data="dataList"
          :columns="dynamicColumns"
          :pagination="pagination"
          :pagination-small="size === 'small'"
          :header-cell-style="{ background: 'var(--el-fill-color-light)' }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #status="{ row }">
            <el-tag :type="messageStatusTag(row.status)" size="small">
              {{ MESSAGE_STATUS_MAP[row.status] ?? row.status }}
            </el-tag>
          </template>
          <template #operation="{ row }">
            <div class="sms-message-ops">
              <el-button link type="primary" :size="size" @click="showDetail(row)">详情</el-button>
              <el-button
                v-if="canResendMessage(row.status)"
                link
                type="warning"
                :size="size"
                :loading="resendingId === row.id"
                @click="handleResend(row)"
              >
                重发
              </el-button>
              <el-popconfirm title="确定删除该发送日志？" @confirm="handleDelete(row)">
                <template #reference>
                  <el-button link type="danger" :size="size" :icon="useRenderIcon('ep:delete')">删除</el-button>
                </template>
              </el-popconfirm>
            </div>
          </template>
        </pure-table>
      </template>
    </PureTableBar>

    <SmsAdminDialog v-model="detailVisible" title="消息详情" width="680px">
      <MessageDetail v-if="detailData" :row="detailData" />
    </SmsAdminDialog>
  </div>
</template>

<style scoped>
.sms-message-ops {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-wrap: nowrap;
  gap: 4px;
  white-space: nowrap;
}
</style>
