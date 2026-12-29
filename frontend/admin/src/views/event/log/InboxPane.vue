<script setup lang="ts">
import { computed, ref } from "vue";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import EventLogSwitch from "./EventLogSwitch.vue";
import { useInboxList } from "./useInboxList";
import { createInboxColumns } from "./inboxColumns";
import { inboxStatusOptions } from "../status";
import { useEventActions } from "../useEventActions";
const { openInboxDetail } = useEventActions();
import { ADMIN_PERMS } from "../../../permissions";

const props = defineProps<{ initialStatus?: string | number }>();

const formRef = ref();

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
} = useInboxList(props.initialStatus);

const columns = computed(() => createInboxColumns(pagination));
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="收件箱" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch()">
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
          <el-form-item prop="consumerGroup">
            <el-input
              aria-label="消费组"
              placeholder="消费组（支持模糊匹配）"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.consumerGroup"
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
                v-for="item in inboxStatusOptions"
                :key="item.value"
                :label="item.label"
                :value="item.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="处理时间：" prop="processedAt">
            <el-date-picker
              v-model="form.processedAt"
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
          @update:model-value="toggleAutoRefresh"
        />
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
            <Perms :value="ADMIN_PERMS.event.inboxDetail">
              <OwlAction
                action="view"
                label="详情"
                @click="openInboxDetail(row)"
              />
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
