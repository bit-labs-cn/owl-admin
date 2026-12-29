<script setup lang="ts">
import { h, ref } from "vue";
import { message, useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { announcementAPI } from "../../api/notify";
import AnnouncementRead from "./AnnouncementRead.vue";
import type { AnnouncementReadView } from "./readTypes";
import { confirmAction } from "../../confirm";
import {
  AnnouncementStatusOffline,
  AnnouncementStatusPublished
} from "../../constants";
import { fromRFC3339, tableHeaderStyle, toRFC3339 } from "../../format";
import { announcementStatusOptions } from "../../labels";
import { NOTIFY_PERMS } from "../../../../permissions";
import AnnouncementForm from "./AnnouncementForm.vue";
import { createAnnouncementColumns } from "./columns";
import {
  emptyAnnouncementForm,
  type AnnouncementFormData,
  type AnnouncementRow
} from "./types";
import { useAnnouncementList } from "./useAnnouncementList";

const dialogService = useDialog();

defineOptions({ name: "NotifyAnnouncement" });

const formRef = ref();
const announcementFormRef = ref();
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
} = useAnnouncementList();
const columns = createAnnouncementColumns();

function toForm(row?: AnnouncementRow): AnnouncementFormData {
  const base = emptyAnnouncementForm();
  if (!row) return base;
  return {
    ...base,
    id: row.id,
    title: row.title,
    content: row.content,
    level: row.level,
    displayMode: row.displayMode,
    targetScope: row.targetScope || "all",
    startAt: fromRFC3339(row.startAt),
    endAt: fromRFC3339(row.endAt),
    status: row.status
  };
}

function openDialog(title = "新增", row?: AnnouncementRow) {
  dialogService.open({
    title: `${title}公告`,
    width: "680px",
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    props: { formInline: toForm(row) },
    contentRenderer: ({ options }) =>
      h(AnnouncementForm, {
        ref: announcementFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const FormRef = announcementFormRef.value.getRef();
      return FormRef.validate((valid: boolean) => {
        if (!valid) return;

        const curData = announcementFormRef.value.getFormData();
        const payload = {
          ...curData,
          startAt: toRFC3339(curData.startAt),
          endAt: toRFC3339(curData.endAt)
        };
        const request = curData.id
          ? announcementAPI.update(curData.id, payload)
          : announcementAPI.create(payload);
        return request.then(() => {
          message("已保存", { type: "success" });
          done();
          onSearch();
        });
      });
    }
  });
}

async function publish(row: AnnouncementRow) {
  if (!(await confirmAction(`确认发布「${row.title}」吗？`, "发布公告")))
    return;
  await announcementAPI.publish(row.id);
  message("已发布", { type: "success" });
  onSearch();
}

async function offline(row: AnnouncementRow) {
  if (!(await confirmAction(`确认下线「${row.title}」吗？`, "下线公告")))
    return;
  await announcementAPI.offline(row.id);
  message("已下线", { type: "success" });
  onSearch();
}

const readView = ref<AnnouncementReadView>();

async function showRead(row: AnnouncementRow) {
  readView.value = undefined;
  try {
    const res = await announcementAPI.readState(row.id);
    readView.value = (res?.data ?? undefined) as
      | AnnouncementReadView
      | undefined;
  } catch {
    message("已读情况加载失败", { type: "error" });
    return;
  }

  dialogService.open({
    title: `已读情况 · ${row.title}`,
    width: "860px",
    hideFooter: true,
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    contentRenderer: () => h(AnnouncementRead, { view: readView.value })
  });
}

async function handleDelete(row: AnnouncementRow) {
  if (!(await confirmAction(`确认删除「${row.title}」吗？`, "删除公告")))
    return;
  await announcementAPI.remove(row.id);
  message("已删除", { type: "success" });
  onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="公告列表" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="title">
            <el-input
              aria-label="标题"
              placeholder="搜索标题"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.title"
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
                v-for="item in announcementStatusOptions"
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
        <Perms :value="NOTIFY_PERMS.announcement.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog('新增')"
            >新增公告</OwlButton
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
            <Perms :value="NOTIFY_PERMS.announcement.readState">
              <OwlButton
                intent="read"
                link
                type="info"
                :size="size"
                @click="showRead(row)"
                >已读情况</OwlButton
              >
            </Perms>
            <Perms :value="NOTIFY_PERMS.announcement.publish">
              <OwlButton
                intent="publish"
                v-if="row.status !== AnnouncementStatusPublished"
                link
                type="success"
                :size="size"
                @click="publish(row)"
              >
                发布
              </OwlButton>
            </Perms>
            <Perms :value="NOTIFY_PERMS.announcement.offline">
              <OwlButton
                intent="disable"
                v-if="row.status !== AnnouncementStatusOffline"
                link
                type="warning"
                :size="size"
                @click="offline(row)"
              >
                下线
              </OwlButton>
            </Perms>
            <Perms :value="NOTIFY_PERMS.announcement.update">
              <OwlAction
                action="edit"
                label="编辑"
                @click="openDialog('编辑', row)"
              />
            </Perms>
            <Perms :value="NOTIFY_PERMS.announcement.delete">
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
