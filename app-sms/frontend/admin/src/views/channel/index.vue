<script setup lang="ts">
import {ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { ElMessage } from "element-plus";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import { smsChannelAPI, type SmsChannelRow } from "../../api/sms/channel";
import { createChannelColumns } from "./columns";
import { useChannelList } from "./useChannelList";
import ChannelForm from "./ChannelForm.vue";
import SmsAdminDialog from "../../components/SmsAdminDialog.vue";
import { CHANNEL_STRATEGY_MAP, defaultChannelForm, type ChannelFormData } from "./types";
import { useSmsProviderOptions } from "../../composables/useSmsProviderOptions";

defineOptions({ name: "SmsChannel" });

const formRef = ref<FormInstance>();
const channelFormRef = ref<InstanceType<typeof ChannelForm>>();
const { providerOptions, loading: providersLoading, loadProviderOptions } = useSmsProviderOptions();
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

function resetSearchForm() {
  resetForm(formRef.value);
}

function openDialog(row?: SmsChannelRow) {
  void loadProviderOptions();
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
      ElMessage.success("更新成功");
    } else {
      await smsChannelAPI.create(data);
      ElMessage.success("创建成功");
    }
    dialogVisible.value = false;
    await onSearch();
  } finally {
    submitting.value = false;
  }
}

async function handleDelete(row: SmsChannelRow) {
  await smsChannelAPI.remove(row.id);
  ElMessage.success("删除成功");
  await onSearch();
}
</script>

<template>
  <div class="main">
    <el-form ref="formRef" :inline="true" :model="form" class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto">
      <el-form-item label="通道名称" prop="name">
        <el-input v-model="form.name" placeholder="通道名称" clearable class="!w-[160px]" />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :icon="useRenderIcon('ri:search-line')" :loading="loading" @click="onSearch">搜索</el-button>
        <el-button :icon="useRenderIcon('ep:refresh')" @click="resetSearchForm">重置</el-button>
      </el-form-item>
    </el-form>

    <PureTableBar title="通道管理" :columns="columns" @refresh="onSearch">
      <template #buttons>
        <el-button type="primary" :icon="useRenderIcon('ri:add-circle-line')" @click="openDialog()">添加通道</el-button>
      </template>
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
          <template #strategy="{ row }">
            <el-tag>{{ CHANNEL_STRATEGY_MAP[row.strategy] ?? row.strategy }}</el-tag>
          </template>
          <template #isEnabled="{ row }">
            <el-tag :type="row.isEnabled ? 'success' : 'info'">{{ row.isEnabled ? "启用" : "禁用" }}</el-tag>
          </template>
          <template #operation="{ row }">
            <el-button link type="primary" :size="size" :icon="useRenderIcon('ep:edit')" @click="openDialog(row)">编辑</el-button>
            <el-popconfirm title="确定删除该通道？" @confirm="handleDelete(row)">
              <template #reference>
                <el-button link type="danger" :size="size" :icon="useRenderIcon('ep:delete')">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </pure-table>
      </template>
    </PureTableBar>

    <SmsAdminDialog v-model="dialogVisible" :title="dialogTitle" width="640px">
      <ChannelForm
        v-if="dialogVisible"
        ref="channelFormRef"
        :form-inline="dialogFormModel"
        :provider-options="providerOptions"
        :providers-loading="providersLoading"
      />
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleSubmit">确定</el-button>
      </template>
    </SmsAdminDialog>
  </div>
</template>
