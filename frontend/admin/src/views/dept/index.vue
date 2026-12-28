<script setup lang="ts">
import { ref, h } from "vue";
import { useDeptList } from "./useDeptList";
import { createColumns } from "./columns";
import { ADMIN_PERMS } from "../../permissions";
import DeptForm from "./DeptForm.vue";
import { DepartmentStatus, type DeptFormData } from "./types";
import { deptAPI } from "@bit-labs.cn/owl-admin-ui/api/dept";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";

import { cloneDeep, deviceDetection } from "@pureadmin/utils";

import Search from "@iconify-icons/ri/search-line";

const dialogService = useDialog();

defineOptions({
  name: "SystemDept"
});

const formRef = ref();
const tableRef = ref();
const deptFormRef = ref();

const columns = createColumns();

const {
  form,
  loading,
  dataList,
  onSearch,
  resetForm,
  formatHigherDeptOptions,
  handleSelectionChange
} = useDeptList();

function openDialog(title = "新增", row?: DeptFormData) {
  const formInline = {
    id: row?.id ?? "0",
    higherDeptOptions: formatHigherDeptOptions(cloneDeep(dataList.value)),
    parentId: row?.parentId ?? "0",
    name: row?.name ?? "",
    principal: row?.principal ?? "",
    phone: row?.phone ?? "",
    email: row?.email ?? "",
    sort: row?.sort ?? 0,
    status: row?.status ?? DepartmentStatus.Enabled,
    description: row?.description ?? ""
  };
  dialogService.open({
    title: `${title}部门`,
    props: { formInline },
    width: "40%",
    draggable: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    closeOnClickModal: false,
    contentRenderer: () => h(DeptForm, { ref: deptFormRef, formInline }),
    closeOnPressEscape: false,
    sureBtnLoading: true,
    beforeSure: async (done, { closeLoading }) => {
      const form = deptFormRef.value;
      try {
        if (
          !(await form
            .getRef()
            .validate()
            .catch(() => false))
        )
          return;
        const data = form.getFormData();
        if (title === "新增") await deptAPI.createDept(data);
        else await deptAPI.updateDept(data);
        done();
        await onSearch();
      } finally {
        closeLoading();
      }
    }
  });
}

function handleDelete(row) {
  deptAPI.deleteDept(row.id).then(() => {
    onSearch();
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="部门管理"
      description="维护部门层级与组织信息"
      :loading="loading"
      :columns="columns"
      :tableRef="tableRef?.getTableRef()"
      @refresh="onSearch"
    >
      <template #filters>
        <OwlSearchBar
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
          @submit.prevent="onSearch"
        >
          <el-form-item prop="name">
            <el-input
              v-model="form.name"
              aria-label="部门名称"
              placeholder="搜索部门名称"
              :prefix-icon="useRenderIcon(Search)"
              clearable
              class="!w-[248px]"
            />
          </el-form-item>
          <el-form-item prop="status">
            <el-select
              v-model="form.status"
              aria-label="状态"
              placeholder="全部状态"
              clearable
              class="!w-[144px]"
            >
              <el-option label="启用" :value="DepartmentStatus.Enabled" />
              <el-option label="停用" :value="DepartmentStatus.Disabled" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" @click="onSearch">
              搜索
            </OwlButton>
            <OwlButton intent="reset" plain @click="resetForm(formRef)"> 重置 </OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #buttons>
        <Perms :value="ADMIN_PERMS.dept.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增部门
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          :indent="24"
          align-whole="left"
          row-key="id"
          showOverflowTooltip
          table-layout="auto"
          default-expand-all
          :size="size"
          :loading="loading"
          :data="dataList"
          :columns="dynamicColumns"
          @selection-change="handleSelectionChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.dept.update">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.dept.create">
              <OwlAction
                action="add"
                label="新增子级"
                @click="openDialog('新增', { parentId: row.id } as any)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.dept.delete">
              <el-popconfirm
                :title="`是否确认删除部门「${row.name}」？`"
                confirm-button-type="danger"
                confirm-button-text="删除"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <OwlAction action="delete" label="删除部门" />
                </template>
              </el-popconfirm>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
