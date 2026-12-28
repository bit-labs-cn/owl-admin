<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useRoute } from "vue-router";
import {
  useRenderIcon,
  DEFAULT_PAGE_SIZE,
  notify
} from "@bit-labs.cn/owl-ui/ui";
import { http } from "@bit-labs.cn/owl-ui/core";

import { confirmIdentityAction } from "../identityDialog";
import { ADMIN_PERMS } from "../../permissions";

const perms = ADMIN_PERMS.identity;

defineOptions({ name: "SystemOAuthGrant" });

enum GrantStatus {
  Revoked = 0,
  Active = 1
}

interface OAuthGrantItem {
  id: number;
  user_id: number;
  username: string;
  nickname: string;
  avatar?: string;
  client_id: string;
  client_name: string;
  client_logo?: string;
  scope: string;
  grant_type: string;
  status: GrantStatus;
  ip?: string;
  user_agent?: string;
  last_authorized_at: string;
  last_used_at?: string;
  revoked_at?: string;
  revoke_reason?: string;
}

const route = useRoute();
const loading = ref(false);
const list = ref<OAuthGrantItem[]>([]);
const total = ref(0);
const query = reactive({
  page: 1,
  pageSize: DEFAULT_PAGE_SIZE,
  keyword: "",
  client_id: (route.query.client_id as string) || "",
  status: undefined as GrantStatus | undefined
});

const clearing = ref(false);
const filters = computed(() => ({
  keyword: query.keyword.trim() || undefined,
  client_id: query.client_id.trim() || undefined,
  status: query.status
}));
const applied = ref<typeof filters.value>();
const canClear = computed(
  () =>
    applied.value &&
    filters.value.keyword === applied.value.keyword &&
    filters.value.client_id === applied.value.client_id &&
    filters.value.status === applied.value.status &&
    filters.value.status !== GrantStatus.Active &&
    total.value > 0
);

const fetchList = async () => {
  loading.value = true;
  try {
    const snapshot = filters.value;
    const params = { ...snapshot, page: query.page, pageSize: query.pageSize };
    const res = await http.request<{
      success: boolean;
      data?: { list: OAuthGrantItem[]; total: number };
    }>("get", "/api/v1/oauth-grants", { params });
    if (res?.success && res.data) {
      applied.value = snapshot;
      list.value = res.data.list ?? [];
      total.value = res.data.total ?? 0;
    }
  } finally {
    loading.value = false;
  }
};

const handleSearch = () => {
  query.page = 1;
  fetchList();
};

const handleReset = () => {
  query.keyword = "";
  query.client_id = "";
  query.status = undefined;
  query.page = 1;
  fetchList();
};

const handleClear = async () => {
  if (!canClear.value || clearing.value || loading.value) return;
  const snapshot = filters.value;
  const { keyword, client_id } = snapshot;
  const params = { keyword, client_id };
  clearing.value = true;
  try {
    const preview = await http.request<{ data: { total: number } }>(
      "get",
      "/api/v1/oauth-grants",
      {
        params: { ...params, status: GrantStatus.Revoked, page: 1, pageSize: 1 }
      }
    );
    if (snapshot !== filters.value || !canClear.value) return;
    const count = preview.data.total;
    if (!count) {
      notify.info("当前范围内没有已失效的授权记录");
      return;
    }
    const scope =
      keyword || client_id
        ? "当前筛选范围（含所有页）"
        : "当前租户中你可管理的范围";
    const confirmed = await confirmIdentityAction(
      "清除失效授权记录？",
      `${scope}内共有 ${count} 条已撤销的授权记录。永久删除后无法恢复，有效授权不受影响。`,
      "永久删除"
    );
    if (confirmed === null) return;
    const result = await http.request<{ data: { deleted: number } }>(
      "delete",
      "/api/v1/oauth-grants/revoked",
      { params },
      { silentMessage: true }
    );
    notify.success("已清除 " + result.data.deleted + " 条失效授权记录");
    query.page = 1;
    await fetchList();
  } finally {
    clearing.value = false;
  }
};

const handleRevoke = async (row: OAuthGrantItem) => {
  const value = await confirmIdentityAction(
    "撤销用户授权",
    `「${row.nickname || row.username || "未知用户"}」在「${row.client_name || "未知应用"}」的授权将失效。再次使用该应用时需要重新授权。`,
    "撤销授权",
    true
  );
  if (value === null) return;
  const res = await http.request<{ success: boolean }>(
    "post",
    `/api/v1/oauth-grants/${row.id}/revoke`,
    { data: { reason: value || "" } }
  );
  if (res?.success) {
    notify.success("已撤销授权并吊销关联令牌");
    await fetchList();
  }
};

const formatTime = (val?: string) => {
  if (!val) return "-";
  const d = new Date(val);
  return Number.isNaN(d.getTime()) ? val : d.toLocaleString();
};

const splitScopes = (scope?: string) =>
  (scope || "")
    .split(/\s+/)
    .map(s => s.trim())
    .filter(Boolean);

