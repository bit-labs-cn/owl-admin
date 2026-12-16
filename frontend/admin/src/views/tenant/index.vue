<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useTenantList } from "./useTenantList";
import { createColumns } from "./columns";
import TenantForm from "./TenantForm.vue";
import TenantMemberDialog from "./TenantMemberDialog.vue";
import TenantAdminDialog, {
  type TenantAdminFormData
} from "./TenantAdminDialog.vue";
import type { TenantFormData } from "./types";
import {
  tenantAPI,
  type TenantItem,
  type CreateTenantPayload,
  type UpdateTenantPayload,
  type SetTenantAdminPayload
} from "@bit-labs.cn/owl-admin-ui/api/tenant";
import { dialogService } from "@bit-labs.cn/owl-ui/components/ReDialog";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import { deviceDetection } from "@pureadmin/utils";
import { useUserStoreHook } from "@bit-labs.cn/owl-ui/store/modules/user";
import { usePublicHooks } from "../hooks";
import { ADMIN_PERMS } from "../../permissions";

import AddFill from "@iconify-icons/ri/add-circle-line";
import Refresh from "@iconify-icons/ep/refresh";
import EditPen from "@iconify-icons/ep/edit-pen";
import Delete from "@iconify-icons/ep/delete";
import User from "@iconify-icons/ri/user-3-fill";
import ShieldUser from "@iconify-icons/ri/shield-user-line";

defineOptions({ name: "SystemTenant" });

const formRef = ref();
const tableRef = ref();
const tenantFormRef = ref();
const tenantAdminRef = ref();

const { switchStyle } = usePublicHooks();

const {
  form,
  loading,
  dataList,
  pagination,
  switchLoadMap,
  onSearch,
  resetForm,
  onBeforeStatusChange,
  handleDelete,
  handleSizeChange,
  handleCurrentChange
} = useTenantList();

const columns = computed(() =>
  createColumns({
    switchLoadMap,
    switchStyle,
    onBeforeStatusChange,
    pagination
  })
);

function openMemberDialog(row: TenantItem) {
  dialogService.open({
    title: `【${row.name}】租户成员`,
    width: "760px",
    draggable: true,
    alignCenter: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () =>
      h(TenantMemberDialog, {
        tenantId: row.code,
        tenantName: row.name,
        onChanged: () => onSearch()
      })
  });
}

function openSetAdminDialog(row: TenantItem) {
  dialogService.open({
    title: `指定【${row.name}】超级管理员`,
    width: "520px",
    draggable: true,
    alignCenter: true,
    fullscreen: deviceDetection(),
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () =>
      h(TenantAdminDialog, {
        ref: tenantAdminRef,
        tenant: row
      }),
    beforeSure: done => {
      const FormRef = tenantAdminRef.value.getRef();
      const curData = tenantAdminRef.value.getFormData() as TenantAdminFormData;
      FormRef.validate(valid => {
        if (!valid) return;
        const payload: SetTenantAdminPayload =
          curData.mode === "existing"
            ? { userId: curData.userId }
            : {
                username: curData.username.trim(),
                password: curData.password
              };
        tenantAPI.setTenantAdmin(row.code, payload).then(() => {
          done();
          onSearch();
        });
      });
    }
  });
}

function openDialog(title = "新增", row?: TenantItem) {
  dialogService.open({
    title: `${title}租户`,
    props: {
      formInline: {
        isEdit: Boolean(row),
        code: row?.code ?? "",
        name: row?.name ?? "",
        status: row?.status ?? 1,
        isPlatform: row?.isPlatform ?? false,
        contactName: row?.contactName ?? "",
        contactPhone: row?.contactPhone ?? "",
        remark: row?.remark ?? "",
        adminMode: "create",
        adminUserId: "",
        adminUsername: "",
        adminPassword: ""
      } satisfies TenantFormData
    },
    width: "560px",
    draggable: true,
    fullscreen: deviceDetection(),
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: ({ options }) =>
      h(TenantForm, {
        ref: tenantFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const FormRef = tenantFormRef.value.getRef();
      const curData = tenantFormRef.value.getFormData() as TenantFormData;

      function finish() {
        done();
        onSearch();
        void useUserStoreHook().fetchMyTenants();
      }

      FormRef.validate(valid => {
        if (!valid) return;
        if (title === "新增") {
          const payload: CreateTenantPayload = {
            code: curData.code.trim(),
            name: curData.name.trim(),
            status: curData.status,
            contactName: curData.contactName.trim(),
            contactPhone: curData.contactPhone.trim(),
            remark: curData.remark.trim()
          };
          if (curData.adminMode === "existing") {
            payload.adminUserId = curData.adminUserId;
          } else {
            payload.adminUsername = curData.adminUsername.trim();
            payload.adminPassword = curData.adminPassword;
          }
          tenantAPI.createTenant(payload).then(() => finish());
        } else {
          const payload: UpdateTenantPayload = {
            code: curData.code,
            name: curData.name.trim(),
            status: curData.status,
            contactName: curData.contactName.trim(),
            contactPhone: curData.contactPhone.trim(),
            remark: curData.remark.trim()
          };
          tenantAPI.updateTenant(curData.code, payload).then(() => finish());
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
      <el-form-item label="租户编码：" prop="code">
        <el-input
          v-model="form.code"
          placeholder="请输入租户编码"
          clearable
          class="!w-[180px]"
          @keyup.enter="onSearch"
        />
      </el-form-item>
      <el-form-item label="租户名称：" prop="name">
        <el-input
          v-model="form.name"
          placeholder="请输入租户名称"
          clearable
          class="!w-[200px]"
          @keyup.enter="onSearch"
        />
      </el-form-item>
      <el-form-item label="状态：" prop="status">
        <el-select
          v-model="form.status"
          placeholder="请选择"
          clearable
          class="!w-[150px]"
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

    <PureTableBar title="租户管理" :columns="columns" @refresh="onSearch">
      <template #buttons>
        <Perms :value="ADMIN_PERMS.tenant.create">
          <el-button
            type="primary"
            :icon="useRenderIcon(AddFill)"
            @click="openDialog()"
          >
            新增租户
          </el-button>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <pure-table
          border
          ref="tableRef"
          adaptive
          :adaptiveConfig="{ offsetBottom: 108 }"
          align-whole="center"
          table-layout="auto"
          row-key="code"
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
            <Perms :value="ADMIN_PERMS.tenant.members">
              <el-button
                class="reset-margin"
                link
                type="primary"
                :size="size"
                :icon="useRenderIcon(User)"
                @click="openMemberDialog(row)"
              >
                成员
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.tenant.setAdmin">
              <el-button
                class="reset-margin"
                link
                type="primary"
                :size="size"
                :icon="useRenderIcon(ShieldUser)"
                @click="openSetAdminDialog(row)"
              >
                超管
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.tenant.update">
              <el-button
                class="reset-margin"
                link
                type="primary"
                :size="size"
                :icon="useRenderIcon(EditPen)"
                @click="openDialog('修改', row)"
              >
                修改
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.tenant.delete">
              <el-popconfirm
                :title="`是否确认删除租户 ${row.name} ？`"
                :disabled="row.isPlatform"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <el-button
                    class="reset-margin"
                    link
                    type="danger"
                    :size="size"
                    :disabled="row.isPlatform"
                    :icon="useRenderIcon(Delete)"
                  >
                    删除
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
