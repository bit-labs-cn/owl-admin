<script setup lang="ts">
import { SMS_PERMS } from "../../permissions";
import { ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { notify, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import type { SmsMessageRow } from "../../api/sms/message";
import { smsMessageAPI } from "../../api/sms/message";
import { createMessageColumns } from "./columns";
import { useMessageList } from "./useMessageList";
import MessageDetail from "./MessageDetail.vue";
import SmsAdminDialog from "../../components/SmsAdminDialog.vue";
import {
  MESSAGE_STATUS_MAP,
  canResendMessage,
  messageStatusTag
} from "./types";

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
  notify.success("删除成功");
  await onSearch();
}

async function handleResend(row: SmsMessageRow) {
  resendingId.value = row.id;
  try {
    await smsMessageAPI.resend(row.id);
    notify.success("重新发送成功");
    await onSearch();
  } finally {
    resendingId.value = null;
  }
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      v-perms="SMS_PERMS.message.list"
      title="发送日志"
      :loading="loading" :total="pagination.total" :columns="columns"
      @refresh="onSearch"
    >
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="phone">
            <el-input
              aria-label="手机号"
              placeholder="搜索手机号"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.phone"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="status">
            <el-select
              aria-label="状态"
              placeholder="全部状态"
              v-model="form.status"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="(label, key) in MESSAGE_STATUS_MAP"
                :key="key"
                :label="label"
                :value="key"
              />
            </el-select>
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" native-type="submit"
              >查询</OwlButton
            >
            <OwlButton intent="reset" plain @click="resetSearchForm">重置</OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          height="100%"
          align-whole="left"
          show-overflow-tooltip
          :loading="loading"
          :size="size"
          :data="dataList"
          :columns="dynamicColumns"
          :pagination="pagination"
          :pagination-small="size === 'small'"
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
              <OwlAction action="view" label="详情" @click="showDetail(row)" />
              <OwlButton
                intent="retry"
                v-if="canResendMessage(row.status)"
                link
                type="warning"
                :size="size"
                :loading="resendingId === row.id"
                v-perms="SMS_PERMS.message.resend"
                @click="handleResend(row)"
              >
                重发
              </OwlButton>
              <el-popconfirm
                title="确定删除该发送日志？"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <OwlAction
                    v-perms="SMS_PERMS.message.delete"
                    action="delete"
                    label="删除"
                  />
                </template>
              </el-popconfirm>
            </div>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>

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
