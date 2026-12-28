<script setup lang="ts">
import { h, onMounted, ref } from "vue";
import dayjs from "dayjs";
import { deviceDetection } from "@pureadmin/utils";
import { useDialog } from "@bit-labs.cn/owl-ui/ui";
import { userManageAPI } from "@bit-labs.cn/owl-admin-ui/api/user";
import UserIdentityRawJson from "./UserIdentityRawJson.vue";
import type { UserIdentityItem } from "./types";

const dialogService = useDialog();

const props = defineProps<{
  userId: number | string;
  username?: string;
  nickname?: string;
}>();

const loading = ref(false);
const identities = ref<UserIdentityItem[]>([]);

const providerLabelMap: Record<string, string> = {
  github: "GitHub",
  gitee: "Gitee",
  google: "Google",
  wechat: "微信",
  wecom: "企业微信",
  dingtalk: "钉钉",
  feishu: "飞书",
  qq: "QQ"
};

function formatProvider(provider: string) {
  return providerLabelMap[provider?.toLowerCase()] || provider || "—";
}

function formatTime(row: UserIdentityItem) {
  const val = row.createdAt || row.createTime || row.created_at;
  if (!val) return "—";
  const d = dayjs(val);
  return d.isValid() ? d.format("YYYY-MM-DD HH:mm:ss") : val;
}

function openRawJsonDialog(row: UserIdentityItem) {
  const providerName = formatProvider(row.provider);
  dialogService.open({
    title: `${providerName} 原始数据`,
    width: "680px",
    draggable: true,
    alignCenter: true,
    hideFooter: true,
    closeOnClickModal: true,
    fullscreen: deviceDetection(),
    fullscreenIcon: true,
    contentRenderer: () =>
      h(UserIdentityRawJson, {
        provider: providerName,
        nickname: row.nickname,
        rawJson: row.raw_json
      })
  });
}

async function loadIdentities() {
  loading.value = true;
  try {
    const res = await userManageAPI.getUserIdentities(props.userId);
    identities.value = Array.isArray(res?.data) ? res.data : [];
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  loadIdentities();
});
</script>

<template>
  <div v-loading="loading" class="min-h-[220px]">
    <div class="mb-3 text-sm text-[var(--el-text-color-secondary)]">
      <span>账号：</span>
      <span class="font-medium text-[var(--el-text-color-primary)]">
        {{ username || "—" }}
      </span>
      <span v-if="nickname" class="ml-3">
        昵称：
        <span class="font-medium text-[var(--el-text-color-primary)]">
          {{ nickname }}
        </span>
      </span>
    </div>

    <el-table
      :data="identities"
      border
      stripe
      empty-text="该用户暂未绑定第三方账号"
    >
      <el-table-column label="平台" prop="provider" width="100" align="center">
        <template #default="{ row }">
          <el-tag effect="plain">{{ formatProvider(row.provider) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="第三方昵称" min-width="130">
        <template #default="{ row }">
          <div class="flex items-center gap-2">
            <el-avatar v-if="row.avatar" :src="row.avatar" :size="24" />
            <span>{{ row.nickname || "—" }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column
        label="第三方 ID"
        prop="provider_user_id"
        min-width="120"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ row.provider_user_id || "—" }}
        </template>
      </el-table-column>
      <el-table-column
        label="邮箱"
        prop="email"
        min-width="150"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          {{ row.email || "—" }}
        </template>
      </el-table-column>
      <el-table-column label="绑定时间" width="170" align="center">
        <template #default="{ row }">
          {{ formatTime(row) }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="100" align="center" fixed="right">
        <template #default="{ row }">
          <OwlButton intent="data" link type="primary" @click="openRawJsonDialog(row)">
            原始数据
          </OwlButton>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>
