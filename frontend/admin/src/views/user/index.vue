<script setup lang="ts">
import DirectoryViews from "../DirectoryViews.vue";
import DirectorySummary from "../DirectorySummary.vue";
import AppliedFilters from "../AppliedFilters.vue";
import { UserStatus } from "./types";
import { ref, computed } from "vue";
import DeptTree from "./DeptTree.vue";
import { useUserList } from "./useUserList";
import { createColumns } from "./columns";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { usePublicHooks } from "../hooks";
import { ADMIN_PERMS } from "../../permissions";
import { hasPerms } from "@bit-labs.cn/owl-ui/core";


defineOptions({
  name: "SystemUser"
});

const treeRef = ref();
const formRef = ref();
const tableRef = ref();

const { switchStyle } = usePublicHooks();

const {
  applied,
  appliedDepartment,
  form,
  sourceOptions,
  sourceLabelMap,
  loading,
  dataList,
  treeData,
  treeLoading,
  selectedNum,
  pagination,
  switchLoadMap,
  onSearch,
  resetForm,
  onbatchDel,
  onBatchChangeStatus,
  openBatchRoleDialog,
  openBatchDeptDialog,
  openDialog,
  openImportDialog,
  onTreeSelect,
  handleDelete,
  handleReset,
  handleRole,
  handleIdentities,
  onChange,
  tableSort,
  handleSizeChange,
  onSelectionCancel,
  handleCurrentChange,
  handleSelectionChange
} = useUserList(tableRef, treeRef);

const statuses = [
  { value: String(UserStatus.Enabled), label: "已启用" },
  { value: String(UserStatus.Disabled), label: "已停用" },
  { value: String(UserStatus.Pending), label: "待审核" }
];

function submitFilters() {
  pagination.currentPage = 1;
  return onSearch();
}

function removeFilter(key: string) {
  if (!(key in applied.value)) return;
  Object.assign(form, applied.value, { [key]: "" });
  if (key === "deptId") {
    treeRef.value?.onTreeReset();
    onTreeSelect({ id: "", name: "", selected: false });
    return;
  }
  submitFilters();
}

