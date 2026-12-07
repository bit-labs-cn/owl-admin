<script setup lang="ts">
import { onMounted, ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { ElMessage } from "element-plus";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import {
  smsProviderAPI,
  type SmsProviderDetail,
  type SmsProviderRow,
  type SmsProviderTypeInfo
} from "../../api/sms/provider";
import { pickData } from "../../utils/page";
import { createProviderColumns } from "./columns";
import { useProviderList } from "./useProviderList";
import ProviderForm from "./ProviderForm.vue";
import SmsAdminDialog from "../../components/SmsAdminDialog.vue";
import { defaultProviderForm, type ProviderFormData } from "./types";

defineOptions({ name: "SmsProvider" });

const formRef = ref<FormInstance>();
const providerFormRef = ref<InstanceType<typeof ProviderForm>>();
const providerTypes = ref<SmsProviderTypeInfo[]>([]);
const columns = computed(() => createProviderColumns(pagination));
const {
  form,
  dataList,
  loading,
  pagination,
  onSearch,
  resetForm,
  handleSizeChange,
  handleCurrentChange
} = useProviderList();

const dialogVisible = ref(false);
const dialogTitle = ref("添加服务商");
const submitting = ref(false);
const isEdit = ref(false);
const detailLoading = ref(false);
const dialogFormModel = ref<ProviderFormData>(defaultProviderForm());
const existingCodes = computed(() => dataList.value.map(r => r.code));

async function loadProviderTypes() {
  const res = await smsProviderAPI.listTypes();
  providerTypes.value = pickData<{ list: SmsProviderTypeInfo[] }>(res)?.list ?? [];
}

function resetSearchForm() {
  resetForm(formRef.value);
}

async function openDialog(row?: SmsProviderRow) {
  if (row) {
    isEdit.value = true;
    dialogTitle.value = "编辑服务商";
    detailLoading.value = true;
    dialogVisible.value = true;
    try {
      const res = await smsProviderAPI.detail(row.id);
      const d = pickData<SmsProviderDetail>(res);
      if (!d) {
        ElMessage.error("加载服务商详情失败");
        dialogVisible.value = false;
        return;
      }
      dialogFormModel.value = {
        id: d.id,
        name: d.name,
        code: d.code,
        config: d.config ?? {},
        isEnabled: d.isEnabled,
        remark: d.remark ?? ""
      };
    } finally {
      detailLoading.value = false;
    }
  } else {
    isEdit.value = false;
    dialogTitle.value = "添加服务商";
    dialogFormModel.value = defaultProviderForm();
    dialogVisible.value = true;
  }
}

async function handleSubmit() {
  const comp = providerFormRef.value;
  if (!comp) return;
  if (!isEdit.value && dataList.value.some(r => r.code === comp.getFormData().code)) {
    ElMessage.warning("该服务商类型已存在，请直接编辑已有记录");
    return;
  }
  try {
    await comp.getRef()?.validate();
  } catch {
    return;
  }
  const data = comp.getFormData();
  submitting.value = true;
  try {
    if (isEdit.value && data.id) {
      await smsProviderAPI.update(data.id, data);
      ElMessage.success("更新成功");
    } else {
      await smsProviderAPI.create(data);
      ElMessage.success("创建成功");
    }
    dialogVisible.value = false;
    await onSearch();
  } finally {
    submitting.value = false;
  }
}

async function handleDelete(row: SmsProviderRow) {
  await smsProviderAPI.remove(row.id);
  ElMessage.success("删除成功");
  await onSearch();
}

onMounted(() => loadProviderTypes());
</script>

<template>
  <div class="main">
    <el-form ref="formRef" :inline="true" :model="form" class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto">
      <el-form-item label="名称" prop="name">
        <el-input v-model="form.name" placeholder="服务商名称" clearable class="!w-[160px]" />
      </el-form-item>
      <el-form-item label="编码" prop="code">
        <el-input v-model="form.code" placeholder="服务商编码" clearable class="!w-[140px]" />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :icon="useRenderIcon('ri:search-line')" :loading="loading" @click="onSearch">搜索</el-button>
        <el-button :icon="useRenderIcon('ep:refresh')" @click="resetSearchForm">重置</el-button>
      </el-form-item>
    </el-form>

    <PureTableBar title="服务商管理" :columns="columns" @refresh="onSearch">
      <template #buttons>
        <el-button type="primary" :icon="useRenderIcon('ri:add-circle-line')" @click="openDialog()">添加服务商</el-button>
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
          <template #isEnabled="{ row }">
            <el-tag :type="row.isEnabled ? 'success' : 'info'">{{ row.isEnabled ? "启用" : "禁用" }}</el-tag>
          </template>
          <template #operation="{ row }">
            <el-button link type="primary" :size="size" :icon="useRenderIcon('ep:edit')" @click="openDialog(row)">编辑</el-button>
            <el-popconfirm title="确定删除该服务商？" @confirm="handleDelete(row)">
              <template #reference>
                <el-button link type="danger" :size="size" :icon="useRenderIcon('ep:delete')">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </pure-table>
      </template>
    </PureTableBar>

    <SmsAdminDialog v-model="dialogVisible" :title="dialogTitle" width="640px">
      <div v-loading="detailLoading">
        <ProviderForm
          v-if="dialogVisible && !detailLoading"
          ref="providerFormRef"
          :form-inline="dialogFormModel"
          :is-edit="isEdit"
          :provider-types="providerTypes"
          :existing-codes="dataList.map(row => row.code)"
        />
      </div>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleSubmit">确定</el-button>
      </template>
    </SmsAdminDialog>
  </div>
</template>
