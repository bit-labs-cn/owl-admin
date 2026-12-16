<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { ElMessage } from "element-plus";
import { hasPerms } from "@bit-labs.cn/owl-ui/utils/auth";
import { userManageAPI } from "@bit-labs.cn/owl-admin-ui/api/user";
import {
  tenantAPI,
  type TenantMemberItem
} from "@bit-labs.cn/owl-admin-ui/api/tenant";
import { ADMIN_PERMS } from "../../permissions";

interface UserOption {
  id: string;
  username: string;
  nickname?: string;
}

const props = defineProps<{
  tenantId: string;
  tenantName?: string;
}>();

const emit = defineEmits<{
  (e: "changed"): void;
}>();

const loading = ref(false);
const submitting = ref(false);
const userLoading = ref(false);
const rowLoadingMap = ref<Record<string, boolean>>({});
const dataList = ref<TenantMemberItem[]>([]);
const userOptions = ref<UserOption[]>([]);

const addForm = reactive({
  userId: "",
  isAdmin: false
});

const pagination = reactive<PaginationProps>({
  total: 0,
  pageSize: 10,
  currentPage: 1,
  background: true
});

const canUpsert = hasPerms(ADMIN_PERMS.tenant.upsertMember);
const canRemove = hasPerms(ADMIN_PERMS.tenant.removeMember);

async function fetchMembers() {
  if (!props.tenantId) return;
  loading.value = true;
  try {
    const res = await tenantAPI.getTenantMembers(props.tenantId, {
      page: pagination.currentPage,
      pageSize: pagination.pageSize
    });
    dataList.value = res?.data?.list ?? [];
    pagination.total = res?.total ?? 0;
    pagination.pageSize = res?.pageSize ?? pagination.pageSize;
    pagination.currentPage = res?.currentPage ?? pagination.currentPage;
  } finally {
    loading.value = false;
  }
}

async function searchUsers(query = "") {
  userLoading.value = true;
  try {
    const res = await userManageAPI.getUserList({
      page: 1,
      pageSize: 20,
      ...(query.trim() ? { username: query.trim() } : {})
    });
    const list = res?.data?.list ?? [];
    userOptions.value = list
      .filter((u: any) => !u.isSuperAdmin)
      .map((u: any) => ({
        id: String(u.id),
        username: u.username,
        nickname: u.nickname
      }));
  } finally {
    userLoading.value = false;
  }
}

async function handleAddMember() {
  if (!addForm.userId) {
    ElMessage.warning("请先选择要加入租户的用户");
    return;
  }
  submitting.value = true;
  try {
    await tenantAPI.upsertTenantMember(props.tenantId, {
      userId: addForm.userId,
      isAdmin: addForm.isAdmin,
      status: 1
    });
    addForm.userId = "";
    addForm.isAdmin = false;
    pagination.currentPage = 1;
    await fetchMembers();
    emit("changed");
  } finally {
    submitting.value = false;
  }
}

async function handleUpdateMember(
  row: TenantMemberItem,
  patch: Partial<Pick<TenantMemberItem, "isAdmin" | "status">>
) {
  rowLoadingMap.value[row.userId] = true;
  const nextIsAdmin = patch.isAdmin ?? row.isAdmin;
  const nextStatus = patch.status ?? row.status;
  try {
    await tenantAPI.upsertTenantMember(props.tenantId, {
      userId: row.userId,
      isAdmin: nextIsAdmin,
      status: nextStatus
    });
    if (nextIsAdmin && nextStatus === 1) {
      dataList.value.forEach(item => {
        item.isAdmin = item.userId === row.userId;
      });
      row.status = 1;
    } else {
      row.isAdmin = nextIsAdmin;
      row.status = nextStatus;
    }
    await fetchMembers();
    emit("changed");
  } finally {
    rowLoadingMap.value[row.userId] = false;
  }
}

