<script setup lang="ts">
import { h, ref } from "vue";
import {
  message as toast,
  useDialog,
  useRenderIcon
} from "@bit-labs.cn/owl-ui/ui";
import { tableHeaderStyle } from "../../format";
import { NOTIFY_PERMS } from "../../../../permissions";
import MessageDetail from "./MessageDetail.vue";
import { createMessageColumns } from "./columns";
import type { MessageRow } from "./types";
import { useMessageList } from "./useMessageList";

const dialogService = useDialog();

defineOptions({ name: "NotifyMessage" });

const formRef = ref();
const {
  form,
  typeOptions,
  dataList,
  loading,
  detail,
  pagination,
  onSearch,
  loadDetail,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useMessageList();
const columns = createMessageColumns();

async function showDetail(row: MessageRow) {
  try {
    await loadDetail(row);
  } catch {
    toast("消息详情加载失败", { type: "error" });
    return;
  }
  dialogService.open({
    title: "消息接收情况",
    width: "860px",
    hideFooter: true,
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    contentRenderer: () => h(MessageDetail, { detail: detail.value })
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="消息记录" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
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
              description="暂无消息"
            />
          </template>
          <template #operation="{ row }">
            <Perms :value="NOTIFY_PERMS.message.detail">
              <OwlButton
                intent="history"
                link
                type="primary"
                :size="size"
                @click="showDetail(row)"
                >接收情况</OwlButton
              >
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>

<style lang="scss" scoped>
.read-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.read-text {
  font-size: 12px;
  color: var(--el-text-color-regular);
}

.unread {
  margin-left: 6px;
  color: var(--el-color-warning);
}

.all-read {
  margin-left: 6px;
  color: var(--el-color-success);
}

.muted {
  color: var(--el-text-color-secondary);
}
</style>