const columns = computed(() =>
  createColumns({
    switchLoadMap,
    switchStyle,
    onChange,
    pagination,
    sourceLabelMap: sourceLabelMap.value
  })
);
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      class="user-directory"
      title="用户管理"
      description="按部门查找成员，管理账号、角色与访问状态"
      :total="pagination.total"
      :loading="loading"
      :columns="columns"
      @refresh="onSearch"
    >
      <template #aside>
        <DeptTree
          ref="treeRef"
          :treeData="treeData"
          :treeLoading="treeLoading"
          @tree-select="onTreeSelect"
        />
      </template>
      <template #title>
        <DirectoryViews
          :statuses="statuses"
          :active="applied.status || ''"
          @select="value => { form.status = value; submitFilters(); }"
        />
      </template>
      <template #summary>
        <DirectorySummary
          icon="ri:group-line"
          pending
          title="用户总数"
          :filtered="Object.values(applied).some(Boolean)"
          :rows="dataList"
          :total="pagination.total"
          :loading="loading"
          :enabled="UserStatus.Enabled"
          :other="UserStatus.Pending"
          other-label="待审核"
        />
      </template>
      <template #activeFilters>
        <AppliedFilters
          :query="applied"
          :labels="{ username: '用户', phone: '手机', status: '状态', source: '来源', deptId: '部门' }"
          :statuses="statuses"
          :sources="sourceOptions"
          :department="appliedDepartment"
          @remove="removeFilter"
        />
      </template>
      <template #filters>
        <OwlSearchBar
          @submit.prevent="submitFilters"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="username">
            <el-input
              aria-label="用户名称"
              placeholder="搜索用户名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.username"
              clearable
              class="!w-[158px]"
            />
          </el-form-item>
          <el-form-item prop="phone">
            <el-input
              aria-label="手机号码"
              placeholder="搜索手机号码"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.phone"
              clearable
              class="!w-[158px]"
            />
          </el-form-item>
          <el-form-item class="owl-view-select" prop="status">
            <el-select
              aria-label="状态"
              placeholder="全部状态"
              v-model="form.status"
              clearable
              class="!w-[124px]"
            >
              <el-option
                v-for="option in statuses"
                :key="option.value"
                :label="option.label"
                :value="option.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="source">
            <el-select
              aria-label="来源"
              placeholder="全部来源"
              v-model="form.source"
              clearable
              class="!w-[124px]"
            >
              <el-option
                v-for="item in sourceOptions"
                :key="item.value"
                :label="item.label"
                :value="item.value"
              />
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
        <Perms :value="ADMIN_PERMS.user.import">
          <OwlButton
            intent="import"
            @click="openImportDialog"
          >
            批量导入
          </OwlButton>
        </Perms>
        <Perms :value="ADMIN_PERMS.user.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增用户
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <div
          v-if="selectedNum > 0"
          v-motion-fade
          class="owl-batch-actions"
        >
          <span>
            已选 {{ selectedNum }} 项
          </span>
          <OwlButton intent="reset" type="primary" text @click="onSelectionCancel">
            取消选择
          </OwlButton>
          <Perms :value="ADMIN_PERMS.user.batchChangeStatus">
            <OwlButton intent="enable" type="success" text @click="onBatchChangeStatus(1)">
              批量启用
            </OwlButton>
            <OwlButton intent="disable" type="warning" text @click="onBatchChangeStatus(2)">
              批量停用
            </OwlButton>
          </Perms>
          <Perms :value="ADMIN_PERMS.user.batchAssignRoles">
            <OwlButton intent="role" type="primary" text @click="openBatchRoleDialog">
              批量改角色
            </OwlButton>
          </Perms>
          <Perms :value="ADMIN_PERMS.user.batchAssignDept">
            <OwlButton intent="organization" type="primary" text @click="openBatchDeptDialog">
              批量改部门
            </OwlButton>
          </Perms>
          <Perms :value="ADMIN_PERMS.user.batchDelete">
            <OwlButton intent="delete" type="danger" text @click="onbatchDel">
              批量删除
            </OwlButton>
          </Perms>
        </div>
        <OwlTable
          ref="tableRef"
          row-key="id"
          height="100%"
          align-whole="left"
          table-layout="fixed"
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @selection-change="handleSelectionChange"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <div class="flex items-center justify-start whitespace-nowrap">
              <Perms :value="ADMIN_PERMS.user.update">
                <OwlAction
                  action="edit"
                  label="修改"
                  @click="openDialog('修改', row)"
                />
              </Perms>
              <Perms :value="ADMIN_PERMS.user.assignRoles">
                <OwlAction
                  action="role"
                  label="角色"
                  @click="handleRole(row)"
                />
              </Perms>
              <el-dropdown
                v-if="
                  hasPerms(ADMIN_PERMS.user.getIdentities) ||
                  hasPerms(ADMIN_PERMS.user.resetPassword) ||
                  hasPerms(ADMIN_PERMS.user.delete)
                "
                trigger="click"
              >
                <OwlButton
                  intent="more"
                  class="ml-1"
                  link
                  type="info"
                  :size="size"
                  title="更多操作"
                  aria-label="更多操作"
                >
                  更多
                </OwlButton>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                      v-if="hasPerms(ADMIN_PERMS.user.getIdentities)"
                      @click="handleIdentities(row)"
                    >
                      <OwlButton
                        intent="link"
                        link
                        type="info"
                        :size="size"
                      >
                        第三方账号
                      </OwlButton>
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="hasPerms(ADMIN_PERMS.user.resetPassword)"
                      @click="handleReset(row)"
                    >
                      <OwlButton
                        intent="resetSecret"
                        link
                        type="warning"
                        :size="size"
                      >
                        重置密码
                      </OwlButton>
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="hasPerms(ADMIN_PERMS.user.delete)"
                      :divided="hasPerms(ADMIN_PERMS.user.getIdentities) || hasPerms(ADMIN_PERMS.user.resetPassword)"
                      @click="handleDelete(row)"
                    >
                      <span class="text-[var(--el-color-danger)]">删除用户</span>
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>

<style lang="scss" scoped>
:deep(.user-name) {
  display: flex;
  align-items: center;
  gap: 9px;
  color: var(--el-text-color-primary);
  font-weight: 600;
}
:deep(.user-avatar),
:deep(.user-initial) {
  display: inline-grid;
  place-items: center;
  width: 32px;
  height: 32px;
  flex: none;
  border-radius: 50%;
  font-size: 13px;
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}
:deep(.el-table--small .user-initial),
:deep(.el-table--small .user-avatar) {
  width: 23px;
  height: 23px;
}
:deep(.el-table__body .cell) {
  padding-inline: 9px;
}
:deep(.el-table__header .cell) {
  padding-inline: 9px;
}

:deep(.el-dropdown-menu__item i) {
  margin: 0;
}
@container list-panel (min-width: 1050px) and (max-width: 1320px) {
  .user-directory :deep(.owl-table-tools .el-button:not(.is-link)) {
    padding-inline: 12px;
  }
}
@container list-panel (max-width: 1049px) {
  .user-directory :deep(.owl-table-filters) {
    flex-basis: 100%;
  }
}
</style>
