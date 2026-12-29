<script setup lang="ts">
import { computed, ref } from "vue";
import { useDictList } from "./useDictList";
import { createDictColumns, createDictItemColumns } from "./columns";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";

defineOptions({
  name: "SystemDict"
});

const formRef = ref();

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
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useDictList();

const dictColumns = computed(() => createDictColumns({ pagination }));
const itemColumns = computed(() => createDictItemColumns());

function handleSearch() {
  pagination.currentPage = 1;
  onSearch();
}
</script>

<template>
  <div class="owl-list-page">
    <header class="owl-page-heading">
      <div class="owl-page-intro">
        <h2>数据字典</h2>
      </div>
    </header>
    <div class="owl-list-pane owl-list-split">
      <OwlTableBar :loading="loading" :columns="dictColumns" @refresh="onSearch">
        <template #filters>
          <OwlSearchBar
            @submit.prevent="handleSearch"
            ref="formRef"
            :inline="true"
            :model="form"
            class="search-form"
          >
            <el-form-item prop="name">
              <el-input
                aria-label="字典名称"
                placeholder="搜索字典名称"
                :prefix-icon="useRenderIcon('ri:search-line')"
                v-model="form.name"
                clearable
                class="!w-[180px]"
              />
            </el-form-item>
            <el-form-item prop="type">
              <el-input
                aria-label="字典类型"
                placeholder="搜索字典类型"
                :prefix-icon="useRenderIcon('ri:search-line')"
                v-model="form.type"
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
                <el-option label="启用" value="1" />
                <el-option label="禁用" value="2" />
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
          <div class="flex items-center gap-2 min-w-0">
            <p class="font-bold truncate">字典列表</p>
            <el-tag size="small" type="info" effect="plain">
              只读
            </el-tag>
          </div>
        </template>
        <template v-slot="{ size, dynamicColumns }">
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
            :row-style="rowStyle"
            @row-click="selectDict"
            @page-size-change="handleSizeChange"
            @page-current-change="handleCurrentChange"
          />
        </template>
      </OwlTableBar>

      <OwlTableBar
        :title="curDict ? `字典详情（${curDict.name}）` : '字典详情'"
        :columns="itemColumns"
        :loading="itemLoading"
        @refresh="refreshItems"
      >
        <template v-slot="{ size, dynamicColumns }">
          <OwlTable
            height="100%"
            align-whole="left"
            row-key="id"
            showOverflowTooltip
            table-layout="auto"
            :loading="itemLoading"
            :size="size"
            :data="itemList"
            :columns="dynamicColumns"
          />
        </template>
      </OwlTableBar>
    </div>
  </div>
</template>
