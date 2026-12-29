<script setup lang="ts">
import { computed, h, ref } from "vue";
import {
  confirmation,
  message,
  useDialog,
  useRenderIcon
} from "@bit-labs.cn/owl-ui/ui";
import { cleanupEvents } from "@bit-labs.cn/owl-admin-ui/api/event";
import EventLogSwitch from "./EventLogSwitch.vue";
import CleanupForm from "./CleanupForm.vue";
import { useOutboxList } from "./useOutboxList";
import { createOutboxColumns } from "./outboxColumns";
import { OutboxStatus, outboxStatusOptions } from "../status";
import { useEventActions } from "../useEventActions";
const { confirmRetryOutbox, openOutboxDetail } = useEventActions();
import { ADMIN_PERMS } from "../../../permissions";
import type { EventOutboxRow } from "../types";

const dialogService = useDialog();

const props = defineProps<{ initialStatus?: string | number }>();

const formRef = ref();
const cleanupFormRef = ref();

const {
  form,
  loading,
  dataList,
  pagination,
  autoRefresh,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange,
  toggleAutoRefresh
} = useOutboxList(props.initialStatus);

const columns = computed(() => createOutboxColumns(pagination));

function onRetry(row: EventOutboxRow) {
  confirmRetryOutbox(row, () => onSearch());
}

function openCleanup() {
  dialogService.open({
    title: "清理事件历史",
    props: { formInline: { olderThanDays: 30, targets: ["outbox"] } },
    width: "540px",
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: ({ options }) =>
      h(CleanupForm, {
        ref: cleanupFormRef,
        formInline: options.props.formInline
      }),
    beforeSure: done => {
      const formEl = cleanupFormRef.value?.getRef();
      const data = cleanupFormRef.value?.getFormData();
      return formEl?.validate(async (valid: boolean) => {
        if (!valid) return;
        try {
          await confirmation.confirm(
            `将删除 ${data.olderThanDays} 天之前已结束的事件记录，删除后不可恢复，确认继续吗？`,
            "确认清理",
            {
              confirmButtonText: "清理",
              cancelButtonText: "取消",
              type: "warning",
              draggable: true,
              closeOnClickModal: false,
              closeOnPressEscape: false
            }
          );
        } catch {
          return;
        }

        try {
          const res = await cleanupEvents({
            olderThanDays: data.olderThanDays,
            targets: data.targets
          });
          const result = (res?.data ?? {}) as unknown as {
            outboxDeleted?: number;
            inboxDeleted?: number;
          };
          done();
          message(
            `已删除：发件箱 ${result.outboxDeleted ?? 0} 条，收件箱 ${result.inboxDeleted ?? 0} 条`,
            { type: "success" }
          );
          onSearch();
        } catch (err) {
          message(err instanceof Error ? err.message : "清理失败", {
            type: "error"
          });
        }
      });
    }
  });
}
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="发件箱" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch()">
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch()"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="eventId">
            <el-input
              aria-label="事件ID"
              placeholder="事件编号（精确匹配）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.eventId"
              clearable
              class="!w-[220px]"
            />
          </el-form-item>
          <el-form-item prop="eventType">
            <el-input
              aria-label="事件类型"
              placeholder="事件类型（支持模糊匹配）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.eventType"
              clearable
              class="!w-[220px]"
            />
          </el-form-item>
          <el-form-item prop="source">
            <el-input
              aria-label="来源"
              placeholder="搜索来源"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.source"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="subject">
            <el-input
              aria-label="业务实体"
              placeholder="业务实体（如 issue:1001）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.subject"
              clearable
              class="!w-[220px]"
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
                v-for="item in outboxStatusOptions"
                :key="item.value"
                :label="item.label"
                :value="item.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="创建时间：" prop="createdAt">
            <el-date-picker
              v-model="form.createdAt"
              type="datetimerange"
              range-separator="至"
              start-placeholder="开始时间"
              end-placeholder="结束时间"
              value-format="YYYY-MM-DD HH:mm:ss"
              class="!w-[360px]"
              clearable
            />
          </el-form-item>
          <el-form-item>
            <OwlButton intent="search" type="primary" plain :loading="loading" native-type="submit">
              搜索
            </OwlButton>
            <OwlButton intent="reset" plain @click="resetForm(formRef)"> 重置 </OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #title>
        <EventLogSwitch />
      </template>
      <template #buttons>
        <el-switch
          :model-value="autoRefresh"
          active-text="自动刷新"
          class="mr-4"
          @update:model-value="toggleAutoRefresh"
        />
        <Perms :value="ADMIN_PERMS.event.cleanup">
          <OwlButton intent="delete" type="danger" plain @click="openCleanup">
            清理历史
          </OwlButton>
        </Perms>
      </template>
      <template #default="{ size, dynamicColumns }">
        <OwlTable
          height="100%"
          align-whole="left"
          row-key="id"
          showOverflowTooltip
          table-layout="auto"
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.event.outboxDetail">
              <OwlAction
                action="view"
                label="详情"
                @click="openOutboxDetail(row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.event.retryOutbox">
              <OwlButton
                intent="retry"
                v-if="row.status !== OutboxStatus.Sent"
                class="reset-margin"
                link
                type="warning"
                :size="size"
                @click="onRetry(row)"
              >
                重投
              </OwlButton>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
