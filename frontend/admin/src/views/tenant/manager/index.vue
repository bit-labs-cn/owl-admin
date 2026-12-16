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
import { dialogService } from "@bit-labs.cn/owl-ui/components/ReDialog";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import { deviceDetection } from "@pureadmin/utils";
import { usePublicHooks } from "../../hooks";
import { ADMIN_PERMS } from "../../../permissions";

import AddFill from "@iconify-icons/ri/add-circle-line";
import Refresh from "@iconify-icons/ep/refresh";
import EditPen from "@iconify-icons/ep/edit-pen";
import Delete from "@iconify-icons/ep/delete";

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
    width: "560px",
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
      const curData = managerFormRef.value.getFormData() as TenantManagerFormData;
      FormRef.validate(async valid => {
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
  <div class="main">
    <el-form
      ref="formRef"
      :inline="true"
      :model="form"
      class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto"
    >
      <el-form-item label="授权用户：" prop="username">
        <el-input
          v-model="form.username"
          placeholder="请输入账号或昵称"
          clearable
          class="!w-[180px]"
        />
      </el-form-item>
      <el-form-item label="可管理组织：" prop="tenantCode">
        <el-select
          v-model="form.tenantCode"
          placeholder="全部组织"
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
      <el-form-item label="授权状态：" prop="status">
        <el-select
          v-model="form.status"
          placeholder="请选择"
          clearable
          class="!w-[120px]"
        >
          <el-option label="已启用" :value="1" />
          <el-option label="已停用" :value="2" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button
          type="primary"
          :icon="useRenderIcon('ri:search-line')"
          :loading="loading"
          @click="onSearch"
        >
          搜索
        </el-button>
        <el-button :icon="useRenderIcon(Refresh)" @click="resetForm(formRef)">
          重置
        </el-button>
      </el-form-item>
    </el-form>

    <PureTableBar
      title="租户授权"
      :columns="columns"
      @refresh="onSearch"
    >
      <template #buttons>
        <Perms :value="ADMIN_PERMS.tenantManager.create">
          <el-button
            type="primary"
            :icon="useRenderIcon(AddFill)"
            @click="openDialog('新增组织授权')"
          >
            分配组织权限
          </el-button>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <pure-table
          ref="tableRef"
          adaptive
          :adaptiveConfig="{ offsetBottom: 108 }"
          align-whole="center"
          row-key="userId"
          showOverflowTooltip
          table-layout="auto"
          :loading="loading"
          :size="size"
          :data="dataList"
          :columns="dynamicColumns"
          :pagination="{ ...pagination, size }"
          :header-cell-style="{
            background: 'var(--el-fill-color-light)',
            color: 'var(--el-text-color-primary)'
          }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.tenantManager.update">
              <el-button
                class="reset-margin"
                link
                type="primary"
                :size="size"
                :icon="useRenderIcon(EditPen)"
                @click="openDialog('编辑可管理组织', row)"
              >
                分配组织
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.tenantManager.delete">
              <el-popconfirm
                :title="`确认撤销【${row.username}】的全部组织管理授权吗？`"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <el-button
                    class="reset-margin"
                    link
                    type="danger"
                    :size="size"
                    :icon="useRenderIcon(Delete)"
                  >
                    撤销
                  </el-button>
                </template>
              </el-popconfirm>
            </Perms>
          </template>
        </pure-table>
      </template>
    </PureTableBar>
  </div>
</template>

<style lang="scss" scoped>
:deep(.el-table__inner-wrapper::before) {
  height: 0;
}

.search-form {
  :deep(.el-form-item) {
    margin-bottom: 12px;
  }
}
</style>
