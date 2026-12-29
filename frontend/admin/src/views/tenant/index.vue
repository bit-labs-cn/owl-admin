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
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { deviceDetection } from "@pureadmin/utils";
import { useUserStoreHook } from "@bit-labs.cn/owl-ui/core";
import { usePublicHooks } from "../hooks";
import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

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
  tableSort,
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
    width: "min(640px, 94vw)",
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
      return FormRef.validate(valid => {
        if (!valid) return;
        const payload: SetTenantAdminPayload =
          curData.mode === "existing"
            ? { userId: curData.userId }
            : {
                username: curData.username.trim(),
                password: curData.password
              };
        return tenantAPI.setTenantAdmin(row.code, payload).then(() => {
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
    width: "min(700px, 94vw)",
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

      return FormRef.validate(valid => {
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
          return tenantAPI.createTenant(payload).then(() => finish());
        } else {
          const payload: UpdateTenantPayload = {
            code: curData.code,
            name: curData.name.trim(),
            status: curData.status,
            contactName: curData.contactName.trim(),
            contactPhone: curData.contactPhone.trim(),
            remark: curData.remark.trim()
          };
          return tenantAPI.updateTenant(curData.code, payload).then(() => finish());
        }
      });
    }
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="租户管理"
      description="管理租户资料、管理员和成员"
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
          <el-form-item prop="code">
            <el-input
              aria-label="租户编码"
              placeholder="搜索租户编码"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.code"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="name">
            <el-input
              aria-label="租户名称"
              placeholder="搜索租户名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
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
        <Perms :value="ADMIN_PERMS.tenant.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增租户
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          align-whole="left"
          table-layout="auto"
          row-key="code"
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.tenant.members">
              <OwlAction
                action="members"
                label="成员"
                @click="openMemberDialog(row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.tenant.setAdmin">
              <OwlButton
                intent="permissions"
                class="reset-margin"
                link
                type="primary"
                :size="size"
                @click="openSetAdminDialog(row)"
              >
                超管
              </OwlButton>
            </Perms>
            <Perms :value="ADMIN_PERMS.tenant.update">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.tenant.delete">
              <el-popconfirm
                :title="`是否确认删除租户 ${row.name} ？`"
                :disabled="row.isPlatform"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <OwlAction
                    action="delete"
                    label="删除"
                    :disabled="row.isPlatform"
                  />
                </template>
              </el-popconfirm>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
