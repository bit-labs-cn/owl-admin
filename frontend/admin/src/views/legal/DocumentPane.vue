<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useDocumentList } from "./useDocumentList";
import { createDocumentColumns } from "./documentColumns";
import DocumentForm from "./DocumentForm.vue";
import LegalSwitch from "./LegalSwitch.vue";
import type { LegalDocumentForm, LegalDocumentRow } from "./types";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

const formRef = ref();
const documentFormRef = ref();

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
} = useDocumentList();

const columns = computed(() =>
  createDocumentColumns({ switchLoadMap, onChange, pagination })
);

function openDialog(title = "新增", row?: LegalDocumentRow) {
  dialogService.open({
    title: `${title}条款`,
    props: {
      formInline: {
        id: row?.id,
        key: row?.key ?? "",
        name: row?.name ?? "",
        kind: row?.kind ?? "contract",
        status: row?.status ?? "enabled"
      }
    },
    width: "520px",
    draggable: true,
    alignCenter: true,
    closeOnClickModal: false,
    contentRenderer: ({ options }) =>
      h(DocumentForm, {
        ref: documentFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const FormRef = documentFormRef.value.getRef();
      const curData = documentFormRef.value.getFormData() as LegalDocumentForm;
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;
        const request = curData.id
          ? legalAPI.updateDocument({
              id: curData.id,
              name: curData.name,
              kind: curData.kind,
              status: curData.status
            } as object)
          : legalAPI.createDocument({
              key: curData.key,
              name: curData.name,
              kind: curData.kind
            });
        return request.then(() => {
          done();
          onSearch();
        });
      });
    }
  });
}

function handleDelete(row: LegalDocumentRow) {
  legalAPI.deleteDocument(row.id).then(() => onSearch());
}
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="条款" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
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
              aria-label="名称"
              placeholder="搜索条款名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="kind">
            <el-select
              aria-label="性质"
              placeholder="全部性质"
              v-model="form.kind"
              clearable
              class="!w-[138px]"
            >
              <el-option label="合同" value="contract" />
              <el-option label="告知" value="notice" />
              <el-option label="可选同意" value="optional" />
            </el-select>
          </el-form-item>
          <el-form-item prop="status">
            <el-select
              aria-label="状态"
              placeholder="全部状态"
              v-model="form.status"
              clearable
              class="!w-[138px]"
            >
              <el-option label="启用" value="enabled" />
              <el-option label="停用" value="disabled" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" native-type="submit">
              搜索
            </OwlButton>
            <OwlButton intent="reset" plain @click="resetForm(formRef)">重置</OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #title>
        <LegalSwitch />
      </template>
      <template #buttons>
        <Perms :value="ADMIN_PERMS.legal.createDocument">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
            >新增条款</OwlButton
          >
        </Perms>
      </template>
      <template #default="{ size, dynamicColumns }">
        <OwlTable
          height="100%"
          align-whole="left"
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
            <Perms :value="ADMIN_PERMS.legal.updateDocument">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.legal.deleteDocument">
              <el-popconfirm
                :title="`删除条款「${row.name}」？已有同意记录的不能删`"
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
