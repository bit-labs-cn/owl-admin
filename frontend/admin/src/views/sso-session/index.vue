<script setup lang="ts">
import { onMounted, ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { http } from "@bit-labs.cn/owl-ui/utils/http";

defineOptions({ name: "SystemSSOSession" });

interface SSOSessionItem {
  session_id: string;
  user_id: number;
  username: string;
  nickname: string;
  avatar?: string;
  ip?: string;
  user_agent?: string;
  created_at: string;
  expires_at: string;
}

const loading = ref(false);
const revokingAll = ref(false);
const list = ref<SSOSessionItem[]>([]);

const fetchList = async () => {
  loading.value = true;
  try {
    const res = await http.request<{
      success: boolean;
      data?: SSOSessionItem[];
    }>("get", "/api/v1/sso-sessions");
    if (res?.success) {
      list.value = res.data ?? [];
    }
  } finally {
    loading.value = false;
  }
};

const handleForceLogout = async (row: SSOSessionItem) => {
  await ElMessageBox.confirm(
    `确认强制下线用户「${row.nickname || row.username}」的当前 SSO 会话吗？`,
    "强制下线确认",
    { type: "warning" }
  );
  const res = await http.request<{ success: boolean }>(
    "delete",
    `/api/v1/sso-sessions/${encodeURIComponent(row.session_id)}`
  );
  if (res?.success) {
    ElMessage.success("会话已强制下线");
    await fetchList();
  }
};

const handleForceLogoutAll = async () => {
  if (list.value.length === 0) return;
  await ElMessageBox.confirm(
    `确认一键下线当前全部 ${list.value.length} 个活跃 SSO 会话吗？所有已登录用户需重新认证。`,
    "一键全部下线确认",
    { type: "warning" }
  );
  revokingAll.value = true;
  try {
    const res = await http.request<{
      success: boolean;
      data?: { revoked: number };
    }>("post", "/api/v1/sso-sessions/revoke-all", { data: { keep_current: false } });
    if (res?.success) {
      ElMessage.success(`已下线 ${res.data?.revoked ?? 0} 个 SSO 会话`);
      await fetchList();
    }
  } finally {
    revokingAll.value = false;
  }
};

const maskSid = (sid: string) =>
  sid.length > 16 ? `${sid.slice(0, 8)}...${sid.slice(-6)}` : sid;

const formatTime = (val?: string) => {
  if (!val) return "-";
  const d = new Date(val);
  return Number.isNaN(d.getTime()) ? val : d.toLocaleString();
};

onMounted(fetchList);
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex items-center justify-between">
        <div class="text-sm text-gray-500">
          当前统一身份认证中心活跃全局 SSO 会话（共 {{ list.length }} 个）
        </div>
        <div class="flex items-center gap-2">
          <el-button
            type="danger"
            plain
            :loading="revokingAll"
            :disabled="list.length === 0"
            @click="handleForceLogoutAll"
          >
            一键全部下线
          </el-button>
          <el-button type="primary" @click="fetchList">刷新</el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="list" border stripe>
        <el-table-column label="登录用户" min-width="170">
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

        <el-table-column label="会话 ID" width="180">
          <template #default="{ row }">
            <code class="text-xs">{{ maskSid(row.session_id) }}</code>
          </template>
        </el-table-column>

        <el-table-column prop="ip" label="登录 IP" width="140">
          <template #default="{ row }">
            <span class="text-xs">{{ row.ip || "-" }}</span>
          </template>
        </el-table-column>

        <el-table-column prop="user_agent" label="设备 / User-Agent" min-width="240" show-overflow-tooltip>
          <template #default="{ row }">
            <span class="text-xs text-gray-600">{{ row.user_agent || "-" }}</span>
          </template>
        </el-table-column>

        <el-table-column label="创建时间" width="170">
          <template #default="{ row }">
            <span class="text-xs">{{ formatTime(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="过期时间" width="170">
          <template #default="{ row }">
            <span class="text-xs">{{ formatTime(row.expires_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="110" fixed="right" align="center">
          <template #default="{ row }">
            <el-button link type="danger" @click="handleForceLogout(row)">
              强制下线
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
