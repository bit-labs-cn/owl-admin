<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useVersionList } from "./useVersionList";
import { createVersionColumns } from "./versionColumns";
import VersionForm from "./VersionForm.vue";
import PublishForm from "./PublishForm.vue";
import VersionContent from "./VersionContent.vue";
import LegalSwitch from "./LegalSwitch.vue";
import type { LegalVersionForm, LegalVersionRow } from "./types";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { useDialog } from "@bit-labs.cn/owl-ui/ui";
import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

const versionFormRef = ref();
const publishFormRef = ref();
const {
  documents,
  form,
  loading,
  dataList,
  pagination,
  loadDocuments,
  onSearch,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useVersionList();
const columns = computed(() => createVersionColumns(pagination));

function openDialog(title = "新增", row?: LegalVersionRow) {
  dialogService.open({
    title: `${title}草稿`,
    props: {
      formInline: {
        id: row?.id,
        documentId: form.documentId,
        version: row?.version ?? "",
        title: row?.title ?? "",
        content: row?.content ?? ""
      }
    },
    width: "720px",
    draggable: true,
    alignCenter: true,
    closeOnClickModal: false,
    contentRenderer: ({ options }) =>
      h(VersionForm, {
        ref: versionFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const FormRef = versionFormRef.value.getRef();
      const curData = versionFormRef.value.getFormData() as LegalVersionForm;
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;
        const request = curData.id
          ? legalAPI.updateVersion({
              id: curData.id,
              version: curData.version,
              title: curData.title,
              content: curData.content
            })
          : legalAPI.createVersion({
              documentId: form.documentId,
              version: curData.version,
              title: curData.title,
              content: curData.content
            });
        return request.then(() => {
          done();
          onSearch();
        });
      });
    }
  });
}

function openPublish(row: LegalVersionRow) {
  dialogService.open({
    title: `发布 ${row.version}`,
    width: "520px",
    draggable: true,
    alignCenter: true,
    closeOnClickModal: false,
    contentRenderer: () => h(PublishForm, { ref: publishFormRef }),
    beforeSure: done => {
      const FormRef = publishFormRef.value.getRef();
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;
        const changeClass = publishFormRef.value.getFormData()
          .changeClass as string;
        return legalAPI.publishVersion(row.id, changeClass).then(() => {
          done();
          onSearch();
        });
      });
    }
  });
}

function openContent(row: LegalVersionRow) {
  dialogService.open({
    title: "查看正文",
    width: "720px",
    draggable: true,
    alignCenter: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () =>
      h(VersionContent, { title: row.title, content: row.content })
  });
}

function handleDelete(row: LegalVersionRow) {
  legalAPI.deleteVersion(row.id).then(() => onSearch());
}
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="版本" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
      <template #filters>
        <OwlSearchBar :inline="true" class="search-form">
          <el-form-item>
            <el-select
              aria-label="条款"
              placeholder="选择条款"
              v-model="form.documentId"
              class="!w-[240px]"
              @visible-change="open => open && loadDocuments()"
            >
              <el-option
                v-for="item in documents"
                :key="item.id"
                :label="
                  item.status === 'disabled'
                    ? `${item.name}（停用）`
                    : item.name
                "
                :value="item.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item>
            <OwlButton
              intent="refresh"
              @click="loadDocuments().then(() => onSearch())"
              >刷新</OwlButton
            >
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #title>
        <LegalSwitch />
      </template>
      <template #buttons>
        <Perms :value="ADMIN_PERMS.legal.createVersion">
          <OwlButton
            intent="add"
            type="primary"
            :disabled="!form.documentId"
            @click="openDialog()"
          >
            新增草稿
          </OwlButton>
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
            <OwlAction action="view" label="查看" @click="openContent(row)" />
            <Perms :value="ADMIN_PERMS.legal.updateVersion">
              <OwlAction
                action="edit"
                label="修改"
                v-if="row.status === 'draft'"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.legal.publishVersion">
              <OwlButton
                intent="publish"
                v-if="row.status === 'draft'"
                link
                type="primary"
                :size="size"
                @click="openPublish(row)"
              >
                发布
              </OwlButton>
            </Perms>
            <Perms :value="ADMIN_PERMS.legal.deleteVersion">
              <el-popconfirm
                v-if="row.status === 'draft'"
                :title="`删除草稿 ${row.version}？`"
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
