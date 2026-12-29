<script setup lang="ts">
import DirectoryViews from "../DirectoryViews.vue";
import DirectorySummary from "../DirectorySummary.vue";
import AppliedFilters from "../AppliedFilters.vue";
import { RoleStatus } from "./types";
import { useRoleList } from "./useRoleList";
import { createColumns } from "./columns";
import RoleForm from "./RoleForm.vue";
import RoleDataScope from "./RoleDataScope.vue";
import RoleUserListDialog from "./RoleUserListDialog.vue";
import type { RoleFormData } from "./types";
import { roleAPI } from "@bit-labs.cn/owl-admin-ui/api/role";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { ref, h, computed, nextTick, onBeforeUnmount, watch } from "vue";
import { deviceDetection } from "@pureadmin/utils";
import { usePublicHooks } from "../hooks";
import { ADMIN_PERMS } from "../../permissions";

import { hasPerms } from "@bit-labs.cn/owl-ui/core";

const dialogService = useDialog();

defineOptions({
  name: "SystemRole"
});

const savingPermissions = ref(false);
async function savePermissions() {
  if (savingPermissions.value) return;
  savingPermissions.value = true;
  try {
    if (permTab.value === "menu") await handleSave();
    else await handleSaveDataScope();
  } finally {
    savingPermissions.value = false;
  }
}

const treeRef = ref();
const formRef = ref();
const tableRef = ref();
const treeWrapRef = ref<HTMLElement | null>(null);
const treeWrapHeight = ref(320);
let treeWrapResizeObserver: ResizeObserver | null = null;
const roleFormRef = ref();
const { switchStyle } = usePublicHooks();

const {
  applied,
  form,
  isShow,
  initialMenuIds,
  curRow,
  loading,
  rowStyle,
  dataList,
  treeData,
  treeProps,
  pagination,
  isExpandAll,
  isSelectAll,
  permTab,
  dataScope,
  scopeDeptIds,
  treeSearchValue,
  switchLoadMap,
  onSearch,
  resetForm,
  onChange,
  handleMenu,
  handleSave,
  handleSaveDataScope,
  handleDelete,
  filterMethod,
  transformI18n,
  onQueryChanged,
  tableSort,
  handleSizeChange,
  handleCurrentChange,
  handleSelectionChange
} = useRoleList(treeRef);

const statuses = [
  { value: String(RoleStatus.Enabled), label: "已启用" },
  { value: String(RoleStatus.Disabled), label: "已停用" }
];

function submitFilters() {
  pagination.currentPage = 1;
  return onSearch();
}

function removeFilter(key: string) {
  if (!(key in applied.value)) return;
  Object.assign(form, applied.value, { [key]: "" });
  submitFilters();
}

const columns = computed(() =>
  createColumns({ switchLoadMap, switchStyle, onChange, pagination })
);

function tearDownTreeWrapObserver() {
  treeWrapResizeObserver?.disconnect();
  treeWrapResizeObserver = null;
}

function updateTreeWrapHeightFromEl() {
  const el = treeWrapRef.value;
  if (!el) return;
  const h = Math.floor(el.getBoundingClientRect().height);
  treeWrapHeight.value = Math.max(160, h);
}

function setupTreeWrapObserver() {
  tearDownTreeWrapObserver();
  const el = treeWrapRef.value;
  if (!el) return;
  updateTreeWrapHeightFromEl();
  treeWrapResizeObserver = new ResizeObserver(() => {
    updateTreeWrapHeightFromEl();
  });
  treeWrapResizeObserver.observe(el);
}

watch(permTab, async tab => {
  if (tab !== "menu" || !isShow.value) return;
  await nextTick();
  requestAnimationFrame(() => updateTreeWrapHeightFromEl());
});

watch(isShow, show => {
  if (!show) tearDownTreeWrapObserver();
});

onBeforeUnmount(() => {
  tearDownTreeWrapObserver();
});

function openRoleUserDialog(row) {
  dialogService.open({
    title: `拥有【${row.name}】角色的用户`,
    width: "60%",
    draggable: true,
    alignCenter: true,
    fullscreen: false,
    fullscreenIcon: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () =>
      h(RoleUserListDialog, {
        roleId: row.id,
        roleName: row.name
      })
  });
}

