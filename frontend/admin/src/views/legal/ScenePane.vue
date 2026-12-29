<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useSceneList } from "./useSceneList";
import { createSceneColumns } from "./sceneColumns";
import SceneForm from "./SceneForm.vue";
import LegalSwitch from "./LegalSwitch.vue";
import type { LegalSceneForm, LegalSceneRow } from "./types";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { useDialog, useRenderIcon, notify } from "@bit-labs.cn/owl-ui/ui";
import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

const formRef = ref();
const sceneFormRef = ref();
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
} = useSceneList();
const columns = computed(() => createSceneColumns(pagination));

function openDialog(title = "新增", row?: LegalSceneRow) {
  dialogService.open({
    title: `${title}场景`,
    props: {
      formInline: {
        id: row?.id,
        key: row?.key ?? "",
        name: row?.name ?? "",
        kind: row?.kind ?? "consent",
        items: row?.items ? row.items.map(item => ({ ...item })) : []
      }
    },
    width: "760px",
    draggable: true,
    alignCenter: true,
    closeOnClickModal: false,
    contentRenderer: ({ options }) =>
      h(SceneForm, { ref: sceneFormRef, formInline: options.props.formInline }),
    beforeSure: done => {
      const FormRef = sceneFormRef.value.getRef();
      const curData = sceneFormRef.value.getFormData() as LegalSceneForm;
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;
        if (curData.items.some(item => !item.documentKey)) {
          notify.warning("请为每一行选择条款");
          return;
        }
        if (
          curData.kind === "consent" &&
          curData.items.some(item => !item.groupKey.trim())
        ) {
          notify.warning("同意场景的每一行都要填写勾选组");
          return;
        }
        const payload = {
          key: curData.key,
          name: curData.name,
          kind: curData.kind,
          items: curData.items
        };
        const request = curData.id
          ? legalAPI.updateScene({ id: curData.id, ...payload })
          : legalAPI.createScene(payload);
        return request.then(() => {
          done();
          onSearch();
        });
      });
    }
  });
}

function handleDelete(row: LegalSceneRow) {
  legalAPI.deleteScene(row.id).then(() => onSearch());
}
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="场景" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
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
              placeholder="搜索场景名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="kind">
            <el-select
              aria-label="用途"
              placeholder="全部用途"
              v-model="form.kind"
              clearable
              class="!w-[138px]"
            >
              <el-option label="同意" value="consent" />
              <el-option label="阅读" value="reader" />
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
        <Perms :value="ADMIN_PERMS.legal.createScene">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
            >新增场景</OwlButton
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
            <Perms :value="ADMIN_PERMS.legal.updateScene">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.legal.deleteScene">
              <el-popconfirm
                :title="`删除场景「${row.name}」？`"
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
