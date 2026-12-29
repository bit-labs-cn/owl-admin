<script setup lang="ts">
import { ref } from "vue";
import { message as toast, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { scheduleAPI } from "../../api/notify";
import { confirmAction } from "../../confirm";
import { ScheduleStatusFailed, ScheduleStatusPending } from "../../constants";
import { tableHeaderStyle } from "../../format";
import { scheduleStatusOptions } from "../../labels";
import { NOTIFY_PERMS } from "../../../../permissions";
import { createScheduleColumns } from "./columns";
import type { ScheduleRow } from "./types";
import { useScheduleList } from "./useScheduleList";

defineOptions({ name: "NotifySchedule" });

const formRef = ref();
const {
  form,
  dataList,
  loading,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useScheduleList();
const columns = createScheduleColumns();

const busyId = ref("");

async function cancel(row: ScheduleRow) {
  if (
    !(await confirmAction(
      `确认取消「${row.title}」的定时发送吗？`,
      "取消定时发送"
    ))
  )
    return;
  busyId.value = row.id;
  try {
    await scheduleAPI.cancel(row.id);
    toast("已取消，不会再发送", { type: "success" });
    onSearch();
  } finally {
    busyId.value = "";
  }
}

async function sendNow(row: ScheduleRow) {
  if (
    !(await confirmAction(
      `确认立刻发送「${row.title}」吗？不再等到计划时间。`,
      "立即发送"
    ))
  )
    return;
  busyId.value = row.id;
  try {
    await scheduleAPI.sendNow(row.id);
    toast("已发送", { type: "success" });
    onSearch();
  } finally {
    busyId.value = "";
  }
}

async function retry(row: ScheduleRow) {
  busyId.value = row.id;
  try {
    await scheduleAPI.retry(row.id);
    toast("已重新提交发送", { type: "success" });
    onSearch();
  } finally {
    busyId.value = "";
  }
}

function canCancel(row: ScheduleRow) {
  return (
    row.status === ScheduleStatusPending || row.status === ScheduleStatusFailed
  );
}

function canSendNow(row: ScheduleRow) {
  return row.status === ScheduleStatusPending;
}

function canRetry(row: ScheduleRow) {
  return row.status === ScheduleStatusFailed;
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="定时发送" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="keyword">
            <el-input
              aria-label="标题"
              placeholder="搜索标题"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.keyword"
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
                v-for="item in scheduleStatusOptions"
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
          <template #empty>
            <el-empty
              description="暂无定时任务"
            />
          </template>
          <template #operation="{ row }">
            <Perms :value="NOTIFY_PERMS.schedule.sendNow">
              <OwlButton
                intent="send"
                v-if="canSendNow(row)"
                link
                type="primary"
                :size="size"
                :loading="busyId === row.id"
                @click="sendNow(row)"
              >
                立即发送
              </OwlButton>
            </Perms>
            <Perms :value="NOTIFY_PERMS.schedule.retry">
              <OwlButton
                intent="retry"
                v-if="canRetry(row)"
                link
                type="warning"
                :size="size"
                :loading="busyId === row.id"
                @click="retry(row)"
              >
                重试
              </OwlButton>
            </Perms>
            <Perms :value="NOTIFY_PERMS.schedule.cancel">
              <OwlButton
                intent="cancelTask"
                v-if="canCancel(row)"
                link
                type="danger"
                :size="size"
                :loading="busyId === row.id"
                @click="cancel(row)"
              >
                取消
              </OwlButton>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>

<style lang="scss" scoped>

.schedule-title {
  display: flex;
  flex-direction: column;
  gap: 2px;
  line-height: 1.4;
}

.schedule-meta {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.schedule-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.schedule-error {
  color: var(--el-color-danger);
  font-size: 12px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.muted {
  color: var(--el-text-color-secondary);
}
</style>