function openDialog(title = "新增", row?: RoleFormData) {
  dialogService.open({
    title: `${title}角色`,
    props: {
      formInline: {
        id: row?.id ?? "",
        name: row?.name ?? "",
        code: row?.code ?? "",
        remark: row?.remark ?? ""
      }
    },
    width: "620px",
    draggable: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    closeOnClickModal: false,
    contentRenderer: () => h(RoleForm, { ref: roleFormRef, formInline: null }),
    beforeSure: async (done, { options }) => {
      const valid = await roleFormRef.value.getRef().validate().catch(() => false);
      if (!valid) return;
      const data = options.props.formInline as RoleFormData;
      if (title === "新增") await roleAPI.createRole(data);
      else await roleAPI.updateRole(data);
      done();
      await onSearch();
    }
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="角色管理"
      description="配置角色的菜单权限和数据范围，查看已分配的用户"
      :total="pagination.total"
      :loading="loading"
      :columns="columns"
      @refresh="onSearch"
    >
      <template #title>
        <DirectoryViews
          :statuses="statuses"
          :active="applied.status || ''"
          @select="value => { form.status = value; submitFilters(); }"
        />
      </template>
      <template #summary>
        <DirectorySummary
          icon="ri:shield-user-line"
          title="角色总数"
          :filtered="Object.values(applied).some(Boolean)"
          :rows="dataList"
          :total="pagination.total"
          :loading="loading"
          :enabled="RoleStatus.Enabled"
          :other="RoleStatus.Disabled"
          other-label="已停用"
        />
      </template>
      <template #activeFilters>
        <AppliedFilters
          :query="applied"
          :labels="{ name: '名称', code: '标识', status: '状态' }"
          :statuses="statuses"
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
          <el-form-item prop="name">
            <el-input
              aria-label="角色名称"
              placeholder="搜索角色名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="code">
            <el-input
              aria-label="角色标识"
              placeholder="搜索角色标识"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.code"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item class="owl-view-select" prop="status">
            <el-select
              aria-label="状态"
              placeholder="全部状态"
              v-model="form.status"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="option in statuses"
                :key="option.value"
                :label="option.label"
                :value="option.value"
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
        <Perms :value="ADMIN_PERMS.role.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增角色
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          align-whole="left"
          showOverflowTooltip
          table-layout="auto"
          :loading="loading"
          :size="size"
          height="100%"
          :row-style="rowStyle"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @selection-change="handleSelectionChange"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <div class="role-op-actions">
              <Perms :value="ADMIN_PERMS.role.update">
                <OwlAction
                  action="edit"
                  label="修改"
                  @click="openDialog('修改', row)"
                />
              </Perms>
              <Perms :value="ADMIN_PERMS.role.getMenuIds">
                <OwlAction
                  action="permissions"
                  label="权限"
                  @click="handleMenu(row)"
                />
              </Perms>
              <el-dropdown
                v-if="hasPerms(ADMIN_PERMS.role.getUsers) || hasPerms(ADMIN_PERMS.role.delete)"
                trigger="click"
              >
                <OwlButton intent="more" link type="info" aria-label="更多操作">
                  更多
                </OwlButton>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                      v-if="hasPerms(ADMIN_PERMS.role.getUsers)"
                      @click="openRoleUserDialog(row)"
                    >
                      查看用户
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="hasPerms(ADMIN_PERMS.role.delete)"
                      :divided="hasPerms(ADMIN_PERMS.role.getUsers)"
                      @click="handleDelete(row)"
                    >
                      <span class="text-[var(--el-color-danger)]">删除角色</span>
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>

    <OwlDrawer
      :model-value="isShow"
      :title="(curRow?.name || '角色') + ' · 权限设置'"
      size="min(520px, 100vw)"
      class="role-permissions"
      destroy-on-close
      @opened="setupTreeWrapObserver"
      @update:model-value="
        open => {
          if (!open) handleMenu();
        }
      "
    >
      <el-tabs v-model="permTab" class="role-perm-tabs">
        <el-tab-pane label="菜单权限" name="menu" class="menu-perm-pane">
          <el-input
            v-model="treeSearchValue"
            aria-label="搜索菜单"
            placeholder="搜索菜单"
            :prefix-icon="useRenderIcon('ri:search-line')"
            class="mb-1 shrink-0"
            clearable
            @input="onQueryChanged"
          />
          <div class="permission-toolbar">
            <el-checkbox v-model="isExpandAll" label="展开全部" />
            <el-checkbox v-model="isSelectAll" label="全选" />
          </div>
          <div
            ref="treeWrapRef"
            class="min-h-[200px] min-w-0 flex-1 overflow-hidden"
          >
            <el-tree-v2
              :default-checked-keys="initialMenuIds"
              ref="treeRef"
              show-checkbox
              :data="treeData"
              :props="treeProps"
              :height="treeWrapHeight"
              :filter-method="filterMethod"
            >
              <template #default="{ data }">
                <span
                  class="inline-flex min-w-0 max-w-full flex-wrap items-center gap-1.5"
                >
                  <span class="truncate">{{
                    transformI18n(data.meta.title)
                  }}</span>
                  <el-tag
                    v-if="data.rolePermMenuTypeShowTag"
                    size="small"
                    effect="plain"
                    :type="data.rolePermMenuTypeTagType"
                  >
                    {{ data.menuType }}
                  </el-tag>
                </span>
              </template>
            </el-tree-v2>
          </div>
        </el-tab-pane>
        <el-tab-pane label="数据权限" name="data">
          <RoleDataScope
            v-model:data-scope="dataScope"
            v-model:dept-ids="scopeDeptIds"
          />
        </el-tab-pane>
      </el-tabs>
      <template #footer>
        <OwlButton intent="close" type="info" plain @click="handleMenu()">关闭</OwlButton>
        <Perms v-if="permTab === 'menu'" :value="ADMIN_PERMS.role.assignMenus">
          <OwlButton intent="save" type="primary" :loading="savingPermissions" @click="savePermissions">保存菜单权限</OwlButton>
        </Perms>
        <Perms v-else :value="ADMIN_PERMS.role.saveDataScope">
          <OwlButton intent="save" type="primary" :loading="savingPermissions" @click="savePermissions"
            >保存数据权限</OwlButton
          >
        </Perms>
      </template>
    </OwlDrawer>
  </div>
</template>

<style lang="scss" scoped>
.role-op-actions {
  display: inline-flex;
  flex-wrap: nowrap;
  align-items: center;
  justify-content: flex-start;
  gap: 6px;
  white-space: nowrap;
  vertical-align: middle;
}

.role-op-actions :deep(.el-button),
.role-op-actions :deep(.el-button + .el-button) {
  margin-left: 0;
  margin-right: 0;
}

.permission-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding: 8px 0;
  border-bottom: 1px solid var(--owl-line);
  margin-bottom: 8px;
}
.role-perm-tabs :deep(.el-tree-node__content) { border-radius: var(--owl-radius-sm); }
.role-perm-tabs {
  height: 100%;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.role-perm-tabs :deep(.el-tabs__content) {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.role-perm-tabs :deep(.el-tab-pane) {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  overflow: auto;
}
</style>
