<script setup lang="ts">
import { ref, h, computed } from "vue";
import { usePositionList } from "./usePositionList";
import { createColumns } from "./columns";
import PositionForm from "./PositionForm.vue";
import type { PositionFormData } from "./types";
import { positionAPI } from "@bit-labs.cn/owl-admin-ui/api/position";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";

import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

defineOptions({ name: "SystemPosition" });

const formRef = ref();
const tableRef = ref();
const positionFormRef = ref();

const {
  form,
  loading,
  dataList,
  pagination,
  switchLoadMap,
  onSearch,
  resetForm,
  onChange,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = usePositionList();

const columns = computed(() =>
  createColumns({ switchLoadMap, onChange, pagination })
);

function openDialog(title = "新增", row?: PositionFormData) {
  dialogService.open({
    title: `${title}岗位`,
    props: {
      formInline: {
        id: row?.id ?? "",
        name: row?.name ?? "",
        remark: row?.remark ?? "",
        status: row?.status ?? 1
      }
    },
    width: "40%",
    draggable: true,
    closeOnClickModal: false,
    contentRenderer: ({ options }) =>
      h(PositionForm, {
        ref: positionFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const FormRef = positionFormRef.value.getRef();
      const curData = positionFormRef.value.getFormData() as PositionFormData;
      function chores() {
        done();
        onSearch();
      }
      return FormRef.validate(valid => {
        if (valid) {
          if (title === "新增") {
            return positionAPI.createPosition(curData).then(() => chores());
          } else {
            return positionAPI.updatePosition(curData).then(() => chores());
          }
        }
      });
    }
  });
}

function handleDelete(row) {
  positionAPI.deletePosition(row.id).then(() => {
    onSearch();
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="岗位管理"
      description="维护岗位名称、备注和启用状态"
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
          <el-form-item prop="name">
            <el-input
              aria-label="岗位名称"
              placeholder="搜索岗位名称"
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
              <el-option label="已启用" value="1" />
              <el-option label="已停用" value="0" />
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
        <Perms :value="ADMIN_PERMS.position.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增岗位
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          align-whole="left"
          table-layout="auto"
          row-key="id"
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.position.update">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.position.delete">
              <el-popconfirm
                :title="`是否确认删除岗位名称为${row.name}的这条数据`"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <OwlAction action="delete" label="删除" />
                </template>
              </el-popconfirm>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
