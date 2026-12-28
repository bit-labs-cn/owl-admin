<script setup lang="ts">
import { computed, h, onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { resolveComponent } from "vue";
const OwlButton = resolveComponent("OwlButton");
import {
  useRenderIcon,
  DEFAULT_PAGE_SIZE,
  notify,
  useDialog
} from "@bit-labs.cn/owl-ui/ui";
import { http, hasPerms } from "@bit-labs.cn/owl-ui/core";

import ClientForm from "./ClientForm.vue";
import { clientDraft, type OAuthClientItem } from "./client";
import { confirmIdentityAction } from "../identityDialog";
import { ADMIN_PERMS } from "../../permissions";

const dialogService = useDialog();

const perms = ADMIN_PERMS.identity;

defineOptions({ name: "SystemOAuthClient" });

const loading = ref(false);
const list = ref<OAuthClientItem[]>([]);
const total = ref(0);
const query = reactive({ page: 1, pageSize: DEFAULT_PAGE_SIZE, keyword: "" });

const router = useRouter();
const secretDialogVisible = ref(false);
const secretPayload = reactive({ name: "", client_id: "", client_secret: "" });
const detailDrawerVisible = ref(false);
const detailClient = ref<OAuthClientItem | null>(null);

const oidcEndpoints = computed(() => {
  const origin = window.location.origin;
  return [
    {
      label: "OIDC Discovery",
      url: `${origin}/.well-known/openid-configuration`
    },
    { label: "JWKS Endpoint", url: `${origin}/.well-known/jwks.json` },
    { label: "Authorize Endpoint", url: `${origin}/api/v1/oauth/authorize` },
    { label: "Token Endpoint", url: `${origin}/api/v1/oauth/token` },
    { label: "UserInfo Endpoint", url: `${origin}/api/v1/oauth/userinfo` },
    {
      label: "Introspection Endpoint",
      url: `${origin}/api/v1/oauth/introspect`
    },
    { label: "Revocation Endpoint", url: `${origin}/api/v1/oauth/revoke` },
    {
      label: "End Session Endpoint (SLO)",
      url: `${origin}/api/v1/oauth/logout`
    }
  ];
});

const openDetail = (row: OAuthClientItem) => {
  detailClient.value = row;
  detailDrawerVisible.value = true;
};

const goClientGrants = (clientId: string) => {
  detailDrawerVisible.value = false;
  router.push({
    path: "/system/oauth-grant/index",
    query: { client_id: clientId }
  });
};

const handleRevokeAll = async (row: OAuthClientItem) => {
  if (
    (await confirmIdentityAction(
      "撤销全部授权",
      `「${row.name}」当前有 ${row.active_grant_count ?? 0} 条有效授权。撤销后，相关用户需要重新授权。`,
      "全部撤销"
    )) === null
  )
    return;
  const res = await http.request<{
    success: boolean;
    data?: { revoked: number };
  }>("post", `/api/v1/oauth-clients/${row.id}/revoke-all`);
  if (res?.success) {
    notify.success(`已撤销 ${res.data?.revoked ?? 0} 条有效授权`);
    await fetchList();
    if (detailClient.value?.id === row.id) {
      detailClient.value = list.value.find(item => item.id === row.id) ?? null;
    }
  }
};

const fetchList = async () => {
  loading.value = true;
  try {
    const res = await http.request<{
      success: boolean;
      data?: { list: OAuthClientItem[]; total: number };
    }>("get", "/api/v1/oauth-clients", { params: query });
    if (res?.success && res.data) {
      list.value = res.data.list ?? [];
      total.value = res.data.total ?? 0;
    }
  } finally {
    loading.value = false;
  }
};

const openEditor = (row?: OAuthClientItem) => {
  const draft = reactive(clientDraft(row));
  const initial = JSON.stringify(draft);
  const editor = ref<InstanceType<typeof ClientForm>>();
  const busy = ref(false);
  const permission = row ? perms.update : perms.create;

  const cancel = async (close: () => void) => {
    if (busy.value) return;
    if (
      JSON.stringify(draft) !== initial &&
      (await confirmIdentityAction(
        "放弃未保存的修改",
        "关闭后将丢失本次填写的内容。",
        "放弃修改"
      )) === null
    )
      return;
    close();
  };

  const submit = async (close: () => void) => {
    if (busy.value || !hasPerms(permission)) return;
    busy.value = true;
    try {
      if (!(await editor.value?.validate())) return;
      if (row && row.client_type !== draft.client_type) {
        const impact =
          draft.client_type === "public"
            ? "切换后应用需要使用 PKCE，客户端不再使用密钥。"
            : "保存不会生成新密钥。切换后请重置密钥并更新服务端配置，否则登录可能失败。";
        if (
          (await confirmIdentityAction(
            "更换客户端类型",
            impact,
            "确认更换"
          )) === null
        )
          return;
      }
      if (
        row?.status === 1 &&
        !draft.status &&
        (await confirmIdentityAction(
          "禁用应用",
          `禁用「${row.name}」会撤销已有授权。重新启用后用户需要再次授权。`,
          "禁用并保存"
        )) === null
      )
        return;
      const data = {
        ...draft,
        name: draft.name.trim(),
        redirect_uris: draft.redirect_uris.map(uri => uri.trim()),
        post_logout_redirect_uris: draft.post_logout_redirect_uris.map(uri =>
          uri.trim()
        ),
        backchannel_logout_uri: draft.backchannel_logout_uri.trim(),
        allowed_scopes: draft.allowed_scopes.join(" ").trim()
      };
      const res = await http.request<{
        success: boolean;
        data?: { client: OAuthClientItem; client_secret: string };
      }>(
        row ? "put" : "post",
        row ? `/api/v1/oauth-clients/${row.id}` : "/api/v1/oauth-clients",
        { data }
      );
      if (!res?.success) return;
      close();
      if (!row && res.data?.client_secret) {
        showCredentials(res.data.client, res.data.client_secret);
      } else {
        notify.success(row ? "应用设置已保存" : "应用已注册");
      }
      await fetchList();
    } finally {
      busy.value = false;
    }
  };

  dialogService.open({
    title: row ? "编辑 OAuth 应用" : "注册 OAuth 应用",
    class: "identity-dialog",
    width: "700px",
    appendToBody: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    beforeClose: done => void cancel(done),
    contentRenderer: () =>
      h(ClientForm, { ref: editor, draft, busy: busy.value }),
    footerRenderer: ({ options }) => {
      const close = () => {
        options.visible = false;
      };
      return h("div", [
        h(
          OwlButton,
          { intent: "cancel", disabled: busy.value, onClick: () => cancel(close) },
          () => "取消"
        ),
        hasPerms(permission) &&
          h(
            OwlButton,
            {
              type: "primary",
              intent: row ? "save" : "add",
              loading: busy.value,
              onClick: () => submit(close)
            },
            () => (row ? "保存修改" : "注册应用")
          )
      ]);
    }
  });
};

const showCredentials = (client: OAuthClientItem, secret: string) => {
  Object.assign(secretPayload, {
    name: client.name,
    client_id: client.client_id,
    client_secret: secret
  });
  secretDialogVisible.value = true;
};

const clearCredentials = () => {
  Object.assign(secretPayload, { name: "", client_id: "", client_secret: "" });
};

const handleResetSecret = async (row: OAuthClientItem) => {
  if (
    (await confirmIdentityAction(
      "重置应用密钥",
      `「${row.name}」的旧密钥将立即失效。请准备好更新服务端配置，新密钥只展示一次。`,
      "重置密钥"
    )) === null
  )
    return;
  const res = await http.request<{
    success: boolean;
    data?: { client_secret: string };
  }>("post", `/api/v1/oauth-clients/${row.id}/reset-secret`);
  if (res?.success && res.data) {
    showCredentials(row, res.data.client_secret);
  }
};

const handleDelete = async (row: OAuthClientItem) => {
  if (
    (await confirmIdentityAction(
      "删除 OAuth 应用",
      `删除「${row.name}」将停止该应用的登录接入并撤销现有授权。删除后无法恢复。`,
      "删除应用"
    )) === null
  )
    return;
  const res = await http.request<{ success: boolean }>(
    "delete",
    `/api/v1/oauth-clients/${row.id}`
  );
  if (res?.success) {
    notify.success("已删除");
    await fetchList();
  }
};

const copyText = async (text: string) => {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      const field = document.createElement("textarea");
      field.value = text;
      field.style.cssText = "position:fixed;left:-9999px;top:0";
      const active = document.activeElement as HTMLElement | null;
      (active?.closest(".el-dialog, .el-drawer") ?? document.body).append(
        field
      );
      try {
        field.select();
        if (!document.execCommand("copy")) throw new Error("copy failed");
      } finally {
        field.remove();
        active?.focus();
      }
    }
    notify.success("已复制到剪贴板");
  } catch {
    notify.warning("浏览器不允许复制，请选中内容手动复制");
  }
};

