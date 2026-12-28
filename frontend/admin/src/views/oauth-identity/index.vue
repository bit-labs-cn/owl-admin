<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { notify } from "@bit-labs.cn/owl-ui/ui";
import { http, userAPI, type OAuthProvider } from "@bit-labs.cn/owl-ui/core";

import { confirmIdentityAction } from "../identityDialog";

defineOptions({ name: "SystemOAuthIdentity" });

interface BoundIdentity {
  id: number;
  provider: string;
  provider_user_id: string;
  email?: string;
  nickname?: string;
}

interface MyAuthorizationItem {
  id: number;
  client_id: string;
  client_name: string;
  client_logo?: string;
  scope: string;
  last_authorized_at: string;
  last_used_at?: string;
}

const loading = ref(false);
const providers = ref<OAuthProvider[]>([]);
const identities = ref<BoundIdentity[]>([]);
const authorizations = ref<MyAuthorizationItem[]>([]);
const bindState = ref("");
let popup: Window | null = null;

const boundMap = computed(() => {
  const m = new Map<string, BoundIdentity>();
  for (const item of identities.value) {
    m.set(item.provider, item);
  }
  return m;
});

const loadData = async () => {
  loading.value = true;
  try {
    const [provRes, idRes, authRes] = await Promise.all([
      userAPI.getOAuthProviders(),
      http.request<{ success: boolean; data?: BoundIdentity[] }>(
        "get",
        "/api/v1/users/me/identities"
      ),
      http.request<{ success: boolean; data?: MyAuthorizationItem[] }>(
        "get",
        "/api/v1/users/me/authorizations"
      )
    ]);
    providers.value = (provRes?.data ?? []).filter(p => p.provider !== "owl");
    identities.value = idRes?.data ?? [];
    authorizations.value = authRes?.data ?? [];
  } finally {
    loading.value = false;
  }
};

const handleRevokeAuth = async (item: MyAuthorizationItem) => {
  if (
    (await confirmIdentityAction(
      "撤销应用授权",
      `「${item.client_name || "未知应用"}」将无法继续访问你的账号信息。再次使用时需要重新授权。`,
      "撤销授权"
    )) === null
  )
    return;
  const res = await http.request<{ success: boolean }>(
    "delete",
    `/api/v1/users/me/authorizations/${item.id}`
  );
  if (res?.success) {
    notify.success("已撤销授权");
    await loadData();
  }
};

const formatTime = (val?: string) => {
  if (!val) return "-";
  const d = new Date(val);
  return Number.isNaN(d.getTime()) ? val : d.toLocaleString();
};

const handleMessage = async (event: MessageEvent) => {
  if (event.origin !== window.location.origin) return;
  const data = event.data as { source?: string; state?: string } | undefined;
  if (!data || data.source !== "owl-oauth") return;
  if (!bindState.value || data.state !== bindState.value) return;
  bindState.value = "";
  popup?.close();
  popup = null;
  notify.success("第三方账号绑定成功");
  await loadData();
};

const handleBind = (provider: string) => {
  const state =
    "bind:" + Math.random().toString(36).slice(2) + Date.now().toString(36);
  bindState.value = state;
  const url = `/oauth2/${encodeURIComponent(provider)}/login?state=${encodeURIComponent(state)}`;
  const left = window.screenX + Math.max(0, (window.outerWidth - 520) / 2);
  const top = window.screenY + Math.max(0, (window.outerHeight - 640) / 2);
  popup?.close();
  popup = window.open(
    url,
    "owl-oauth-bind",
    `width=520,height=640,left=${left},top=${top},resizable=yes,scrollbars=yes`
  );
  if (!popup) {
    bindState.value = "";
    notify.warning("浏览器拦截了弹出窗口，请允许弹窗后重试");
  }
};

const handleUnbind = async (provider: string, name: string) => {
  if (
    (await confirmIdentityAction(
      "解除账号绑定",
      `解绑后不能再通过「${name}」登录，请确认已设置其他登录方式。`,
      "解除绑定"
    )) === null
  )
    return;
  const res = await http.request<{ success: boolean }>(
    "delete",
    `/api/v1/users/me/identities/${encodeURIComponent(provider)}`
  );
  if (res?.success) {
    notify.success("已解绑");
    await loadData();
  }
};

