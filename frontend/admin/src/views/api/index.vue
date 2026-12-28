<script setup lang="ts">
import { ref } from "vue";
import { useApiList } from "./useApiList";
import { createColumns } from "./columns";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";

defineOptions({
  name: "SystemApi"
});

const formRef = ref();
const tableRef = ref();
const { form, loading, dataList, onSearch, resetForm, handleSelectionChange } =
  useApiList();
const columns = createColumns();
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="接口管理"
      description="查找接口及其请求方式和访问权限"
      :loading="loading"
      :columns="columns"
      :tableRef="tableRef?.getTableRef()"
      @refresh="onSearch"
    >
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
              aria-label="关键字"
              placeholder="搜索名称或 URL"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.keyword"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="method">
            <el-select
              aria-label="请求方式"
              placeholder="全部请求方式"
              v-model="form.method"
              clearable
              class="!w-[170px]"
            >
              <el-option label="GET" value="GET" />
              <el-option label="POST" value="POST" />
              <el-option label="PUT" value="PUT" />
              <el-option label="DELETE" value="DELETE" />
            </el-select>
          </el-form-item>
          <el-form-item prop="operateLog">
            <el-select
              aria-label="操作日志"
              placeholder="全部操作日志"
              v-model="form.operateLog"
              clearable
              class="!w-[170px]"
            >
              <el-option label="记录" value="1" />
              <el-option label="不记录" value="0" />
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
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          align-whole="left"
          row-key="id"
          showOverflowTooltip
          table-layout="auto"
          default-expand-all
          :loading="loading"
          :size="size"
          :data="dataList"
          :columns="dynamicColumns"
          @selection-change="handleSelectionChange"
        />
      </template>
    </OwlTableBar>
  </div>
</template>
