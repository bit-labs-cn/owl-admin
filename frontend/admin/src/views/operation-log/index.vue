<script setup lang="ts">
import { ref, computed, h } from "vue";
import { useOperationLogList } from "./useOperationLogList";
import { createColumns } from "./columns";
import OperationLogDetail from "./OperationLogDetail.vue";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { useUserStoreHook } from "@bit-labs.cn/owl-ui/core";
import { ADMIN_PERMS } from "../../permissions";

const dialogService = useDialog();

defineOptions({
  name: "SystemOperationLog"
});

const formRef = ref();
const tableRef = ref();
const userStore = useUserStoreHook();
const isPlatformMode = computed(
  () => userStore.isSuperAdmin && !userStore.currentTenantId
);
const {
  form,
  loading,
  dataList,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useOperationLogList();
const columns = computed(() => createColumns(pagination));

function openDetail(row) {
  dialogService.open({
    title: "操作日志详情",
    width: "720px",
    draggable: true,
    alignCenter: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () => h(OperationLogDetail, { log: row })
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="操作日志"
      description="查看接口调用、请求耗时和操作详情"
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
          <el-form-item v-if="isPlatformMode" prop="tenantId">
            <el-select
              aria-label="所属租户"
              placeholder="全部租户"
              v-model="form.tenantId"
              clearable
              filterable
              class="!w-[138px]"
            >
              <el-option label="平台全局" value="__platform__" />
              <el-option
                v-for="item in userStore.tenants"
                :key="item.code"
                :label="`${item.name} (${item.code})`"
                :value="item.code"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="userType">
            <el-select
              aria-label="操作身份"
              placeholder="全部身份"
              v-model="form.userType"
              clearable
              class="!w-[138px]"
            >
              <el-option label="平台管理员" value="super_admin" />
              <el-option label="授权组织超管" value="delegated_admin" />
              <el-option label="租户超管" value="tenant_admin" />
              <el-option label="普通用户" value="user" />
            </el-select>
          </el-form-item>
          <el-form-item prop="userName">
            <el-input
              aria-label="操作人"
              placeholder="搜索操作人"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.userName"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="path">
            <el-input
              aria-label="请求路径"
              placeholder="搜索请求路径"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.path"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="method">
            <el-select
              aria-label="请求方法"
              placeholder="全部请求方法"
              v-model="form.method"
              clearable
              class="!w-[170px]"
            >
              <el-option label="GET" value="GET" />
              <el-option label="POST" value="POST" />
              <el-option label="PUT" value="PUT" />
              <el-option label="DELETE" value="DELETE" />
            </el-select>
          </el-form-item>
          <el-form-item prop="status">
            <el-select
              aria-label="状态码"
              placeholder="全部状态码"
              v-model="form.status"
              clearable
              class="!w-[138px]"
            >
              <el-option label="200" :value="200" />
              <el-option label="400" :value="400" />
              <el-option label="500" :value="500" />
            </el-select>
          </el-form-item>
          <el-form-item label="操作时间：" prop="createdAt">
            <el-date-picker
              v-model="form.createdAt"
              type="datetimerange"
              range-separator="至"
              start-placeholder="开始时间"
              end-placeholder="结束时间"
              value-format="YYYY-MM-DD HH:mm:ss"
              class="!w-[360px]"
              clearable
            />
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" native-type="submit">
              搜索
            </OwlButton>
            <OwlButton intent="reset" plain @click="resetForm(formRef)"> 重置 </OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          align-whole="left"
          row-key="id"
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
            <Perms :value="ADMIN_PERMS.monitor.operationLogs">
              <OwlAction action="view" label="详情" @click="openDetail(row)" />
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
