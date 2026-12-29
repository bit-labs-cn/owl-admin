<script setup lang="ts">
import { h, ref } from "vue";
import { message, useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { inboxAPI } from "../../api/notify";
import { confirmAction } from "../../confirm";
import {
  KindTodo,
  ReadStatusUnread,
  TodoStatusDone,
  TodoStatusPending
} from "../../constants";
import { tableHeaderStyle } from "../../format";
import { readStatusOptions } from "../../labels";
import InboxDetail from "./InboxDetail.vue";
import { createInboxColumns } from "./columns";
import type { InboxRow } from "./types";
import { useInboxList } from "./useInboxList";

const dialogService = useDialog();

defineOptions({ name: "NotifyInbox" });

const formRef = ref();
const {
  form,
  typeOptions,
  loading,
  dataList,
  counts,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useInboxList();
const columns = createInboxColumns();

function openDetail(row: InboxRow) {
  dialogService.open({
    title: "消息详情",
    width: "640px",
    hideFooter: true,
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    contentRenderer: () => h(InboxDetail, { row })
  });
  if (row.readStatus === ReadStatusUnread) {
    inboxAPI.read({ ids: [row.id] }).then(() => onSearch());
  }
}

async function markRead(row: InboxRow) {
  await inboxAPI.read({ ids: [row.id] });
  message("已标为已读", { type: "success" });
  onSearch();
}

async function readAll() {
  if (!(await confirmAction("确认把全部消息标为已读吗？", "全部已读"))) return;
  await inboxAPI.readAll();
  message("已全部标为已读", { type: "success" });
  onSearch();
}

async function remove(row: InboxRow) {
  if (!(await confirmAction(`确认删除「${row.title}」吗？`, "删除消息")))
    return;
  await inboxAPI.remove(row.id);
  message("已删除", { type: "success" });
  onSearch();
}

async function done(row: InboxRow) {
  await inboxAPI.done(row.id);
  message("待办已完成", { type: "success" });
  onSearch();
}

async function reopen(row: InboxRow) {
  await inboxAPI.reopen(row.id);
  message("待办已重开", { type: "success" });
  onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="我的消息" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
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
          <el-form-item prop="readStatus">
            <el-select
              aria-label="阅读"
              placeholder="全部阅读"
              v-model="form.readStatus"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="item in readStatusOptions"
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
        <span class="counts">
          未读通知 {{ counts.unreadNotice ?? counts.notice ?? 0 }} · 待办事项
          {{ counts.pendingTodo ?? counts.todo ?? 0 }}
        </span>
        <OwlButton intent="checkAll" type="success" plain @click="readAll">全部已读</OwlButton>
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
            <OwlAction action="view" label="查看" @click="openDetail(row)" />
            <OwlButton
              intent="read"
              v-if="row.readStatus === ReadStatusUnread"
              link
              type="primary"
              :size="size"
              @click="markRead(row)"
            >
              已读
            </OwlButton>
            <OwlButton
              intent="finish"
              v-if="
                row.kind === KindTodo && row.todoStatus === TodoStatusPending
              "
              link
              type="success"
              :size="size"
              @click="done(row)"
            >
              完成
            </OwlButton>
            <OwlButton
              intent="retry"
              v-if="row.kind === KindTodo && row.todoStatus === TodoStatusDone"
              link
              type="warning"
              :size="size"
              @click="reopen(row)"
            >
              重开
            </OwlButton>
            <OwlAction action="delete" label="删除" @click="remove(row)" />
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>

<style lang="scss" scoped>
.counts {
  margin-right: 12px;
  color: var(--el-text-color-secondary);
}

.muted {
  color: var(--el-text-color-secondary);
}
</style>
