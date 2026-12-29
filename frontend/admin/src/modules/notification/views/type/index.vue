<script setup lang="ts">
import { h, ref } from "vue";
import { message, useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { typeAPI } from "../../api/notify";
import { confirmAction } from "../../confirm";
import { parseJson, tableHeaderStyle } from "../../format";
import { typeStatusOptions } from "../../labels";
import { NOTIFY_PERMS } from "../../../../permissions";
import TypeForm from "./TypeForm.vue";
import { createTypeColumns } from "./columns";
import { emptyTypeForm, type TypeFormData, type TypeRow } from "./types";
import { useTypeList } from "./useTypeList";

const dialogService = useDialog();

defineOptions({ name: "NotifyType" });

const formRef = ref();
const typeFormRef = ref();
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
} = useTypeList();
const columns = createTypeColumns();

function toForm(row?: TypeRow): TypeFormData {
  const base = emptyTypeForm();
  if (!row) return base;
  return {
    id: row.id,
    code: row.code,
    name: row.name,
    description: row.description,
    kind: row.kind,
    defaultChannels: parseJson<string[]>(row.defaultChannels, []),
    status: row.status
  };
}

function openDialog(title = "新增", row?: TypeRow) {
  dialogService.open({
    title: `${title}消息类型`,
    width: "640px",
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    props: { formInline: toForm(row) },
    contentRenderer: ({ options }) =>
      h(TypeForm, { ref: typeFormRef, formInline: options.props.formInline }),
    beforeSure: done => {
      const FormRef = typeFormRef.value.getRef();
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;
        const curData = typeFormRef.value.getFormData();
        const request = curData.id
          ? typeAPI.update(curData.id, curData)
          : typeAPI.create(curData);
        return request.then(() => {
          message(`${title}成功`, { type: "success" });
          done();
          onSearch();
        });
      });
    }
  });
}

async function handleDelete(row: TypeRow) {
  if (!(await confirmAction(`确认删除「${row.name}」吗？`, "删除消息类型")))
    return;
  await typeAPI.remove(row.id);
  message("已删除", { type: "success" });
  onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="消息类型" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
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
              placeholder="搜索名称"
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
              <el-option
                v-for="item in typeStatusOptions"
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
            <OwlButton intent="reset" plain @click="resetForm(formRef)">重置</OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #buttons>
        <Perms :value="NOTIFY_PERMS.type.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog('新增')"
            >新增类型</OwlButton
          >
        </Perms>
      </template>
      <template #default="{ size, dynamicColumns }">
        <OwlTable
          height="100%"
          align-whole="left"
          row-key="id"
          showOverflowTooltip
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="NOTIFY_PERMS.type.update">
              <OwlAction
                action="edit"
                label="编辑"
                @click="openDialog('编辑', row)"
              />
            </Perms>
            <Perms :value="NOTIFY_PERMS.type.delete">
              <OwlAction
                action="delete"
                label="删除"
                @click="handleDelete(row)"
              />
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
