<script setup lang="ts">
import { computed, ref } from "vue";
import { useRenderIcon, message } from "@bit-labs.cn/owl-ui/ui";
import { changeSchedulerJobStatus } from "@bit-labs.cn/owl-admin-ui/api/scheduler";
import { ADMIN_PERMS } from "../../permissions";
import SchedulerSwitch from "./SchedulerSwitch.vue";
import { useJobs } from "./useJobs";
import { createJobColumns } from "./columns";
import {
  SchedulerJobSource,
  SchedulerJobStatus,
  canTriggerJob,
  jobSourceOptions,
  jobStatusOptions
} from "./constants";
import { useSchedulerActions } from "./useSchedulerActions";
const { confirmDeleteJob, openJobDetail, openJobForm, openTriggerDialog } =
  useSchedulerActions();
import type { SchedulerJobRow } from "./types";


const props = defineProps<{
  tab: "jobs" | "runs";
}>();

const emit = defineEmits<{
  (e: "update:tab", value: "jobs" | "runs"): void;
  (e: "open-runs", row: SchedulerJobRow): void;
  (e: "changed"): void;
}>();

const formRef = ref();

const {
  form,
  loading,
  dataList,
  switchLoadMap,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useJobs();

const columns = computed(() =>
  createJobColumns({ pagination, switchLoadMap, onChangeStatus })
);

function reload() {
  onSearch(true);
  emit("changed");
}

function onChangeStatus({
  row,
  index
}: {
  row: SchedulerJobRow;
  index: number;
}) {
  const target = row.status;
  const previous =
    target === SchedulerJobStatus.Enabled
      ? SchedulerJobStatus.Disabled
      : SchedulerJobStatus.Enabled;

  switchLoadMap.value[index] = { loading: true };
  changeSchedulerJobStatus(row.id, target)
    .then(() => {
      message(target === SchedulerJobStatus.Enabled ? "已启用" : "已停用", {
        type: "success"
      });
      reload();
    })
    .catch(err => {
      // 接口失败时把开关拨回去，避免界面状态与后端不一致
      row.status = previous;
      message(err instanceof Error ? err.message : "状态修改失败", {
        type: "error"
      });
    })
    .finally(() => {
      switchLoadMap.value[index] = { loading: false };
    });
}

function handleCreate() {
  openJobForm(null, reload);
}

function handleEdit(row: SchedulerJobRow) {
  openJobForm(row, reload);
}

function handleDelete(row: SchedulerJobRow) {
  confirmDeleteJob(row, reload);
}

function handleTrigger(row: SchedulerJobRow) {
  // 触发后直接跳到该任务的执行记录，方便立即看到结果
  openTriggerDialog(row, () => {
    emit("changed");
    handleOpenRuns(row);
  });
}

function handleOpenRuns(row: SchedulerJobRow) {
  emit("open-runs", row);
}
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="定时任务" :loading="loading" :total="pagination.total" :columns="columns" @refresh="reload">
      <template v-if="$slots.summary" #summary><slot name="summary" /></template>
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch()"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="name">
            <el-input
              aria-label="任务名称"
              placeholder="任务名称（支持模糊匹配）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[220px]"
            />
          </el-form-item>
          <el-form-item prop="ownerApp">
            <el-input
              aria-label="所属子系统"
              placeholder="所属子系统（如 cms）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.ownerApp"
              clearable
              class="!w-[220px]"
            />
          </el-form-item>
          <el-form-item prop="source">
            <el-select
              aria-label="来源"
              placeholder="全部来源"
              v-model="form.source"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="item in jobSourceOptions"
                :key="item.value"
                :label="item.label"
                :value="item.value"
              />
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
              <el-option
                v-for="item in jobStatusOptions"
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
            <OwlButton intent="reset" plain @click="resetForm(formRef)"> 重置 </OwlButton>
          </el-form-item>
        </OwlSearchBar>
      </template>
      <template #title>
        <SchedulerSwitch
          :model-value="props.tab"
          @update:model-value="value => emit('update:tab', value)"
        />
      </template>
      <template #buttons>
        <Perms :value="ADMIN_PERMS.scheduler.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="handleCreate"
          >
            新建任务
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
            <Perms :value="ADMIN_PERMS.scheduler.detail">
              <OwlAction
                action="view"
                label="详情"
                @click="openJobDetail(row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.scheduler.trigger">
              <OwlButton
                intent="enable"
                class="reset-margin"
                link
                type="success"
                :size="size"
                :disabled="!canTriggerJob(row)"
                @click="handleTrigger(row)"
              >
                触发
              </OwlButton>
            </Perms>
            <Perms :value="ADMIN_PERMS.scheduler.runs">
              <OwlButton
                intent="history"
                class="reset-margin"
                link
                type="info"
                :size="size"
                @click="handleOpenRuns(row)"
              >
                记录
              </OwlButton>
            </Perms>
            <Perms :value="ADMIN_PERMS.scheduler.update">
              <OwlAction
                action="edit"
                label="编辑"
                v-if="row.source === SchedulerJobSource.Custom"
                @click="handleEdit(row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.scheduler.delete">
              <OwlAction
                action="delete"
                label="删除"
                v-if="row.source === SchedulerJobSource.Custom"
                @click="handleDelete(row)"
              />
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
