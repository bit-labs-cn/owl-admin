<script setup lang="ts">
import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { notify, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { useSmsChannelOptions } from "../../composables/useSmsChannelOptions";
import { useSmsProviderOptions } from "../../composables/useSmsProviderOptions";
import { smsTemplateAPI, type SmsTemplateRow } from "../../api/sms/template";
import { createTemplateColumns } from "./columns";
import { useTemplateList } from "./useTemplateList";
import { parseProviderTplMap } from "./providerTplMapUtils";
import TemplateForm from "./TemplateForm.vue";
import SmsAdminDialog from "../../components/SmsAdminDialog.vue";
import {
  TEMPLATE_CATEGORY_MAP,
  TEMPLATE_STATUS_MAP,
  defaultTemplateForm,
  templateStatusTag,
  type TemplateFormData
} from "./types";

defineOptions({ name: "SmsTemplate" });

const formRef = ref<FormInstance>();
const templateFormRef = ref<InstanceType<typeof TemplateForm>>();
const {
  providerOptions,
  loading: providersLoading,
  loadProviderOptions
} = useSmsProviderOptions();
const {
  channelOptions,
  loading: channelsLoading,
  loadChannelOptions
} = useSmsChannelOptions();
const optionsLoading = ref(false);

const columns = computed(() => createTemplateColumns(pagination));
const {
  form,
  dataList,
  loading,
  pagination,
  onSearch,
  resetForm,
  handleSizeChange,
  handleCurrentChange
} = useTemplateList();

const dialogVisible = ref(false);
const dialogTitle = ref("添加模板");
const submitting = ref(false);
const isEdit = ref(false);
const dialogFormModel = ref<TemplateFormData>(defaultTemplateForm());

async function loadFormOptions() {
  optionsLoading.value = true;
  try {
    await Promise.all([
      hasPerms(SMS_PERMS.provider.list) && loadProviderOptions(),
      hasPerms(SMS_PERMS.channel.list) && loadChannelOptions()
    ]);
  } finally {
    optionsLoading.value = false;
  }
}

function resetSearchForm() {
  resetForm(formRef.value);
}

function openDialog(row?: SmsTemplateRow) {
  void loadFormOptions();
  if (row) {
    isEdit.value = true;
    dialogTitle.value = "编辑模板";
    dialogFormModel.value = {
      id: String(row.id),
      name: row.name,
      code: row.code,
      content: row.content,
      category: row.category,
      status: row.status,
      channelId: row.channelId ? String(row.channelId) : null,
      remark: row.remark ?? "",
      providerTplByCode: parseProviderTplMap(row.providerTplMap ?? "")
    };
  } else {
    isEdit.value = false;
    dialogTitle.value = "添加模板";
    dialogFormModel.value = defaultTemplateForm();
  }
  dialogVisible.value = true;
}

async function handleSubmit() {
  const comp = templateFormRef.value;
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
      await smsTemplateAPI.update(data.id, data);
      notify.success("更新成功");
    } else {
      await smsTemplateAPI.create(data);
      notify.success("创建成功");
    }
    dialogVisible.value = false;
    await onSearch();
  } finally {
    submitting.value = false;
  }
}

async function handleDelete(row: SmsTemplateRow) {
  await smsTemplateAPI.remove(row.id);
  notify.success("删除成功");
  await onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      v-perms="SMS_PERMS.template.list"
      title="模板管理"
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
              aria-label="名称"
              placeholder="搜索模板名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="code">
            <el-input
              aria-label="编码"
              placeholder="搜索模板编码"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.code"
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
                v-for="(label, key) in TEMPLATE_STATUS_MAP"
                :key="key"
                :label="label"
                :value="key"
              />
            </el-select>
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
          v-perms="SMS_PERMS.template.create"
          @click="openDialog()"
          >添加模板</OwlButton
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
          <template #status="{ row }">
            <el-tag :type="templateStatusTag(row.status)">{{
              TEMPLATE_STATUS_MAP[row.status] ?? row.status
            }}</el-tag>
          </template>
          <template #category="{ row }">
            <el-tag>{{
              TEMPLATE_CATEGORY_MAP[row.category] ?? row.category
            }}</el-tag>
          </template>
          <template #operation="{ row }">
            <OwlAction
              action="edit"
              label="编辑"
              v-perms="SMS_PERMS.template.update"
              @click="openDialog(row)"
            />
            <el-popconfirm
              title="确定删除该模板？"
              @confirm="handleDelete(row)"
            >
              <template #reference>
                <OwlAction
                  v-perms="SMS_PERMS.template.delete"
                  action="delete"
                  label="删除"
                />
              </template>
            </el-popconfirm>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>

    <SmsAdminDialog v-model="dialogVisible" :title="dialogTitle" width="680px">
      <TemplateForm
        v-if="dialogVisible"
        ref="templateFormRef"
        :form-inline="dialogFormModel"
        :is-edit="isEdit"
        :provider-options="providerOptions"
        :channel-options="channelOptions"
        :options-loading="optionsLoading || providersLoading || channelsLoading"
      />
      <template #footer>
        <OwlButton intent="cancel" @click="dialogVisible = false">取消</OwlButton>
        <OwlButton
          intent="confirm"
          type="primary"
          :loading="submitting"
          v-perms="
            isEdit ? SMS_PERMS.template.update : SMS_PERMS.template.create
          "
          @click="handleSubmit"
          >确定</OwlButton
        >
      </template>
    </SmsAdminDialog>
  </div>
</template>