onMounted(() => {
  window.addEventListener("message", handleMessage);
  loadData();
});

onBeforeUnmount(() => {
  window.removeEventListener("message", handleMessage);
  popup?.close();
});
</script>

<template>
  <div class="main">
    <header class="owl-page-heading">
      <div class="owl-page-intro">
        <h2>第三方账号</h2>
      </div>
    </header>
    <div class="owl-card-grid">
      <el-card v-loading="loading" shadow="never">
        <template #header>
          <div class="flex flex-wrap gap-2 items-center justify-between">
            <span class="font-medium">登录方式</span>
            <span class="text-xs text-[var(--el-text-color-secondary)]"
              >绑定后可用该账号登录平台</span
            >
          </div>
        </template>

        <div
          v-if="providers.length === 0"
          class="py-8 text-center text-sm text-[var(--el-text-color-secondary)]"
        >
          暂未启用第三方登录
        </div>

        <div v-else class="divide-y">
          <div
            v-for="item in providers"
            :key="item.provider"
            class="flex items-center justify-between py-4"
          >
            <div>
              <div class="text-sm font-medium">{{ item.name }}</div>
              <div
                v-if="boundMap.get(item.provider)"
                class="mt-1 text-xs text-[var(--el-text-color-secondary)]"
              >
                已绑定：{{ boundMap.get(item.provider)?.nickname || item.name }}
                <span v-if="boundMap.get(item.provider)?.email">
                  ({{ boundMap.get(item.provider)?.email }})
                </span>
              </div>
              <div
                v-else
                class="mt-1 text-xs text-[var(--el-text-color-secondary)]"
              >
                未绑定
              </div>
            </div>
            <div>
              <OwlButton
                intent="unlink"
                v-if="boundMap.get(item.provider)"
                type="danger"
                plain
                size="small"
                @click="handleUnbind(item.provider, item.name)"
              >
                解绑
              </OwlButton>
              <OwlButton
                intent="link"
                v-else
                type="primary"
                plain
                size="small"
                @click="handleBind(item.provider)"
              >
                立即绑定
              </OwlButton>
            </div>
          </div>
        </div>
      </el-card>

      <el-card v-loading="loading" shadow="never">
        <template #header>
          <div class="flex flex-wrap gap-2 items-center justify-between">
            <span class="font-medium">我授权的第三方应用</span>
            <span class="text-xs text-[var(--el-text-color-secondary)]"
              >撤销后，对应应用持有的访问令牌与刷新令牌将立即失效</span
            >
          </div>
        </template>

        <div
          v-if="authorizations.length === 0"
          class="py-8 text-center text-sm text-[var(--el-text-color-secondary)]"
        >
          暂无已授权的第三方应用
        </div>

        <div v-else class="divide-y">
          <div
            v-for="auth in authorizations"
            :key="auth.id"
            class="flex items-center justify-between py-4"
          >
            <div>
              <div class="text-sm font-medium">
                {{ auth.client_name || auth.client_id }}
              </div>
              <div
                class="mt-1 flex flex-wrap items-center gap-1 text-xs text-[var(--el-text-color-secondary)]"
              >
                <span>授权范围：</span>
                <el-tag
                  v-for="sc in (auth.scope || '').split(/\s+/).filter(Boolean)"
                  :key="sc"
                  size="small"
                  effect="plain"
                >
                  {{ sc }}
                </el-tag>
              </div>
              <div class="mt-1 text-xs text-[var(--el-text-color-secondary)]">
                最近授权：{{ formatTime(auth.last_authorized_at) }}
                <span v-if="auth.last_used_at">
                  · 最近使用：{{ formatTime(auth.last_used_at) }}</span
                >
              </div>
            </div>
            <OwlButton
              intent="revoke"
              type="danger"
              plain
              size="small"
              @click="handleRevokeAuth(auth)"
            >
              撤销授权
            </OwlButton>
          </div>
        </div>
      </el-card>
    </div>
  </div>
</template>
