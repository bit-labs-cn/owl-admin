<script setup lang="ts">
import DirectoryViews from "../DirectoryViews.vue";
import DirectorySummary from "../DirectorySummary.vue";
import AppliedFilters from "../AppliedFilters.vue";
import { UserGroupStatus } from "./types";
import { ref, h, computed } from "vue";
import { useUserGroupList } from "./useUserGroupList";
import { createColumns } from "./columns";
import UserGroupForm from "./UserGroupForm.vue";
import UserGroupUserListDialog from "./UserGroupUserListDialog.vue";
import type { UserGroupFormData } from "./types";
import { userGroupAPI } from "@bit-labs.cn/owl-admin-ui/api/user-group";
import { useDialog, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { deviceDetection } from "@pureadmin/utils";
import { usePublicHooks } from "../hooks";
import { ADMIN_PERMS } from "../../permissions";


const dialogService = useDialog();

defineOptions({
  name: "SystemUserGroup"
});

const formRef = ref();
const userGroupFormRef = ref();

const { switchStyle } = usePublicHooks();

const {
  applied,
  form,
  loading,
  dataList,
  pagination,
  switchLoadMap,
  onSearch,
  resetForm,
  onBeforeStatusChange,
  handleDelete,
  tableSort,
  handleSizeChange,
  handleCurrentChange
} = useUserGroupList();

const statuses = [
  { value: String(UserGroupStatus.Enabled), label: "已启用" },
  { value: String(UserGroupStatus.Disabled), label: "已停用" }
];

function submitFilters() {
  pagination.currentPage = 1;
  return onSearch();
}

function removeFilter(key: string) {
  if (!(key in applied.value)) return;
  Object.assign(form, applied.value, { [key]: "" });
  submitFilters();
}

const columns = computed(() =>
  createColumns({
    switchLoadMap,
    switchStyle,
    onBeforeStatusChange,
    pagination
  })
);

function openUserListDialog(row) {
  dialogService.open({
    title: `【${row.name}】用户组的成员`,
    width: "60%",
    draggable: true,
    alignCenter: true,
    fullscreen: false,
    fullscreenIcon: true,
    hideFooter: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    contentRenderer: () =>
      h(UserGroupUserListDialog, {
        groupId: row.id,
        groupName: row.name
      })
  });
}

async function openDialog(title = "新增", row?: UserGroupFormData) {
  let initialUserIDs: string[] = [];
  if (title !== "新增" && row?.id) {
    const res = await userGroupAPI.getUserIdsByGroupId(String(row.id));
    initialUserIDs = res?.data ?? [];
  }

  dialogService.open({
    title: `${title}用户组`,
    props: {
      formInline: {
        id: row?.id ?? "",
        name: row?.name ?? "",
        code: row?.code ?? "",
        sort: row?.sort ?? 0,
        status: row?.status ?? 1,
        remark: row?.remark ?? ""
      },
      initialUserIDs
    },
    width: "680px",
    draggable: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    closeOnClickModal: false,
    contentRenderer: () =>
      h(UserGroupForm, {
        ref: userGroupFormRef,
        formInline: null,
        initialUserIDs: null
      }),
    beforeSure: (done, { options }) => {
      const FormRef = userGroupFormRef.value.getRef();
      const curData = options.props.formInline as UserGroupFormData;
      const selectedUserIDs =
        userGroupFormRef.value.getSelectedUserIDs() as string[];

      function chores() {
        done();
        onSearch();
      }

      return FormRef.validate(valid => {
        if (valid) {
          const payload = { ...curData, userIDs: selectedUserIDs };
          if (title === "新增") {
            return userGroupAPI.create(payload).then(() => chores());
          } else {
            return userGroupAPI.update(payload).then(() => chores());
          }
        }
      });
    }
  });
}
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar
      title="用户组管理"
      description="按组维护成员，管理用户组的启用状态和显示顺序"
      :total="pagination.total"
      :loading="loading"
      :columns="columns"
      @refresh="onSearch"
    >
      <template #title>
        <DirectoryViews
          :statuses="statuses"
          :active="applied.status || ''"
          @select="value => { form.status = value; submitFilters(); }"
        />
      </template>
      <template #summary>
        <DirectorySummary
          icon="ri:team-line"
          title="用户组总数"
          :filtered="Object.values(applied).some(Boolean)"
          :rows="dataList"
          :total="pagination.total"
          :loading="loading"
          :enabled="UserGroupStatus.Enabled"
          :other="UserGroupStatus.Disabled"
          other-label="已停用"
        />
      </template>
      <template #activeFilters>
        <AppliedFilters
          :query="applied"
          :labels="{ name: '名称', code: '编码', status: '状态' }"
          :statuses="statuses"
          @remove="removeFilter"
        />
      </template>
      <template #filters>
        <OwlSearchBar
          @submit.prevent="submitFilters"
          ref="formRef"
          :inline="true"
          :model="form"
          class="search-form"
        >
          <el-form-item prop="name">
            <el-input
              aria-label="用户组名称"
              placeholder="搜索用户组名称"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.name"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item prop="code">
            <el-input
              aria-label="用户组编码"
              placeholder="搜索用户组编码"
              :prefix-icon="useRenderIcon('ri:search-line')"
              v-model="form.code"
              clearable
              class="!w-[180px]"
            />
          </el-form-item>
          <el-form-item class="owl-view-select" prop="status">
            <el-select
              aria-label="状态"
              placeholder="全部状态"
              v-model="form.status"
              clearable
              class="!w-[138px]"
            >
              <el-option
                v-for="option in statuses"
                :key="option.value"
                :label="option.label"
                :value="option.value"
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
      <template #buttons>
        <Perms :value="ADMIN_PERMS.userGroup.create">
          <OwlButton
            intent="add"
            type="primary"
            @click="openDialog()"
          >
            新增用户组
          </OwlButton>
        </Perms>
      </template>
      <template v-slot="{ size, dynamicColumns }">
        <OwlTable
          align-whole="left"
          showOverflowTooltip
          table-layout="auto"
          :loading="loading"
          :size="size"
          height="100%"
          :data="dataList"
          v-bind="tableSort.bind(dynamicColumns)"
          :pagination="{ ...pagination, size }"
          @page-size-change="handleSizeChange"
          @page-current-change="handleCurrentChange"
        >
          <template #operation="{ row }">
            <Perms :value="ADMIN_PERMS.userGroup.getUsers">
              <OwlAction
                action="members"
                label="成员"
                @click="openUserListDialog(row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.userGroup.update">
              <OwlAction
                action="edit"
                label="修改"
                @click="openDialog('修改', row)"
              />
            </Perms>
            <Perms :value="ADMIN_PERMS.userGroup.delete">
              <el-popconfirm
                :title="`是否确认删除用户组【${row.name}】`"
                @confirm="handleDelete(row)"
              >
                <template #reference>
                  <OwlAction action="delete" label="删除" />
                </template>
              </el-popconfirm>
            </Perms>
          </template>
        </OwlTable>
      </template>
    </OwlTableBar>
  </div>
</template>

<style lang="scss" scoped>
:deep(.el-dropdown-menu__item i) {
  margin: 0;
}
</style>
