<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { useRoute } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { http } from "@bit-labs.cn/owl-ui/utils/http";

defineOptions({ name: "SystemOAuthGrant" });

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
  status: number;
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
  pageSize: 20,
  keyword: "",
  client_id: (route.query.client_id as string) || "",
  status: "" as "" | "1" | "0"
});

const fetchList = async () => {
  loading.value = true;
  try {
    const params: Record<string, any> = {
      page: query.page,
      pageSize: query.pageSize
    };
    if (query.keyword.trim()) params.keyword = query.keyword.trim();
    if (query.client_id.trim()) params.client_id = query.client_id.trim();
    if (query.status !== "") params.status = query.status;

    const res = await http.request<{
      success: boolean;
      data?: { list: OAuthGrantItem[]; total: number };
    }>("get", "/api/v1/oauth-grants", { params });
    if (res?.success && res.data) {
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
  query.status = "";
  query.page = 1;
  fetchList();
};

const handleRevoke = async (row: OAuthGrantItem) => {
  const { value } = await ElMessageBox.prompt(
    `撤销后「${row.nickname || row.username}」在应用「${row.client_name || row.client_id}」的令牌将立即失效。`,
    "撤销授权确认",
    {
      confirmButtonText: "确认撤销",
      cancelButtonText: "取消",
      inputPlaceholder: "可选：填写撤销原因（如：安全审计、权限回收）",
      type: "warning"
    }
  );
  const res = await http.request<{ success: boolean }>(
    "post",
    `/api/v1/oauth-grants/${row.id}/revoke`,
    { data: { reason: value || "" } }
  );
  if (res?.success) {
    ElMessage.success("已撤销授权并吊销关联令牌");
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
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <el-input
          v-model="query.keyword"
          placeholder="搜索用户名 / 昵称 / 应用名"
          clearable
          style="width: 240px"
          @keyup.enter="handleSearch"
        />
        <el-input
          v-model="query.client_id"
          placeholder="Client ID 过滤"
          clearable
          style="width: 220px"
          @keyup.enter="handleSearch"
        />
        <el-select
          v-model="query.status"
          placeholder="授权状态"
          clearable
          style="width: 130px"
          @change="handleSearch"
        >
          <el-option label="有效" value="1" />
          <el-option label="已撤销" value="0" />
        </el-select>
        <el-button type="primary" @click="handleSearch">查询</el-button>
        <el-button @click="handleReset">重置</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe>
        <el-table-column label="授权用户" min-width="170">
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <el-avatar :size="28" :src="row.avatar">
                {{ (row.nickname || row.username || "U").slice(0, 1).toUpperCase() }}
              </el-avatar>
              <div class="leading-tight">
                <div class="text-sm font-medium">{{ row.nickname || row.username || `#${row.user_id}` }}</div>
                <div class="text-xs text-gray-400">@{{ row.username || row.user_id }}</div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="授权应用" min-width="200">
          <template #default="{ row }">
            <div class="leading-tight">
              <div class="text-sm font-medium">{{ row.client_name || "未知应用" }}</div>
              <code class="text-xs text-gray-400">{{ row.client_id }}</code>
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
            <el-tag :type="row.status === 1 ? 'success' : 'info'">
              {{ row.status === 1 ? "有效" : "已撤销" }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="来源 IP / 时间" min-width="190">
          <template #default="{ row }">
            <div class="text-xs leading-relaxed text-gray-600">
              <div>IP：{{ row.ip || "-" }}</div>
              <div>最近授权：{{ formatTime(row.last_authorized_at) }}</div>
              <div v-if="row.last_used_at">最近使用：{{ formatTime(row.last_used_at) }}</div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="撤销说明" min-width="170">
          <template #default="{ row }">
            <div v-if="row.status === 0" class="text-xs text-gray-500">
              <div>{{ row.revoke_reason || "已撤销" }}</div>
              <div class="text-gray-400">{{ formatTime(row.revoked_at) }}</div>
            </div>
            <span v-else class="text-xs text-gray-400">-</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="110" fixed="right" align="center">
          <template #default="{ row }">
            <el-button
              v-if="row.status === 1"
              link
              type="danger"
              @click="handleRevoke(row)"
            >
              撤销授权
            </el-button>
            <span v-else class="text-xs text-gray-400">已失效</span>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="query.page"
          v-model:page-size="query.pageSize"
          layout="total, prev, pager, next"
          :total="total"
          @current-change="fetchList"
        />
      </div>
    </el-card>
  </div>
</template>
