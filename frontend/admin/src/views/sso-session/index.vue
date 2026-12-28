<script setup lang="ts">
import { onMounted, ref } from "vue";
import { notify } from "@bit-labs.cn/owl-ui/ui";
import { http } from "@bit-labs.cn/owl-ui/core";

import { confirmIdentityAction } from "../identityDialog";
import { ADMIN_PERMS } from "../../permissions";

const perms = ADMIN_PERMS.identity;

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
  if (
    (await confirmIdentityAction(
      "强制下线此设备",
      `将结束「${row.nickname || row.username || "未知用户"}」于 ${formatTime(row.created_at)} 从 ${row.ip || "未知地址"} 登录的会话。其他设备不受影响。`,
      "强制下线"
    )) === null
  )
    return;
  const res = await http.request<{ success: boolean }>(
    "delete",
    `/api/v1/sso-sessions/${encodeURIComponent(row.session_id)}`
  );
  if (res?.success) {
    notify.success("会话已强制下线");
    await fetchList();
  }
};

const handleForceLogoutAll = async () => {
  if (list.value.length === 0) return;
  if (
    (await confirmIdentityAction(
      "下线当前租户的全部会话",
      `当前列表有 ${list.value.length} 个活跃会话。此操作将结束权限范围内的所有会话，包括你自己的会话，用户需要重新认证。`,
      "全部下线"
    )) === null
  )
    return;
  revokingAll.value = true;
  try {
    const res = await http.request<{
      success: boolean;
      data?: { revoked: number };
    }>("post", "/api/v1/sso-sessions/revoke-all", {
      data: { keep_current: false }
    });
    if (res?.success) {
      notify.success(`已下线 ${res.data?.revoked ?? 0} 个 SSO 会话`);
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
  <div class="owl-list-page">
    <OwlTableBar title="在线会话" :loading="loading" :total="list.length" @refresh="fetchList">
      <template #buttons
        ><Perms :value="perms.logoutAll"
          ><OwlButton
            intent="logout"
            type="danger"
            plain
            :loading="revokingAll"
            :disabled="list.length === 0"
            @click="handleForceLogoutAll"
          >
            全部下线
          </OwlButton></Perms
        ></template
      >
      <template #default="{ size }">
        <el-table v-loading="loading" :data="list" :size="size" height="100%">
          <el-table-column label="登录用户" min-width="170">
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

          <el-table-column
            prop="user_agent"
            label="设备 / User-Agent"
            min-width="240"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <span class="text-xs text-gray-600">{{
                row.user_agent || "-"
              }}</span>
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

          <el-table-column
            label="操作"
            width="126"
            fixed="right"
            align="center"
          >
            <template #default="{ row }">
              <Perms :value="perms.logout"
                ><OwlButton
                  intent="logout"
                  link
                  type="danger"
                  @click="handleForceLogout(row)"
                >
                  强制下线
                </OwlButton></Perms
              >
            </template>
          </el-table-column>
        </el-table>
      </template></OwlTableBar
    >
  </div>
</template>
