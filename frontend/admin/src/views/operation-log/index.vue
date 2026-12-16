<script setup lang="ts">
import { ref, computed, h } from "vue";
import { useOperationLogList } from "./useOperationLogList";
import { createColumns } from "./columns";
import OperationLogDetail from "./OperationLogDetail.vue";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { dialogService } from "@bit-labs.cn/owl-ui/components/ReDialog";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import { useUserStoreHook } from "@bit-labs.cn/owl-ui/store/modules/user";
import { ADMIN_PERMS } from "../../permissions";

import Refresh from "@iconify-icons/ep/refresh";
import View from "@iconify-icons/ep/view";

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
  <div class="main">
    <el-form
      ref="formRef"
      :inline="true"
      :model="form"
      class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto"
    >
      <el-form-item v-if="isPlatformMode" label="所属租户：" prop="tenantId">
        <el-select
          v-model="form.tenantId"
          placeholder="全部租户"
          clearable
          filterable
          class="!w-[170px]"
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
      <el-form-item label="操作身份：" prop="userType">
        <el-select
          v-model="form.userType"
          placeholder="全部身份"
          clearable
          class="!w-[140px]"
        >
          <el-option label="平台管理员" value="super_admin" />
          <el-option label="授权组织超管" value="delegated_admin" />
          <el-option label="租户超管" value="tenant_admin" />
          <el-option label="普通用户" value="user" />
        </el-select>
      </el-form-item>
      <el-form-item label="操作人：" prop="userName">
        <el-input
          v-model="form.userName"
          placeholder="请输入操作人"
          clearable
          class="!w-[160px]"
        />
      </el-form-item>
      <el-form-item label="请求路径：" prop="path">
        <el-input
          v-model="form.path"
          placeholder="请输入请求路径"
          clearable
          class="!w-[180px]"
        />
      </el-form-item>
      <el-form-item label="请求方法：" prop="method">
        <el-select
          v-model="form.method"
          placeholder="请选择"
          clearable
          class="!w-[100px]"
        >
          <el-option label="GET" value="GET" />
          <el-option label="POST" value="POST" />
          <el-option label="PUT" value="PUT" />
          <el-option label="DELETE" value="DELETE" />
        </el-select>
      </el-form-item>
      <el-form-item label="状态码：" prop="status">
        <el-select
          v-model="form.status"
          placeholder="请选择"
          clearable
          class="!w-[100px]"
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

    <PureTableBar title="操作日志" :columns="columns" @refresh="onSearch">
      <template v-slot="{ size, dynamicColumns }">
        <pure-table
          border
          ref="tableRef"
          adaptive
          :adaptiveConfig="{ offsetBottom: 108 }"
          align-whole="center"
          row-key="id"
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
            <Perms :value="ADMIN_PERMS.monitor.operationLogs">
              <el-button
                class="reset-margin"
                link
                type="primary"
                :size="size"
                :icon="useRenderIcon(View)"
                @click="openDetail(row)"
              >
                详情
              </el-button>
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
