<script setup lang="ts">
import { computed, ref } from "vue";
import { useDictList } from "./useDictList";
import { createDictColumns, createDictItemColumns } from "./columns";
import { PureTableBar } from "@bit-labs.cn/owl-ui/components/RePureTableBar";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/components/ReIcon/src/hooks";
import { deviceDetection } from "@pureadmin/utils";
import { usePublicHooks } from "../hooks";

import Refresh from "@iconify-icons/ep/refresh";

defineOptions({
  name: "SystemDict"
});

const formRef = ref();
const { tagStyle } = usePublicHooks();

const {
  form,
  dataList,
  itemList,
  curDict,
  loading,
  itemLoading,
  pagination,
  onSearch,
  resetForm,
  selectDict,
  refreshItems,
  rowStyle,
  handleSizeChange,
  handleCurrentChange
} = useDictList();

const dictColumns = computed(() => createDictColumns({ pagination, tagStyle }));
const itemColumns = computed(() => createDictItemColumns({ tagStyle }));

function handleSearch() {
  pagination.currentPage = 1;
  onSearch();
}
</script>

<template>
  <div class="main">
    <el-form
      ref="formRef"
      :inline="true"
      :model="form"
      class="search-form bg-bg_color w-[99/100] pl-8 pt-[12px] overflow-auto"
    >
      <el-form-item label="字典名称：" prop="name">
        <el-input
          v-model="form.name"
          placeholder="请输入字典名称"
          clearable
          class="!w-[180px]"
          @keyup.enter="handleSearch"
        />
      </el-form-item>
      <el-form-item label="字典类型：" prop="type">
        <el-input
          v-model="form.type"
          placeholder="请输入字典类型"
          clearable
          class="!w-[180px]"
          @keyup.enter="handleSearch"
        />
      </el-form-item>
      <el-form-item label="状态：" prop="status">
        <el-select
          v-model="form.status"
          placeholder="请选择"
          clearable
          class="!w-[120px]"
        >
          <el-option label="启用" value="1" />
          <el-option label="禁用" value="2" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button
          type="primary"
          :icon="useRenderIcon('ri:search-line')"
          :loading="loading"
          @click="handleSearch"
        >
          搜索
        </el-button>
        <el-button :icon="useRenderIcon(Refresh)" @click="resetForm(formRef)">
          重置
        </el-button>
      </el-form-item>
    </el-form>

    <div
      :class="[
        'flex gap-2 min-h-0 items-stretch',
        deviceDetection() ? 'flex-wrap' : ''
      ]"
    >
      <PureTableBar
        :class="[
          deviceDetection() ? 'w-full' : 'w-[54%] min-w-0',
          'min-h-0'
        ]"
        :columns="dictColumns"
        @refresh="onSearch"
      >
        <template #title>
          <div class="flex items-center gap-2 min-w-0">
            <p class="font-bold truncate">字典列表</p>
            <el-tag size="small" type="info" effect="plain">
              后端统一管理 · 只读
            </el-tag>
          </div>
        </template>
        <template v-slot="{ size, dynamicColumns }">
          <pure-table
            border
            adaptive
            :adaptiveConfig="{ offsetBottom: 108 }"
            align-whole="center"
            row-key="id"
            showOverflowTooltip
            table-layout="auto"
            :loading="loading"
            :size="size"
            :data="dataList"
            :columns="dynamicColumns"
            :pagination="{ ...pagination, size }"
            :row-style="rowStyle"
            :header-cell-style="{
              background: 'var(--el-fill-color-light)',
              color: 'var(--el-text-color-primary)'
            }"
            @row-click="selectDict"
            @page-size-change="handleSizeChange"
            @page-current-change="handleCurrentChange"
          />
        </template>
      </PureTableBar>

      <PureTableBar
        :class="[
          deviceDetection() ? 'w-full' : 'flex-1 min-w-0',
          'min-h-0'
        ]"
        :title="curDict ? `字典详情（${curDict.name}）` : '字典详情'"
        :columns="itemColumns"
        @refresh="refreshItems"
      >
        <template v-slot="{ size, dynamicColumns }">
          <pure-table
            border
            adaptive
            :adaptiveConfig="{ offsetBottom: 45 }"
            align-whole="center"
            row-key="id"
            showOverflowTooltip
            table-layout="auto"
            :loading="itemLoading"
            :size="size"
            :data="itemList"
            :columns="dynamicColumns"
            :header-cell-style="{
              background: 'var(--el-fill-color-light)',
              color: 'var(--el-text-color-primary)'
            }"
          />
        </template>
      </PureTableBar>
    </div>
  </div>
</template>

<style lang="scss" scoped>
:deep(.el-table__inner-wrapper::before) {
  height: 0;
}

.search-form {
  :deep(.el-form-item) {
    margin-bottom: 12px;
  }
}
</style>
