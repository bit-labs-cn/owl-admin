<script setup lang="ts">
import { h, ref } from "vue";
import { message, useDialog } from "@bit-labs.cn/owl-ui/ui";
import { templateAPI } from "../../api/notify";
import { confirmAction } from "../../confirm";
import { tableHeaderStyle } from "../../format";
import { NOTIFY_PERMS } from "../../../../permissions";
import TemplateForm from "./TemplateForm.vue";
import { createTemplateColumns } from "./columns";
import {
  emptyTemplateForm,
  type TemplateFormData,
  type TemplateRow
} from "./types";
import { useTemplateList } from "./useTemplateList";

const dialogService = useDialog();

defineOptions({ name: "NotifyTemplate" });

const formRef = ref();
const templateFormRef = ref();
const {
  form,
  loading,
  dataList,
  typeOptions,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useTemplateList();
const columns = createTemplateColumns(() => typeOptions.value);

function toForm(row?: TemplateRow): TemplateFormData {
  const base = emptyTemplateForm();
  if (!row) return base;
  return {
    ...base,
    id: row.id,
    typeCode: row.typeCode,
    title: row.title,
    body: row.body,
    link: row.link
  };
}

function openDialog(title = "新增", row?: TemplateRow) {
  dialogService.open({
    title: `${title}消息模板`,
    width: "720px",
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    props: { formInline: toForm(row), typeOptions: typeOptions.value },
    contentRenderer: ({ options }) =>
      h(TemplateForm, {
        ref: templateFormRef,
        formInline: options.props.formInline,
        typeOptions: options.props.typeOptions
      }),
    beforeSure: done => {
      const FormRef = templateFormRef.value.getRef();
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;
        const curData = templateFormRef.value.getFormData();
        const payload = {
          typeCode: curData.typeCode,
          title: curData.title,
          body: curData.body,
          link: curData.link
        };
        const request = curData.id
          ? templateAPI.update(curData.id, payload)
          : templateAPI.create(payload);
        return request.then(() => {
          message(`${title}成功`, { type: "success" });
          done();
          onSearch();
        });
      });
    }
  });
}

async function handleDelete(row: TemplateRow) {
  const name =
    typeOptions.value.find(item => item.code === row.typeCode)?.name ||
    row.typeCode;
  if (!(await confirmAction(`确认删除「${name}」的模板吗？`, "删除消息模板")))
    return;
  await templateAPI.remove(row.id);
  message("已删除", { type: "success" });
  onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="消息模板" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="typeCode">
            <el-select
              aria-label="消息类型"
              placeholder="全部消息类型"
              v-model="form.typeCode"
              clearable
              class="!w-[170px]"
            >
              <el-option
                v-for="item in typeOptions"
                :key="item.code"
                :label="item.name"
                :value="item.code"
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
        <Perms :value="NOTIFY_PERMS.template.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog('新增')"
            >新增模板</OwlButton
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
            <Perms :value="NOTIFY_PERMS.template.update">
              <OwlAction
                action="edit"
                label="编辑"
                @click="openDialog('编辑', row)"
              />
            </Perms>
            <Perms :value="NOTIFY_PERMS.template.delete">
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
