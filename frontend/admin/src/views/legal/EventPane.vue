<script setup lang="ts">
import { ref, h, computed } from "vue";
import { useEventList } from "./useEventList";
import { createEventColumns } from "./eventColumns";
import EventDetail from "./EventDetail.vue";
import LegalSwitch from "./LegalSwitch.vue";
import type { LegalEventRow } from "./types";
import { useDialog } from "@bit-labs.cn/owl-ui/ui";

const dialogService = useDialog();

const formRef = ref();
const {
  form,
  documents,
  scenes,
  loading,
  dataList,
  pagination,
  onSearch,
  resetForm,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useEventList();

function openUser(row: LegalEventRow) {
  dialogService.open({
    title: row.userLabel || "用户",
    width: "720px",
    draggable: true,
    alignCenter: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () => h(EventDetail, { event: row })
  });
}

const columns = computed(() => createEventColumns(pagination, openUser));
</script>

<template>
  <div class="owl-list-pane">
    <OwlTableBar title="同意记录" :loading="loading" :total="pagination.total" :columns="columns" @refresh="onSearch">
      <template #filters>
        <OwlSearchBar
          @submit.prevent="onSearch"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="documentKey">
            <el-select
              aria-label="条款"
              placeholder="全部条款"
              v-model="form.documentKey"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="item in documents"
                :key="item.key"
                :label="item.name"
                :value="item.key"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="sceneKey">
            <el-select
              aria-label="场景"
              placeholder="全部场景"
              v-model="form.sceneKey"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="item in scenes"
                :key="item.key"
                :label="item.name"
                :value="item.key"
              />
            </el-select>
          </el-form-item>
          <el-form-item prop="action">
            <el-select
              aria-label="动作"
              placeholder="全部动作"
              v-model="form.action"
              clearable
              class="!w-[138px]"
            >
              <el-option label="同意" value="accept" />
              <el-option label="拒绝" value="decline" />
              <el-option label="撤回" value="withdraw" />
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
      <template #title>
        <LegalSwitch />
      </template>
      <template #default="{ size, dynamicColumns }">
        <OwlTable
          height="100%"
          align-whole="left"
          row-key="id"
          :loading="loading"
          :size="size"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        />
      </template>
    </OwlTableBar>
  </div>
</template>
