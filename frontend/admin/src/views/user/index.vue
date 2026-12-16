<script setup lang="ts">
import { ref, computed } from "vue";
import DeptTree from "./DeptTree.vue";
import { useUserList } from "./useUserList";
import { createColumns } from "./columns";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import { usePublicHooks } from "../hooks";
import { ADMIN_PERMS } from "../../permissions";
import { hasPerms } from "@bit-labs.cn/owl-ui/utils/auth";

import Role from "@iconify-icons/ri/admin-line";
import Password from "@iconify-icons/ri/lock-password-line";
import Delete from "@iconify-icons/ep/delete";
import EditPen from "@iconify-icons/ep/edit-pen";
import Refresh from "@iconify-icons/ep/refresh";
import AddFill from "@iconify-icons/ri/add-circle-line";
import Upload from "@iconify-icons/ep/upload";
import LinkIcon from "@iconify-icons/ep/link";
import More from "@iconify-icons/ep/more-filled";

defineOptions({
  name: "SystemUser"
});

const treeRef = ref();
const formRef = ref();
const tableRef = ref();

const { switchStyle } = usePublicHooks();

const {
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
  buttonClass,
  deviceDetection,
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
  handleSizeChange,
  onSelectionCancel,
  handleCurrentChange,
  handleSelectionChange
} = useUserList(tableRef, treeRef);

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
  <div :class="['flex', 'justify-between', deviceDetection() && 'flex-wrap']">
    <DeptTree
      ref="treeRef"
      :class="[deviceDetection() ? 'w-full' : 'min-w-[200px]']"
      :treeData="treeData"
      :treeLoading="treeLoading"
      @tree-select="onTreeSelect"
    />
    <div
      :class="[deviceDetection() ? ['w-full', 'mt-2'] : 'w-[calc(100%-200px)]']"
    >
      <el-form
        ref="formRef"
        :inline="true"
        :model="form"
        class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto"
      >
        <el-form-item label="用户名称：" prop="username">
          <el-input
            v-model="form.username"
            placeholder="请输入用户名称"
            clearable
            class="!w-[180px]"
          />
        </el-form-item>
        <el-form-item label="手机号码：" prop="phone">
          <el-input
            v-model="form.phone"
            placeholder="请输入手机号码"
            clearable
            class="!w-[180px]"
          />
        </el-form-item>
        <el-form-item label="状态：" prop="status">
          <el-select
            v-model="form.status"
            placeholder="请选择"
            clearable
            class="!w-[180px]"
          >
            <el-option label="已开启" value="1" />
            <el-option label="已关闭" value="2" />
            <el-option label="待审核" value="3" />
          </el-select>
        </el-form-item>
        <el-form-item label="来源：" prop="source">
          <el-select
            v-model="form.source"
            placeholder="请选择"
            clearable
            class="!w-[180px]"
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
        title="用户管理"
        :columns="columns"
        @refresh="onSearch"
      >
        <template #buttons>
          <Perms :value="ADMIN_PERMS.user.import">
            <el-button
              type="success"
              :icon="useRenderIcon(Upload)"
              @click="openImportDialog"
            >
              批量导入
            </el-button>
          </Perms>
          <Perms :value="ADMIN_PERMS.user.create">
            <el-button
              type="primary"
              :icon="useRenderIcon(AddFill)"
              @click="openDialog()"
            >
              新增用户
            </el-button>
          </Perms>
        </template>
        <template v-slot="{ size, dynamicColumns }">
          <div
            v-if="selectedNum > 0"
            v-motion-fade
            class="bg-[var(--el-fill-color-light)] w-full h-[46px] mb-2 pl-4 pr-2 flex items-center gap-1"
          >
            <span
              style="font-size: var(--el-font-size-base)"
              class="text-[rgba(42,46,54,0.5)] dark:text-[rgba(220,220,242,0.5)] mr-1"
            >
              已选 {{ selectedNum }} 项
            </span>
            <el-button type="primary" text @click="onSelectionCancel">
              取消选择
            </el-button>
            <Perms :value="ADMIN_PERMS.user.batchChangeStatus">
              <el-button type="success" text @click="onBatchChangeStatus(1)">
                批量启用
              </el-button>
              <el-button type="warning" text @click="onBatchChangeStatus(2)">
                批量停用
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.user.batchAssignRoles">
              <el-button type="primary" text @click="openBatchRoleDialog">
                批量改角色
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.user.batchAssignDept">
              <el-button type="primary" text @click="openBatchDeptDialog">
                批量改部门
              </el-button>
            </Perms>
            <Perms :value="ADMIN_PERMS.user.batchDelete">
              <el-button type="danger" text @click="onbatchDel">
                批量删除
              </el-button>
            </Perms>
          </div>
          <pure-table
            border
            ref="tableRef"
            row-key="id"
            adaptive
            :adaptiveConfig="{ offsetBottom: 108 }"
            align-whole="center"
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
            @selection-change="handleSelectionChange"
            @page-size-change="handleSizeChange"
            @page-current-change="handleCurrentChange"
          >
            <template #operation="{ row }">
              <div class="flex items-center justify-center whitespace-nowrap">
                <Perms :value="ADMIN_PERMS.user.update">
                  <el-button
                    link
                    type="primary"
                    :size="size"
                    :icon="useRenderIcon(EditPen)"
                    @click="openDialog('修改', row)"
                  >
                    修改
                  </el-button>
                </Perms>
                <Perms :value="ADMIN_PERMS.user.assignRoles">
                  <el-button
                    link
                    type="primary"
                    :size="size"
                    :icon="useRenderIcon(Role)"
                    @click="handleRole(row)"
                  >
                    角色
                  </el-button>
                </Perms>
                <Perms :value="ADMIN_PERMS.user.delete">
                  <el-popconfirm
                    :title="`是否确认删除用户编号为${row.id}的这条数据`"
                    @confirm="handleDelete(row)"
                  >
                    <template #reference>
                      <el-button
                        link
                        type="danger"
                        :size="size"
                        :icon="useRenderIcon(Delete)"
                      >
                        删除
                      </el-button>
                    </template>
                  </el-popconfirm>
                </Perms>
                <el-dropdown
                  v-if="
                    hasPerms(ADMIN_PERMS.user.getIdentities) ||
                    hasPerms(ADMIN_PERMS.user.resetPassword)
                  "
                  trigger="click"
                >
                  <el-button
                    class="ml-3"
                    link
                    type="primary"
                    :size="size"
                    :icon="useRenderIcon(More)"
                  >
                    更多
                  </el-button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item
                        v-if="hasPerms(ADMIN_PERMS.user.getIdentities)"
                        @click="handleIdentities(row)"
                      >
                        <el-button
                          :class="buttonClass"
                          link
                          type="primary"
                          :size="size"
                          :icon="useRenderIcon(LinkIcon)"
                        >
                          第三方账号
                        </el-button>
                      </el-dropdown-item>
                      <el-dropdown-item
                        v-if="hasPerms(ADMIN_PERMS.user.resetPassword)"
                        @click="handleReset(row)"
                      >
                        <el-button
                          :class="buttonClass"
                          link
                          type="primary"
                          :size="size"
                          :icon="useRenderIcon(Password)"
                        >
                          重置密码
                        </el-button>
                      </el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
              </div>
            </template>
          </pure-table>
        </template>
      </PureTableBar>
    </div>
  </div>
</template>

<style lang="scss" scoped>
:deep(.el-dropdown-menu__item i) {
  margin: 0;
}

:deep(.el-button:focus-visible) {
  outline: none;
}

.search-form {
  :deep(.el-form-item) {
    margin-bottom: 12px;
  }
}
</style>
