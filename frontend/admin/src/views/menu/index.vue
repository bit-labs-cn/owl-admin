<script setup lang="ts">
import { ref, h } from "vue";
import { useMenuList } from "./useMenuList";
import { createColumns } from "./columns";
import MenuForm from "./MenuForm.vue";
import type { MenuFormData } from "./types";
import { useDialog, message, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { transformI18n } from "@bit-labs.cn/owl-ui/i18n";
import { cloneDeep, deviceDetection } from "@pureadmin/utils";


const dialogService = useDialog();

defineOptions({
  name: "SystemMenu"
});

const formRef = ref();
const tableRef = ref();
const menuFormRef = ref();

const {
  form,
  loading,
  dataList,
  onSearch,
  resetForm,
  formatHigherMenuOptions,
  handleSelectionChange
} = useMenuList();
const columns = createColumns();

function openDialog(title = "新增", row?: MenuFormData) {
  dialogService.open({
    title: `${title}菜单`,
    props: {
      formInline: {
        menuType: row?.menuType ?? 0,
        higherMenuOptions: formatHigherMenuOptions(cloneDeep(dataList.value)),
        parentId: row?.parentId ?? 0,
        title: row?.title ?? "",
        name: row?.name ?? "",
        path: row?.path ?? "",
        component: row?.component ?? "",
        rank: row?.rank ?? 99,
        redirect: row?.redirect ?? "",
        icon: row?.icon ?? "",
        extraIcon: row?.extraIcon ?? "",
        enterTransition: row?.enterTransition ?? "",
        leaveTransition: row?.leaveTransition ?? "",
        activePath: row?.activePath ?? "",
        auths: row?.auths ?? "",
        frameSrc: row?.frameSrc ?? "",
        frameLoading: row?.frameLoading ?? true,
        keepAlive: row?.keepAlive ?? false,
        hiddenTag: row?.hiddenTag ?? false,
        fixedTag: row?.fixedTag ?? false,
        showLink: row?.showLink ?? true,
        showParent: row?.showParent ?? false
      }
    },
    width: "45%",
    draggable: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    closeOnClickModal: false,
    contentRenderer: () => h(MenuForm, { ref: menuFormRef, formInline: null }),
    beforeSure: (done, { options }) => {
      const FormRef = menuFormRef.value.getRef();
      const curData = options.props.formInline as MenuFormData;
      FormRef.validate(valid => {
        if (!valid) return;
        message(
          "菜单「" + transformI18n(curData.title) + "」为预览，未写入后台",
          { type: "info" }
        );
        done();
      });
    }
  });
}

function handleDelete(row) {
  message("菜单「" + transformI18n(row.title) + "」由后台维护，未删除", {
    type: "info"
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="菜单管理"
      description="管理导航层级、页面入口和操作权限"
      :loading="loading"
      :columns="columns"
      :isExpandAll="false"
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
          <el-form-item prop="title">
            <el-input
              aria-label="菜单名称"
              placeholder="搜索菜单名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.title"
              clearable
              class="!w-[180px]"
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
      <template #buttons>
        <el-tag type="info" effect="plain">后台统一维护，编辑仅供预览</el-tag>
        <OwlButton
          intent="add"
          type="primary"
          @click="openDialog()"
        >
          新增菜单
        </OwlButton>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          ref="tableRef"
          height="100%"
          align-whole="left"
          row-key="id"
          showOverflowTooltip
          table-layout="auto"
          :loading="loading"
          :size="size"
          :data="dataList"
          :columns="dynamicColumns"
          @selection-change="handleSelectionChange"
        >
          <template #operation="{ row }">
            <OwlAction
              action="edit"
              label="修改"
              @click="openDialog('修改', row)"
            />
            <OwlAction
              action="add"
              label="新增子级"
              @click="openDialog('新增', { parentId: row.id } as any)"
            />
            <el-popconfirm
              :title="`是否确认删除菜单名称为${transformI18n(row.title)}的这条数据${row?.children?.length > 0 ? '。注意下级菜单也会一并删除，请谨慎操作' : ''}`"
              @confirm="handleDelete(row)"
            >
              <template #reference>
                <OwlAction action="delete" label="删除" />
              </template>
            </el-popconfirm>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>
