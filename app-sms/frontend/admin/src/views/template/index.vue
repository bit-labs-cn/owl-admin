<script setup lang="ts">
import {ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { ElMessage } from "element-plus";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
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
const { providerOptions, loading: providersLoading, loadProviderOptions } = useSmsProviderOptions();
const { channelOptions, loading: channelsLoading, loadChannelOptions } = useSmsChannelOptions();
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
    await Promise.all([loadProviderOptions(), loadChannelOptions()]);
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
      ElMessage.success("更新成功");
    } else {
      await smsTemplateAPI.create(data);
      ElMessage.success("创建成功");
    }
    dialogVisible.value = false;
    await onSearch();
  } finally {
    submitting.value = false;
  }
}

async function handleDelete(row: SmsTemplateRow) {
  await smsTemplateAPI.remove(row.id);
  ElMessage.success("删除成功");
  await onSearch();
}
</script>

<template>
  <div class="main">
    <el-form ref="formRef" :inline="true" :model="form" class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto">
      <el-form-item label="名称" prop="name">
        <el-input v-model="form.name" placeholder="模板名称" clearable class="!w-[140px]" />
      </el-form-item>
      <el-form-item label="编码" prop="code">
        <el-input v-model="form.code" placeholder="模板编码" clearable class="!w-[140px]" />
      </el-form-item>
      <el-form-item label="状态" prop="status">
        <el-select v-model="form.status" clearable placeholder="全部" class="!w-[120px]">
          <el-option v-for="(label, key) in TEMPLATE_STATUS_MAP" :key="key" :label="label" :value="key" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :icon="useRenderIcon('ri:search-line')" :loading="loading" @click="onSearch">搜索</el-button>
        <el-button :icon="useRenderIcon('ep:refresh')" @click="resetSearchForm">重置</el-button>
      </el-form-item>
    </el-form>

    <PureTableBar title="模板管理" :columns="columns" @refresh="onSearch">
      <template #buttons>
        <el-button type="primary" :icon="useRenderIcon('ri:add-circle-line')" @click="openDialog()">添加模板</el-button>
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
          <template #status="{ row }">
            <el-tag :type="templateStatusTag(row.status)">{{ TEMPLATE_STATUS_MAP[row.status] ?? row.status }}</el-tag>
          </template>
          <template #category="{ row }">
            <el-tag>{{ TEMPLATE_CATEGORY_MAP[row.category] ?? row.category }}</el-tag>
          </template>
          <template #operation="{ row }">
            <el-button link type="primary" :size="size" :icon="useRenderIcon('ep:edit')" @click="openDialog(row)">编辑</el-button>
            <el-popconfirm title="确定删除该模板？" @confirm="handleDelete(row)">
              <template #reference>
                <el-button link type="danger" :size="size" :icon="useRenderIcon('ep:delete')">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </pure-table>
      </template>
    </PureTableBar>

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
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleSubmit">确定</el-button>
      </template>
    </SmsAdminDialog>
  </div>
</template>