onMounted(fetchList);
</script>

<template>
  <div class="owl-list-page">
    <OwlTableBar title="OAuth 应用" :loading="loading" :total="total" @refresh="fetchList">
      <template #filters
        ><OwlSearchBar
          class="search-form"
          :inline="true"
          @submit.prevent="fetchList"
          ><el-input
            :prefix-icon="useRenderIcon('ri:search-line')"
            v-model="query.keyword"
            placeholder="搜索应用名称 / Client ID"
            clearable
            style="width: 240px"
          />
          <OwlButton intent="search" type="primary" plain native-type="submit">搜索</OwlButton
          ><OwlButton
            intent="reset"
            plain
            @click="
              query.keyword = '';
              query.page = 1;
              fetchList();
            "
            >重置</OwlButton
          ></OwlSearchBar
        ></template
      >
      <template #buttons
        ><Perms :value="perms.create"
          ><OwlButton intent="add" type="primary" @click="openEditor()"
            >注册 OAuth 应用</OwlButton
          ></Perms
        ></template
      >
      <template #default="{ size }">
        <el-table v-loading="loading" :data="list" :size="size" height="100%">
          <el-table-column prop="name" label="应用名称" min-width="150" />
          <el-table-column prop="client_id" label="Client ID" min-width="240">
            <template #default="{ row }">
              <code class="text-xs">{{ row.client_id }}</code>
            </template>
          </el-table-column>
          <el-table-column prop="client_type" label="类型" width="120">
            <template #default="{ row }">
              <el-tag
                :type="row.client_type === 'confidential' ? 'primary' : 'info'"
              >
                {{ row.client_type === "public" ? "公开应用" : "服务端应用" }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="回调地址" min-width="240">
            <template #default="{ row }">
              <div
                v-for="u in row.redirect_uris"
                :key="u"
                class="text-xs text-gray-600"
              >
                {{ u }}
              </div>
            </template>
          </el-table-column>
          <el-table-column label="跳过授权页" width="110" align="center">
            <template #default="{ row }">
              <el-tag :type="row.skip_consent ? 'success' : 'info'">
                {{ row.skip_consent ? "是" : "否" }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="已授权数" width="100" align="center">
            <template #default="{ row }">
              <span v-if="!hasPerms(perms.grants)">{{
                row.active_grant_count ?? 0
              }}</span>
              <Perms :value="perms.grants"
                ><OwlButton
                  intent="permissions"
                  link
                  type="primary"
                  @click="goClientGrants(row.client_id)"
                >
                  {{ row.active_grant_count ?? 0 }}
                </OwlButton></Perms
              >
            </template>
          </el-table-column>
          <el-table-column label="状态" width="90" align="center">
            <template #default="{ row }">
              <el-tag :type="row.status === 1 ? 'success' : 'danger'">
                {{ row.status === 1 ? "启用" : "禁用" }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="344" fixed="right">
            <template #default="{ row }">
              <OwlAction action="view" label="详情" @click="openDetail(row)" />
              <Perms :value="perms.update"
                ><OwlAction action="edit" label="编辑" @click="openEditor(row)"
              /></Perms>
              <Perms :value="perms.reset"
                ><OwlButton
                  intent="resetSecret"
                  v-if="row.client_type === 'confidential'"
                  link
                  type="warning"
                  @click="handleResetSecret(row)"
                >
                  重置密钥
                </OwlButton></Perms
              >
              <Perms :value="perms.remove"
                ><OwlAction
                  action="delete"
                  label="删除"
                  @click="handleDelete(row)"
              /></Perms>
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

    <OwlDialog
      v-model="secretDialogVisible"
      class="identity-dialog"
      title="保存应用凭证"
      width="540px"
      align-center
      append-to-body
      destroy-on-close
      :show-close="false"
      :close-on-click-modal="false"
      :close-on-press-escape="false"
      @closed="clearCredentials"
    >
      <h3 class="mb-3 break-all">{{ secretPayload.name }}</h3>
      <el-alert
        type="warning"
        :closable="false"
        title="密钥仅展示一次。请保存到安全位置，关闭后只能重新生成。"
        class="mb-4"
      />
      <div class="space-y-3">
        <div>
          <div class="mb-1 text-xs text-[var(--el-text-color-secondary)]">
            客户端标识（Client ID）
          </div>
          <el-input :model-value="secretPayload.client_id" readonly>
            <template #append>
              <OwlButton intent="copy" @click="copyText(secretPayload.client_id)"
                >复制</OwlButton
              >
            </template>
          </el-input>
        </div>
        <div>
          <div class="mb-1 text-xs text-[var(--el-text-color-secondary)]">
            客户端密钥（Client Secret）
          </div>
          <el-input
            :model-value="secretPayload.client_secret"
            readonly
            type="password"
            show-password
            autocomplete="off"
          >
            <template #append>
              <OwlButton intent="copy" @click="copyText(secretPayload.client_secret)"
                >复制</OwlButton
              >
            </template>
          </el-input>
        </div>
      </div>
      <template #footer>
        <OwlButton intent="confirm" type="primary" @click="secretDialogVisible = false"
          >我已保存</OwlButton
        >
      </template>
    </OwlDialog>

    <OwlDrawer
      v-model="detailDrawerVisible"
      title="应用详情与接入指引"
      class="identity-drawer"
      size="min(560px, 100vw)"
      append-to-body
      destroy-on-close
      :close-on-click-modal="false"
      :close-on-press-escape="false"
    >
      <template v-if="detailClient">
        <el-descriptions :column="1" class="owl-detail mb-4">
          <el-descriptions-item label="应用名称">{{
            detailClient.name
          }}</el-descriptions-item>
          <el-descriptions-item label="Client ID">
            <div class="flex items-center justify-between gap-2">
              <code class="text-xs">{{ detailClient.client_id }}</code>
              <OwlAction
                action="copy"
                label="复制"
                size="small"
                @click="copyText(detailClient.client_id)"
              />
            </div>
          </el-descriptions-item>
          <el-descriptions-item label="客户端类型">{{
            detailClient.client_type === "public"
              ? "公开应用（PKCE）"
              : "服务端应用"
          }}</el-descriptions-item>
          <el-descriptions-item label="登录回调">
            <div v-for="uri in detailClient.redirect_uris" :key="uri">
              {{ uri }}
            </div>
          </el-descriptions-item>
          <el-descriptions-item
            v-if="detailClient.post_logout_redirect_uris?.length"
            label="登出回调"
          >
            <div
              v-for="uri in detailClient.post_logout_redirect_uris"
              :key="uri"
            >
              {{ uri }}
            </div>
          </el-descriptions-item>
          <el-descriptions-item
            v-if="detailClient.backchannel_logout_uri"
            label="登出通知"
          >
            {{ detailClient.backchannel_logout_uri }}
          </el-descriptions-item>
          <el-descriptions-item label="签名算法">
            {{ detailClient.id_token_signed_response_alg || "RS256" }}
          </el-descriptions-item>
          <el-descriptions-item label="授权范围">{{
            detailClient.allowed_scopes
          }}</el-descriptions-item>
          <el-descriptions-item label="授权模式">{{
            detailClient.grant_types
          }}</el-descriptions-item>
          <el-descriptions-item label="当前有效授权">
            <div class="flex items-center justify-between">
              <span>{{ detailClient.active_grant_count ?? 0 }} 个用户</span>
              <Perms :value="perms.grants"
                ><OwlButton
                  intent="permissions"
                  link
                  type="primary"
                  size="small"
                  @click="goClientGrants(detailClient.client_id)"
                >
                  查看授权记录
                </OwlButton></Perms
              >
            </div>
          </el-descriptions-item>
        </el-descriptions>

        <div class="mb-2 text-sm font-medium">标准 OAuth 2.0 / OIDC 端点</div>
        <div class="mb-5 space-y-2">
          <div v-for="ep in oidcEndpoints" :key="ep.label">
            <div class="mb-1 text-xs text-[var(--el-text-color-secondary)]">
              {{ ep.label }}
            </div>
            <el-input :model-value="ep.url" size="small" readonly>
              <template #append>
                <OwlButton intent="copy" type="success" plain @click="copyText(ep.url)">复制</OwlButton>
              </template>
            </el-input>
          </div>
        </div>
      </template>
      <template #footer>
        <div
          v-if="detailClient"
          class="flex flex-wrap items-center justify-between gap-2"
        >
          <Perms :value="perms.revokeAll">
            <OwlButton
              intent="revoke"
              type="danger"
              plain
              :disabled="!detailClient.active_grant_count"
              @click="handleRevokeAll(detailClient)"
              >撤销全部授权</OwlButton
            >
          </Perms>
          <OwlButton intent="close" type="info" plain @click="detailDrawerVisible = false">关闭</OwlButton>
        </div>
      </template>
    </OwlDrawer>
  </div>
</template>