async function handleRemoveMember(row: TenantMemberItem) {
  rowLoadingMap.value[row.userId] = true;
  try {
    await tenantAPI.removeTenantMember(props.tenantId, row.userId);
    if (dataList.value.length === 1 && pagination.currentPage > 1) {
      pagination.currentPage -= 1;
    }
    await fetchMembers();
    emit("changed");
  } finally {
    rowLoadingMap.value[row.userId] = false;
  }
}

function handleSizeChange(pageSize: number) {
  pagination.pageSize = pageSize;
  pagination.currentPage = 1;
  fetchMembers();
}

function handleCurrentChange(page: number) {
  pagination.currentPage = page;
  fetchMembers();
}

onMounted(() => {
  fetchMembers();
  if (canUpsert) {
    searchUsers("");
  }
});
</script>

<template>
  <div class="tenant-member-dialog">
    <div
      v-if="canUpsert"
      class="flex flex-wrap items-center gap-3 mb-4 pb-3 border-b border-[var(--el-border-color-lighter)]"
    >
      <el-select
        v-model="addForm.userId"
        filterable
        remote
        clearable
        reserve-keyword
        :remote-method="searchUsers"
        :loading="userLoading"
        placeholder="输入用户名搜索并添加成员"
        class="!w-[280px]"
      >
        <el-option
          v-for="user in userOptions"
          :key="user.id"
          :label="
            user.nickname
              ? `${user.username}（${user.nickname}）`
              : user.username
          "
          :value="user.id"
        />
      </el-select>
      <el-checkbox v-model="addForm.isAdmin">设为租户管理员</el-checkbox>
      <el-button
        type="primary"
        :loading="submitting"
        @click="handleAddMember"
      >
        添加成员
      </el-button>
    </div>

    <div class="table-wrap">
      <el-table :data="dataList" v-loading="loading" border>
        <el-table-column label="用户ID" prop="userId" width="180" />
        <el-table-column label="账号" prop="username" min-width="110" />
        <el-table-column label="昵称" prop="nickname" min-width="120">
          <template #default="{ row }">
            {{ row.nickname || "-" }}
          </template>
        </el-table-column>
        <el-table-column label="手机号码" prop="phone" min-width="120">
          <template #default="{ row }">
            {{ row.phone || "-" }}
          </template>
        </el-table-column>
        <el-table-column label="租户管理员" width="110" align="center">
          <template #default="{ row }">
            <el-switch
              :model-value="row.isAdmin"
              :loading="rowLoadingMap[row.userId]"
              :disabled="!canUpsert || (row.status !== 1 && !row.isAdmin)"
              inline-prompt
              active-text="是"
              inactive-text="否"
              @change="
                val => handleUpdateMember(row, { isAdmin: Boolean(val) })
              "
            />
          </template>
        </el-table-column>
        <el-table-column label="成员状态" width="110" align="center">
          <template #default="{ row }">
            <el-switch
              :model-value="row.status"
              :active-value="1"
              :inactive-value="2"
              :loading="rowLoadingMap[row.userId]"
              :disabled="!canUpsert"
              inline-prompt
              active-text="启用"
              inactive-text="停用"
              @change="val => handleUpdateMember(row, { status: Number(val) })"
            />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90" align="center" fixed="right">
          <template #default="{ row }">
            <el-popconfirm
              v-if="canRemove"
              :title="`确认将用户 ${row.username} 从租户移除吗？`"
              @confirm="handleRemoveMember(row)"
            >
              <template #reference>
                <el-button
                  link
                  type="danger"
                  size="small"
                  :loading="rowLoadingMap[row.userId]"
                >
                  移除
                </el-button>
              </template>
            </el-popconfirm>
            <span v-else class="text-gray-400">-</span>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div class="flex justify-end mt-3 flex-shrink-0">
      <el-pagination
        background
        layout="total, prev, pager, next, sizes"
        :total="pagination.total"
        :current-page="pagination.currentPage"
        :page-size="pagination.pageSize"
        @size-change="handleSizeChange"
        @current-change="handleCurrentChange"
      />
    </div>
  </div>
</template>

<style scoped>
.tenant-member-dialog {
  padding: 8px 4px;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.table-wrap {
  max-height: min(55vh, 440px);
  overflow: auto;
}
</style>
