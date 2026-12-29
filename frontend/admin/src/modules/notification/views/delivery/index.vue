<script setup lang="ts">
import { h, ref } from "vue";
import { message, useDialog } from "@bit-labs.cn/owl-ui/ui";
import { deliveryAPI } from "../../api/notify";
import { confirmAction } from "../../confirm";
import { DeliveryStatusFailed } from "../../constants";
import { tableHeaderStyle } from "../../format";
import {
  channelOptions,
  deliveryStatusOptions,
  recipientTypeOptions
} from "../../labels";
import { NOTIFY_PERMS } from "../../../../permissions";
import DeliveryDetail from "./DeliveryDetail.vue";
import { createDeliveryColumns } from "./columns";
import { createDeliveryDetailColumns } from "./detailColumns";
import type { DeliveryBatchRow, DeliveryRow } from "./types";
import { useDeliveryList } from "./useDeliveryList";

const dialogService = useDialog();

defineOptions({ name: "NotifyDelivery" });

const formRef = ref();
const {
  form,
  dataList,
  loading,
  detailList,
  detailLoading,
  pagination,
  onSearch,
  loadDetail,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useDeliveryList();
const columns = createDeliveryColumns();
const detailColumns = createDeliveryDetailColumns();

async function openDetail(row: DeliveryBatchRow) {
  await loadDetail(row);

  dialogService.open({
    title: `发送明细 · ${row.title}`,
    width: "980px",
    hideFooter: true,
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    contentRenderer: () =>
      h(DeliveryDetail, {
        rows: detailList.value,
        loading: detailLoading.value,
        columns: detailColumns,
        onRetry: (item: DeliveryRow) => retryOne(item)
      })
  });
}

async function retryOne(row: DeliveryRow) {
  if (
    !(await confirmAction(
      `确认重试「${row.title}」到 ${row.userName} 吗？`,
      "重试发送"
    ))
  )
    return;

  await deliveryAPI.retry(row.id);
  message("已重新提交", { type: "success" });
  onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="发送记录" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="channel">
            <el-select
              aria-label="渠道"
              placeholder="全部渠道"
              v-model="form.channel"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="item in channelOptions"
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
                v-for="item in deliveryStatusOptions"
                :key="item.value"
                :label="item.label"
                :value="item.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="recipientType">
            <el-select
              aria-label="接收人类型"
              placeholder="全部接收人类型"
              v-model="form.recipientType"
              clearable
              class="!w-[170px]"
            >
              <el-option
                v-for="item in recipientTypeOptions"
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
          row-key="messageId"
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
            <el-empty description="暂无发送记录" />
          </template>
          <template #operation="{ row }">
            <Perms :value="NOTIFY_PERMS.delivery.detail">
              <OwlButton
                intent="view"
                link
                type="primary"
                :size="size"
                @click="openDetail(row)"
                >明细</OwlButton
              >
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>

<style lang="scss" scoped>

.batch-title {
  display: flex;
  flex-direction: column;
  gap: 2px;
  line-height: 1.4;
}

.batch-meta {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.batch-progress {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.batch-progress-text {
  font-size: 12px;
  color: var(--el-text-color-regular);
}

.batch-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.muted {
  color: var(--el-text-color-secondary);
}
</style>
