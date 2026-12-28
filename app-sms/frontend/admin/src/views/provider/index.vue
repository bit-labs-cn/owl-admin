<script setup lang="ts">
import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { onMounted, ref, computed } from "vue";
import type { FormInstance } from "element-plus";
import { notify, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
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
  providerTypes.value =
    pickData<{ list: SmsProviderTypeInfo[] }>(res)?.list ?? [];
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
        notify.error("加载服务商详情失败");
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
  if (
    !isEdit.value &&
    dataList.value.some(r => r.code === comp.getFormData().code)
  ) {
    notify.warning("该服务商类型已存在，请直接编辑已有记录");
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
      notify.success("更新成功");
    } else {
      await smsProviderAPI.create(data);
      notify.success("创建成功");
    }
    dialogVisible.value = false;
    await onSearch();
  } finally {
    submitting.value = false;
  }
}

async function handleDelete(row: SmsProviderRow) {
  await smsProviderAPI.remove(row.id);
  notify.success("删除成功");
  await onSearch();
}

onMounted(() => {
  if (hasPerms(SMS_PERMS.provider.types)) void loadProviderTypes();
});
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      v-perms="SMS_PERMS.provider.list"
      title="服务商管理"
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
              placeholder="搜索服务商名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="code">
            <el-input
              aria-label="编码"
              placeholder="搜索服务商编码"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.code"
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
          v-perms="SMS_PERMS.provider.create"
          @click="openDialog()"
          >添加服务商</OwlButton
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
          <template #isEnabled="{ row }">
            <el-tag :type="row.isEnabled ? 'success' : 'info'">{{
              row.isEnabled ? "启用" : "禁用"
            }}</el-tag>
          </template>
          <template #operation="{ row }">
            <OwlAction
              action="edit"
              label="编辑"
              v-perms="[SMS_PERMS.provider.update, SMS_PERMS.provider.detail]"
              @click="openDialog(row)"
            />
            <el-popconfirm
              title="确定删除该服务商？"
              @confirm="handleDelete(row)"
            >
              <template #reference>
                <OwlAction
                  v-perms="SMS_PERMS.provider.delete"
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
        <OwlButton intent="cancel" @click="dialogVisible = false">取消</OwlButton>
        <OwlButton
          intent="confirm"
          type="primary"
          :loading="submitting"
          v-perms="
            isEdit ? SMS_PERMS.provider.update : SMS_PERMS.provider.create
          "
          @click="handleSubmit"
          >确定</OwlButton
        >
      </template>
    </SmsAdminDialog>
  </div>
</template>
