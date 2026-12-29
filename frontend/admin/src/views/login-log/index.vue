<script setup lang="ts">
import { ref, computed, h } from "vue";
import { useLoginLogList } from "./useLoginLogList";
import { createColumns } from "./columns";
import LoginLogDetail from "./LoginLogDetail.vue";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { ADMIN_PERMS } from "../../permissions";

const dialogService = useDialog();

defineOptions({
  name: "SystemLoginLog"
});

const formRef = ref();
const tableRef = ref();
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
} = useLoginLogList();
const columns = computed(() => createColumns(pagination));

function openDetail(row) {
  dialogService.open({
    title: "登录日志详情",
    width: "720px",
    draggable: true,
    alignCenter: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () => h(LoginLogDetail, { log: row })
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="登录日志"
      description="按账号、时间和登录结果查找访问记录"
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
          <el-form-item prop="userName">
            <el-input
              aria-label="用户名"
              placeholder="搜索用户名"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.userName"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="ip">
            <el-input
              aria-label="IP 地址"
              placeholder="搜索IP 地址"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.ip"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="userType">
            <el-select
              aria-label="用户类型"
              placeholder="全部用户类型"
              v-model="form.userType"
              clearable
              class="!w-[170px]"
            >
              <el-option label="普通用户" value="user" />
              <el-option label="超管" value="super_admin" />
            </el-select>
          </el-form-item>
          <el-form-item label="登录时间：" prop="loginTime">
            <el-date-picker
              v-model="form.loginTime"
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
            <Perms :value="ADMIN_PERMS.monitor.loginLogs">
              <OwlAction action="view" label="详情" @click="openDetail(row)" />
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
