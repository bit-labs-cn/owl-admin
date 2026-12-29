<script setup lang="ts">
import { computed, ref } from "vue";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { ADMIN_PERMS } from "../../permissions";
import SchedulerSwitch from "./SchedulerSwitch.vue";
import { useRuns } from "./useRuns";
import { createRunColumns } from "./runColumns";
import {
  canCancelRun,
  canRetryRun,
  runStatusOptions,
  triggerTypeOptions
} from "./constants";
import { useSchedulerActions } from "./useSchedulerActions";
const { confirmCancelRun, confirmRetryRun, openCleanupRuns, openRunDetail } =
  useSchedulerActions();


const props = defineProps<{
  tab: "jobs" | "runs";
  jobFilter?: { jobId: string; jobCode: string } | null;
}>();

const emit = defineEmits<{
  (e: "update:tab", value: "jobs" | "runs"): void;
  (e: "changed"): void;
}>();

const formRef = ref();

const {
  form,
  jobFilter,
  loading,
  dataList,
  autoRefresh,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange,
  toggleAutoRefresh
} = useRuns();

// 从任务列表「记录」跳进来时，按该任务过滤；组件是 v-if 挂载的，初始化时直接生效
if (props.jobFilter) {
  jobFilter.value = { ...props.jobFilter };
  form.jobCode = props.jobFilter.jobCode;
}

const columns = computed(() => createRunColumns(pagination));

function reload() {
  onSearch(true);
  emit("changed");
}

function clearFilter() {
  jobFilter.value = null;
  form.jobCode = "";
  pagination.currentPage = 1;
  onSearch();
}
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="执行记录" :loading="loading" :total="pagination.total" :columns="columns" @refresh="reload">
      <template v-if="$slots.summary" #summary><slot name="summary" /></template>
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch()"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="jobCode">
            <el-input
              aria-label="任务编码"
              placeholder="任务编码（精确匹配）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.jobCode"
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
                v-for="item in runStatusOptions"
                :key="item.value"
                :label="item.label"
                :value="item.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="triggerType">
            <el-select
              aria-label="触发方式"
              placeholder="全部触发方式"
              v-model="form.triggerType"
              clearable
              class="!w-[170px]"
            >
              <el-option
                v-for="item in triggerTypeOptions"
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
            <OwlButton
              intent="reset"
              v-if="jobFilter"
              link
              type="primary"
              @click="clearFilter"
            >
              清除任务筛选
            </OwlButton>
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
        <el-switch
          :model-value="autoRefresh"
          active-text="自动刷新"
          class="mr-4"
          @update:model-value="toggleAutoRefresh"
        />
        <Perms :value="ADMIN_PERMS.scheduler.cleanup">
          <OwlButton
            intent="delete"
            type="danger"
            plain
            @click="openCleanupRuns(reload)"
          >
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
            <Perms :value="ADMIN_PERMS.scheduler.runDetail">
              <OwlAction
                action="view"
                label="详情"
                @click="openRunDetail(row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.scheduler.retryRun">
              <OwlButton
                intent="retry"
                v-if="canRetryRun(row.status)"
                class="reset-margin"
                link
                type="warning"
                :size="size"
                @click="confirmRetryRun(row, reload)"
              >
                重试
              </OwlButton>
            </Perms>
            <Perms :value="ADMIN_PERMS.scheduler.cancelRun">
              <OwlButton
                intent="cancelTask"
                v-if="canCancelRun(row.status)"
                class="reset-margin"
                link
                type="danger"
                :size="size"
                @click="confirmCancelRun(row, reload)"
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
