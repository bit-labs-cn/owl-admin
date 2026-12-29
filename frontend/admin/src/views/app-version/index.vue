<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useAppVersionList } from "./useAppVersionList";
import { createColumns } from "./columns";
import AppVersionForm from "./AppVersionForm.vue";
import type { AppVersionFormData } from "./types";
import { appVersionAPI } from "@bit-labs.cn/owl-admin-ui/api/app-version";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

defineOptions({ name: "SystemAppVersion" });

const formRef = ref();
const tableRef = ref();
const appVersionFormRef = ref();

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
} = useAppVersionList();

const columns = computed(() =>
  createColumns({ switchLoadMap, onChange, pagination })
);

function openDialog(title = "新增", row?: AppVersionFormData) {
  dialogService.open({
    title: `${title}APP版本`,
    props: {
      formInline: {
        id: row?.id ?? "",
        version: row?.version ?? "",
        versionName: row?.versionName ?? "",
        apkUrl: row?.apkUrl ?? "",
        apkType: row?.apkType ?? 2,
        content: row?.content ?? "",
        remark: row?.remark ?? "",
        status: row?.status ?? 1
      }
    },
    width: "640px",
    draggable: true,
    closeOnClickModal: false,
    contentRenderer: ({ options }) =>
      h(AppVersionForm, {
        ref: appVersionFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const FormRef = appVersionFormRef.value.getRef();
      const curData =
        appVersionFormRef.value.getFormData() as AppVersionFormData;
      function chores() {
        done();
        onSearch();
      }
      return FormRef.validate((valid: boolean) => {
        if (valid) {
          const api = curData.id
            ? appVersionAPI.update(curData)
            : appVersionAPI.create(curData);
          return api.then(() => chores());
        }
      });
    }
  });
}

function handleDelete(row: { id: string; version?: string }) {
  appVersionAPI.remove(row.id).then(() => {
    onSearch();
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="APP升级"
      description="管理应用版本、发布渠道和升级策略"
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
          <el-form-item prop="version">
            <el-input
              aria-label="版本号"
              placeholder="版本号（如 100）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.version"
              clearable
              class="!w-[220px]"
            />
          </el-form-item>
          <el-form-item prop="apkType">
            <el-select
              aria-label="平台"
              placeholder="全部平台"
              v-model="form.apkType"
              clearable
              class="!w-[138px]"
            >
              <el-option label="iOS" :value="1" />
              <el-option label="Android" :value="2" />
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
              <el-option label="已启用" :value="1" />
              <el-option label="已停用" :value="0" />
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
        <Perms :value="ADMIN_PERMS.appVersion.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增版本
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
            <Perms :value="ADMIN_PERMS.appVersion.update">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.appVersion.delete">
              <el-popconfirm
                :title="`是否确认删除版本 ${row.version}？`"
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