onMounted(fetchList);
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="授权记录" :loading="loading" :total="total" @refresh="fetchList">
      <template #filters
        ><OwlSearchBar
          class="search-form"
          :inline="true"
          @submit.prevent="handleSearch"
          ><el-input
            :prefix-icon="useRenderIcon('ri:search-line')"
            v-model="query.keyword"
            placeholder="搜索用户名 / 昵称 / 应用名"
            clearable
            style="width: 240px"
          />
          <el-input
            :prefix-icon="useRenderIcon('ri:search-line')"
            v-model="query.client_id"
            placeholder="Client ID 过滤"
            clearable
            style="width: 220px"
          />
          <el-select
            v-model="query.status"
            placeholder="授权状态"
            clearable
            style="width: 130px"
            @change="handleSearch"
          >
            <el-option label="有效" :value="GrantStatus.Active" />
            <el-option label="已撤销" :value="GrantStatus.Revoked" />
          </el-select>
          <OwlButton intent="search" type="primary" plain native-type="submit">搜索</OwlButton>
          <OwlButton intent="reset" plain @click="handleReset">重置</OwlButton></OwlSearchBar
        ></template
      >
      <template #buttons
        ><Perms :value="perms.clearRevoked">
          <OwlButton
            intent="delete"
            type="danger"
            plain
            :disabled="loading || !canClear"
            :loading="clearing"
            @click="handleClear"
          >
            清除失效记录
          </OwlButton>
        </Perms></template
      >
      <template #default="{ size }">
        <el-table v-loading="loading" :data="list" :size="size" height="100%">
          <el-table-column label="授权用户" min-width="170">
            <template #default="{ row }">
              <div class="flex items-center gap-2">
                <el-avatar :size="28" :src="row.avatar">
                  {{
                    (row.nickname || row.username || "U")
                      .slice(0, 1)
                      .toUpperCase()
                  }}
                </el-avatar>
                <div class="leading-tight">
                  <div class="text-sm font-medium">
                    {{ row.nickname || row.username || "未知用户" }}
                  </div>
                  <div
                    v-if="row.username"
                    class="text-xs text-[var(--el-text-color-secondary)]"
                  >
                    @{{ row.username }}
                  </div>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="授权应用" min-width="200">
            <template #default="{ row }">
              <div class="leading-tight">
                <div class="text-sm font-medium">
                  {{ row.client_name || "未知应用" }}
                </div>
                <code class="text-xs text-[var(--el-text-color-secondary)]">{{
                  row.client_id
                }}</code>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="授权范围 (Scope)" min-width="220">
            <template #default="{ row }">
              <div class="flex flex-wrap gap-1">
                <el-tag
                  v-for="sc in splitScopes(row.scope)"
                  :key="sc"
                  size="small"
                  effect="plain"
                >
                  {{ sc }}
                </el-tag>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="状态" width="95" align="center">
            <template #default="{ row }">
              <el-tag
                :type="row.status === GrantStatus.Active ? 'success' : 'info'"
              >
                {{ row.status === GrantStatus.Active ? "有效" : "已撤销" }}
              </el-tag>
            </template>
          </el-table-column>

          <el-table-column label="来源 IP / 时间" min-width="190">
            <template #default="{ row }">
              <div class="text-xs leading-relaxed text-gray-600">
                <div>IP：{{ row.ip || "-" }}</div>
                <div>最近授权：{{ formatTime(row.last_authorized_at) }}</div>
                <div v-if="row.last_used_at">
                  最近使用：{{ formatTime(row.last_used_at) }}
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="撤销说明" min-width="170">
            <template #default="{ row }">
              <div
                v-if="row.status === GrantStatus.Revoked"
                class="text-xs text-[var(--el-text-color-secondary)]"
              >
                <div>{{ row.revoke_reason || "已撤销" }}</div>
                <div class="text-[var(--el-text-color-secondary)]">
                  {{ formatTime(row.revoked_at) }}
                </div>
              </div>
              <span v-else class="text-xs text-[var(--el-text-color-secondary)]"
                >-</span
              >
            </template>
          </el-table-column>

          <el-table-column
            label="操作"
            width="126"
            fixed="right"
            align="center"
          >
            <template #default="{ row }">
              <Perms
                v-if="row.status === GrantStatus.Active"
                :value="perms.revoke"
              >
                <OwlButton
                  intent="revoke"
                  link
                  type="danger"
                  @click="handleRevoke(row)"
                  >撤销授权</OwlButton
                >
              </Perms>
              <span v-else class="text-xs text-[var(--el-text-color-secondary)]"
                >已失效</span
              >
            </template>
          </el-table-column>
        </el-table>

        <div class="owl-pagination">
          <el-pagination
            v-model:current-page="query.page"
            v-model:page-size="query.pageSize"
            layout="total, prev, pager, next"
            :total="total"
            @current-change="fetchList"
          />
        </div> </template
    ></OwlTableBar>
  </div>
</template>
