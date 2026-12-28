<script setup lang="ts">
import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { ref, computed, onMounted } from "vue";
import type { FormInstance } from "element-plus";
import { notify, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { smsChannelAPI, type SmsChannelRow } from "../../api/sms/channel";
import { createChannelColumns } from "./columns";
import { useChannelList } from "./useChannelList";
import ChannelForm from "./ChannelForm.vue";
import SmsAdminDialog from "../../components/SmsAdminDialog.vue";
import {
  CHANNEL_STRATEGY_MAP,
  defaultChannelForm,
  type ChannelFormData
} from "./types";
import { useSmsProviderOptions } from "../../composables/useSmsProviderOptions";

defineOptions({ name: "SmsChannel" });

const formRef = ref<FormInstance>();
const channelFormRef = ref<InstanceType<typeof ChannelForm>>();
const {
  providerOptions,
  loading: providersLoading,
  loadProviderOptions
} = useSmsProviderOptions();
const columns = computed(() => createChannelColumns(pagination));
const {
  form,
  dataList,
  loading,
  pagination,
  onSearch,
  resetForm,
  handleSizeChange,
  handleCurrentChange
} = useChannelList();

const dialogVisible = ref(false);
const dialogTitle = ref("添加通道");
const submitting = ref(false);
const isEdit = ref(false);
const dialogFormModel = ref<ChannelFormData>(defaultChannelForm());

const providerNames = computed(
  () => new Map(providerOptions.value.map(item => [String(item.id), item.name]))
);

function providerSummary(value: string) {
  const ids = (value || "")
    .split(",")
    .map(id => id.trim())
    .filter(Boolean);
  if (!ids.length) return "未关联";
  const names = ids.map(id => providerNames.value.get(id)).filter(Boolean);
  return names.length === ids.length
    ? names.join("、")
    : ids.length + " 家服务商";
}

function resetSearchForm() {
  resetForm(formRef.value);
}

onMounted(() => {
  if (hasPerms(SMS_PERMS.provider.list)) void loadProviderOptions();
});

function openDialog(row?: SmsChannelRow) {
  if (row) {
    isEdit.value = true;
    dialogTitle.value = "编辑通道";
    dialogFormModel.value = {
      id: row.id,
      name: row.name,
      strategy: row.strategy,
      providerIds: row.providerIds,
      retryCount: row.retryCount,
      retryInterval: row.retryInterval,
      isEnabled: row.isEnabled,
      remark: row.remark ?? ""
    };
  } else {
    isEdit.value = false;
    dialogTitle.value = "添加通道";
    dialogFormModel.value = defaultChannelForm();
  }
  dialogVisible.value = true;
}

async function handleSubmit() {
  const comp = channelFormRef.value;
  if (!comp) return;
  try {
    await comp.getRef()?.validate();
  } catch {
    return;
  }
  const data = comp.getFormData();
  submitting.value = true;
  try {
    if (isEdit.value && data.id) {
      await smsChannelAPI.update(data.id, data);
      notify.success("更新成功");
    } else {
      await smsChannelAPI.create(data);
      notify.success("创建成功");
    }
    dialogVisible.value = false;
    await onSearch();
  } finally {
    submitting.value = false;
  }
}

async function handleDelete(row: SmsChannelRow) {
  await smsChannelAPI.remove(row.id);
  notify.success("删除成功");
  await onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      v-perms="SMS_PERMS.channel.list"
      title="通道管理"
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
          <el-form-item prop="name">
            <el-input
              aria-label="通道名称"
              placeholder="搜索通道名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" native-type="submit"
              >搜索</OwlButton
            >
            <OwlButton intent="reset" plain @click="resetSearchForm">重置</OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #buttons>
        <OwlButton
          intent="add"
          type="primary"
          v-perms="SMS_PERMS.channel.create"
          @click="openDialog()"
          >添加通道</OwlButton
        >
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
          <template #providers="{ row }">
            {{ providerSummary(row.providerIds) }}
          </template>
          <template #strategy="{ row }">
            <el-tag>{{
              CHANNEL_STRATEGY_MAP[row.strategy] ?? row.strategy
            }}</el-tag>
          </template>
          <template #isEnabled="{ row }">
            <el-tag :type="row.isEnabled ? 'success' : 'info'">{{
              row.isEnabled ? "启用" : "禁用"
            }}</el-tag>
          </template>
          <template #operation="{ row }">
            <OwlAction
              action="edit"
              label="编辑"
              v-perms="SMS_PERMS.channel.update"
              @click="openDialog(row)"
            />
            <el-popconfirm
              title="确定删除该通道？"
              @confirm="handleDelete(row)"
            >
              <template #reference>
                <OwlAction
                  v-perms="SMS_PERMS.channel.delete"
                  action="delete"
                  label="删除"
                />
              </template>
            </el-popconfirm>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>

    <SmsAdminDialog v-model="dialogVisible" :title="dialogTitle" width="640px">
      <ChannelForm
        v-if="dialogVisible"
        ref="channelFormRef"
        :form-inline="dialogFormModel"
        :provider-options="providerOptions"
        :providers-loading="providersLoading"
      />
      <template #footer>
        <OwlButton intent="cancel" @click="dialogVisible = false">取消</OwlButton>
        <OwlButton
          intent="confirm"
          type="primary"
          :loading="submitting"
          v-perms="isEdit ? SMS_PERMS.channel.update : SMS_PERMS.channel.create"
          @click="handleSubmit"
          >确定</OwlButton
        >
      </template>
    </SmsAdminDialog>
  </div>
</template>
