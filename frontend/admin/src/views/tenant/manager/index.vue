<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useTenantManagerList } from "./useTenantManagerList";
import { createColumns } from "./columns";
import TenantManagerForm from "./TenantManagerForm.vue";
import type { TenantManagerFormData } from "./types";
import {
  tenantManagerAPI,
  type TenantManagerGrantView
} from "@bit-labs.cn/owl-admin-ui/api/tenant";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { deviceDetection } from "@pureadmin/utils";
import { usePublicHooks } from "../../hooks";
import { ADMIN_PERMS } from "../../../permissions";


const dialogService = useDialog();

defineOptions({ name: "TenantManager" });

const formRef = ref();
const tableRef = ref();
const managerFormRef = ref();

const { switchStyle } = usePublicHooks();

const {
  form,
  loading,
  dataList,
  tenantOptions,
  pagination,
  switchLoadMap,
  onSearch,
  loadOptions,
  resetForm,
  onBeforeStatusChange,
  handleDelete,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useTenantManagerList();

const columns = computed(() =>
  createColumns({
    switchLoadMap,
    switchStyle,
    onBeforeStatusChange,
    pagination
  })
);

function openDialog(title: string, row?: TenantManagerGrantView) {
  void loadOptions();
  const isEdit = Boolean(row);
  dialogService.open({
    title,
    width: "min(700px, 94vw)",
    draggable: true,
    alignCenter: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () =>
      h(TenantManagerForm, {
        ref: managerFormRef,
        isEdit,
        tenantOptions: tenantOptions.value,
        readonlyUsername: row
          ? row.nickname
            ? `${row.nickname} (${row.username})`
            : row.username
          : "",
        initialData: row
          ? {
              mode: "existing",
              userId: row.userId,
              username: row.username,
              nickname: row.nickname ?? "",
              tenantCodes: [...(row.tenantCodes ?? [])],
              status: row.status ?? 1,
              remark: row.remark ?? ""
            }
          : undefined
      }),
    beforeSure: done => {
      const FormRef = managerFormRef.value.getRef();
      const curData =
        managerFormRef.value.getFormData() as TenantManagerFormData;
      return FormRef.validate(async valid => {
        if (!valid) return;
        const res = isEdit
          ? await tenantManagerAPI.updateManager(row!.userId, {
              tenantCodes: curData.tenantCodes,
              status: curData.status,
              remark: curData.remark
            })
          : await tenantManagerAPI.saveManager(
              curData.mode === "existing"
                ? {
                    userId: curData.userId,
                    tenantCodes: curData.tenantCodes,
                    status: curData.status,
                    remark: curData.remark
                  }
                : {
                    username: curData.username.trim(),
                    password: curData.password,
                    nickname: curData.nickname.trim(),
                    phone: curData.phone.trim(),
                    email: curData.email.trim(),
                    tenantCodes: curData.tenantCodes,
                    status: curData.status,
                    remark: curData.remark
                  }
            );
        if (res.success) {
          done();
          void onSearch();
        }
      });
    }
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="租户授权"
      description="查看和调整租户可用的功能权限"
      :total="pagination.total"
      :loading="loading"
      :columns="columns"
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
          <el-form-item prop="username">
            <el-input
              aria-label="授权用户"
              placeholder="搜索账号或昵称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.username"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="tenantCode">
            <el-select
              aria-label="可管理组织"
              placeholder="全部组织"
              v-model="form.tenantCode"
              clearable
              filterable
              class="!w-[200px]"
            >
              <el-option
                v-for="item in tenantOptions"
                :key="item.code"
                :label="`${item.name} (${item.code})`"
                :value="item.code"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="status">
            <el-select
              aria-label="授权状态"
              placeholder="全部授权状态"
              v-model="form.status"
              clearable
              class="!w-[170px]"
            >
              <el-option label="已启用" :value="1" />
              <el-option label="已停用" :value="2" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" native-type="submit">
              搜索
            </OwlButton>
            <OwlButton intent="reset" plain @click="resetForm(formRef)"> 重置 </OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #buttons>
        <Perms :value="ADMIN_PERMS.tenantManager.create">
          <OwlButton
            intent="permissions"
            type="primary"
            @click="openDialog('新增组织授权')"
          >
            分配组织权限
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          align-whole="left"
          row-key="userId"
          showOverflowTooltip
          table-layout="auto"
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.tenantManager.update">
              <OwlButton
                intent="organization"
                class="reset-margin"
                link
                type="primary"
                :size="size"
                @click="openDialog('编辑可管理组织', row)"
              >
                分配组织
              </OwlButton>
            </Perms>
            <Perms :value="ADMIN_PERMS.tenantManager.delete">
              <el-popconfirm
                :title="`确认撤销【${row.username}】的全部组织管理授权吗？`"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <OwlButton
                    intent="revoke"
                    class="reset-margin"
                    link
                    type="danger"
                    :size="size"
                  >
                    撤销
                  </OwlButton>
                </template>
              </el-popconfirm>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
