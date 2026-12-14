<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { http } from "@bit-labs.cn/owl-ui/utils/http";

defineOptions({ name: "SystemOAuthClient" });

interface OAuthClientItem {
  id: number;
  client_id: string;
  client_type: "confidential" | "public";
  name: string;
  logo?: string;
  redirect_uris: string[];
  post_logout_redirect_uris?: string[];
  backchannel_logout_uri?: string;
  id_token_signed_response_alg?: "RS256" | "HS256";
  allowed_scopes: string;
  grant_types: string;
  skip_consent: boolean;
  status: number;
  active_grant_count?: number;
}

const loading = ref(false);
const list = ref<OAuthClientItem[]>([]);
const total = ref(0);
const query = reactive({ page: 1, pageSize: 20, keyword: "" });

const dialogVisible = ref(false);
const isEdit = ref(false);
const editingId = ref<number>(0);
const submitting = ref(false);
const form = reactive({
  name: "",
  logo: "",
  client_type: "confidential" as "confidential" | "public",
  redirect_uris_text: "",
  post_logout_redirect_uris_text: "",
  backchannel_logout_uri: "",
  id_token_signed_response_alg: "RS256" as "RS256" | "HS256",
  allowed_scopes: "openid profile email phone offline_access",
  grant_types: "authorization_code refresh_token",
  skip_consent: false,
  status: 1
});

const router = useRouter();
const secretDialogVisible = ref(false);
const secretPayload = reactive({ client_id: "", client_secret: "" });
const detailDrawerVisible = ref(false);
const detailClient = ref<OAuthClientItem | null>(null);

const oidcEndpoints = computed(() => {
  const origin = window.location.origin;
  return [
    { label: "OIDC Discovery", url: `${origin}/.well-known/openid-configuration` },
    { label: "JWKS Endpoint", url: `${origin}/.well-known/jwks.json` },
    { label: "Authorize Endpoint", url: `${origin}/api/v1/oauth/authorize` },
    { label: "Token Endpoint", url: `${origin}/api/v1/oauth/token` },
    { label: "UserInfo Endpoint", url: `${origin}/api/v1/oauth/userinfo` },
    { label: "Introspection Endpoint", url: `${origin}/api/v1/oauth/introspect` },
    { label: "Revocation Endpoint", url: `${origin}/api/v1/oauth/revoke` },
    { label: "End Session Endpoint (SLO)", url: `${origin}/api/v1/oauth/logout` }
  ];
});

const openDetail = (row: OAuthClientItem) => {
  detailClient.value = row;
  detailDrawerVisible.value = true;
};

const goClientGrants = (clientId: string) => {
  detailDrawerVisible.value = false;
  router.push({ path: "/system/oauth-grant/index", query: { client_id: clientId } });
};

const handleRevokeAll = async (row: OAuthClientItem) => {
  await ElMessageBox.confirm(
    `确认撤销应用「${row.name}」下的全部有效用户授权吗？所有已签发令牌将立即失效。`,
    "一键撤销全部授权",
    { type: "warning" }
  );
  const res = await http.request<{
    success: boolean;
    data?: { revoked: number };
  }>("post", `/api/v1/oauth-clients/${row.id}/revoke-all`);
  if (res?.success) {
    ElMessage.success(`已撤销 ${res.data?.revoked ?? 0} 条有效授权`);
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

const openCreate = () => {
  isEdit.value = false;
  editingId.value = 0;
  Object.assign(form, {
    name: "",
    logo: "",
    client_type: "confidential",
    redirect_uris_text: "",
    post_logout_redirect_uris_text: "",
    backchannel_logout_uri: "",
    id_token_signed_response_alg: "RS256",
    allowed_scopes: "openid profile email phone offline_access",
    grant_types: "authorization_code refresh_token",
    skip_consent: false,
    status: 1
  });
  dialogVisible.value = true;
};

const openEdit = (row: OAuthClientItem) => {
  isEdit.value = true;
  editingId.value = row.id;
  Object.assign(form, {
    name: row.name,
    logo: row.logo ?? "",
    client_type: row.client_type,
    redirect_uris_text: (row.redirect_uris ?? []).join("\n"),
    post_logout_redirect_uris_text: (row.post_logout_redirect_uris ?? []).join("\n"),
    backchannel_logout_uri: row.backchannel_logout_uri ?? "",
    id_token_signed_response_alg: row.id_token_signed_response_alg || "RS256",
    allowed_scopes: row.allowed_scopes,
    grant_types: row.grant_types,
    skip_consent: row.skip_consent,
    status: row.status
  });
  dialogVisible.value = true;
};

const handleSubmit = async () => {
  const uris = form.redirect_uris_text
    .split(/\r?\n/)
    .map(s => s.trim())
    .filter(Boolean);
  const postLogoutUris = form.post_logout_redirect_uris_text
    .split(/\r?\n/)
    .map(s => s.trim())
    .filter(Boolean);
  if (!form.name.trim() || uris.length === 0) {
    ElMessage.warning("请填写应用名称并至少配置一条回调地址");
    return;
  }
  submitting.value = true;
  try {
    const payload = {
      name: form.name.trim(),
      logo: form.logo.trim(),
      client_type: form.client_type,
      redirect_uris: uris,
      post_logout_redirect_uris: postLogoutUris,
      backchannel_logout_uri: form.backchannel_logout_uri.trim(),
      id_token_signed_response_alg: form.id_token_signed_response_alg,
      allowed_scopes: form.allowed_scopes.trim(),
      grant_types: form.grant_types.trim(),
      skip_consent: form.skip_consent,
      status: form.status
    };
    if (isEdit.value) {
      const res = await http.request<{ success: boolean }>(
        "put",
        `/api/v1/oauth-clients/${editingId.value}`,
        { data: payload }
      );
      if (res?.success) {
        ElMessage.success("更新成功");
        dialogVisible.value = false;
        await fetchList();
      }
    } else {
      const res = await http.request<{
        success: boolean;
        data?: { client: OAuthClientItem; client_secret: string };
      }>("post", "/api/v1/oauth-clients", { data: payload });
      if (res?.success && res.data) {
        dialogVisible.value = false;
        await fetchList();
        if (res.data.client_secret) {
          secretPayload.client_id = res.data.client.client_id;
          secretPayload.client_secret = res.data.client_secret;
          secretDialogVisible.value = true;
        } else {
          ElMessage.success("创建成功");
        }
      }
    }
  } finally {
    submitting.value = false;
  }
};

const handleResetSecret = async (row: OAuthClientItem) => {
  await ElMessageBox.confirm(
    `确认重置应用「${row.name}」的密钥吗？旧密钥将立即失效。`,
    "重置密钥",
    { type: "warning" }
  );
  const res = await http.request<{
    success: boolean;
    data?: { client_secret: string };
  }>("post", `/api/v1/oauth-clients/${row.id}/reset-secret`);
  if (res?.success && res.data) {
    secretPayload.client_id = row.client_id;
    secretPayload.client_secret = res.data.client_secret;
    secretDialogVisible.value = true;
  }
};

const handleDelete = async (row: OAuthClientItem) => {
  await ElMessageBox.confirm(`确认删除应用「${row.name}」吗？`, "删除确认", {
    type: "warning"
  });
  const res = await http.request<{ success: boolean }>(
    "delete",
    `/api/v1/oauth-clients/${row.id}`
  );
  if (res?.success) {
    ElMessage.success("已删除");
    await fetchList();
  }
};

const copyText = async (text: string) => {
  await navigator.clipboard.writeText(text);
  ElMessage.success("已复制到剪贴板");
};

onMounted(fetchList);
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <el-input
            v-model="query.keyword"
            placeholder="搜索应用名称 / Client ID"
            clearable
            style="width: 240px"
            @keyup.enter="fetchList"
          />
          <el-button type="primary" @click="fetchList">查询</el-button>
        </div>
        <el-button type="primary" @click="openCreate">注册 OAuth 应用</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe>
        <el-table-column prop="name" label="应用名称" min-width="150" />
        <el-table-column prop="client_id" label="Client ID" min-width="240">
          <template #default="{ row }">
            <code class="text-xs">{{ row.client_id }}</code>
          </template>
        </el-table-column>
        <el-table-column prop="client_type" label="类型" width="120">
          <template #default="{ row }">
            <el-tag :type="row.client_type === 'confidential' ? 'primary' : 'info'">
              {{ row.client_type }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="回调地址" min-width="240">
          <template #default="{ row }">
            <div v-for="u in row.redirect_uris" :key="u" class="text-xs text-gray-600">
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
            <el-button link type="primary" @click="goClientGrants(row.client_id)">
              {{ row.active_grant_count ?? 0 }}
            </el-button>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'">
              {{ row.status === 1 ? "启用" : "禁用" }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="280" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button
              v-if="row.client_type === 'confidential'"
              link
              type="warning"
              @click="handleResetSecret(row)"
            >
              重置密钥
            </el-button>
            <el-button link type="danger" @click="handleDelete(row)">删除</el-button>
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

    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '编辑 OAuth 2.0 应用' : '注册 OAuth 2.0 应用'"
      width="560px"
    >
      <el-form label-width="110px">
        <el-form-item label="应用名称" required>
          <el-input v-model="form.name" placeholder="例如：OWL Forum" />
        </el-form-item>
        <el-form-item label="客户端类型">
          <el-radio-group v-model="form.client_type">
            <el-radio value="confidential">Confidential（服务端/带密钥）</el-radio>
            <el-radio value="public">Public（SPA/CLI + PKCE）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="回调地址" required>
          <el-input
            v-model="form.redirect_uris_text"
            type="textarea"
            :rows="3"
            placeholder="每行一个精确回调 URI，例如：https://forum.bit-labs.cn/oauth2/owl/callback"
          />
        </el-form-item>
        <el-form-item label="登出回调地址">
          <el-input
            v-model="form.post_logout_redirect_uris_text"
            type="textarea"
            :rows="2"
            placeholder="每行一个精确 post_logout_redirect_uri（可选）"
          />
        </el-form-item>
        <el-form-item label="后端登出通知">
          <el-input
            v-model="form.backchannel_logout_uri"
            placeholder="Back-Channel Logout URI（可选，接收 logout_token）"
          />
        </el-form-item>
        <el-form-item label="签名算法">
          <el-radio-group v-model="form.id_token_signed_response_alg">
            <el-radio value="RS256">RS256（推荐，支持 JWKS 公钥验签）</el-radio>
            <el-radio value="HS256">HS256（共享密钥兼容）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="允许 Scope">
          <el-input v-model="form.allowed_scopes" />
        </el-form-item>
        <el-form-item label="跳过授权确认">
          <el-switch v-model="form.skip_consent" />
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="form.status" :active-value="1" :inactive-value="0" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleSubmit">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="secretDialogVisible" title="客户端凭证（请立即妥善保存）" width="520px">
      <el-alert
        type="warning"
        :closable="false"
        title="Client Secret 仅展示这一次，关闭后无法再次查看。"
        class="mb-4"
      />
      <div class="space-y-3">
        <div>
          <div class="mb-1 text-xs text-gray-500">Client ID</div>
          <el-input :model-value="secretPayload.client_id" readonly>
            <template #append>
              <el-button @click="copyText(secretPayload.client_id)">复制</el-button>
            </template>
          </el-input>
        </div>
        <div>
          <div class="mb-1 text-xs text-gray-500">Client Secret</div>
          <el-input :model-value="secretPayload.client_secret" readonly>
            <template #append>
              <el-button @click="copyText(secretPayload.client_secret)">复制</el-button>
            </template>
          </el-input>
        </div>
      </div>
      <template #footer>
        <el-button type="primary" @click="secretDialogVisible = false">我已保存</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="detailDrawerVisible" title="OAuth 客户端详情与接入指引" size="520px">
      <template v-if="detailClient">
        <el-descriptions :column="1" border size="small" class="mb-4">
          <el-descriptions-item label="应用名称">{{ detailClient.name }}</el-descriptions-item>
          <el-descriptions-item label="Client ID">
            <div class="flex items-center justify-between gap-2">
              <code class="text-xs">{{ detailClient.client_id }}</code>
              <el-button link type="primary" size="small" @click="copyText(detailClient.client_id)">
                复制
              </el-button>
            </div>
          </el-descriptions-item>
          <el-descriptions-item label="客户端类型">{{ detailClient.client_type }}</el-descriptions-item>
          <el-descriptions-item label="签名算法">
            {{ detailClient.id_token_signed_response_alg || "RS256" }}
          </el-descriptions-item>
          <el-descriptions-item label="允许 Scope">{{ detailClient.allowed_scopes }}</el-descriptions-item>
          <el-descriptions-item label="授权模式">{{ detailClient.grant_types }}</el-descriptions-item>
          <el-descriptions-item label="当前有效授权">
            <div class="flex items-center justify-between">
              <span>{{ detailClient.active_grant_count ?? 0 }} 个用户</span>
              <el-button link type="primary" size="small" @click="goClientGrants(detailClient.client_id)">
                查看授权记录
              </el-button>
            </div>
          </el-descriptions-item>
        </el-descriptions>

        <div class="mb-2 text-sm font-medium">标准 OAuth 2.0 / OIDC 端点</div>
        <div class="mb-5 space-y-2">
          <div v-for="ep in oidcEndpoints" :key="ep.label">
            <div class="mb-1 text-xs text-gray-500">{{ ep.label }}</div>
            <el-input :model-value="ep.url" size="small" readonly>
              <template #append>
                <el-button @click="copyText(ep.url)">复制</el-button>
              </template>
            </el-input>
          </div>
        </div>

        <div class="flex items-center justify-between border-t pt-4">
          <span class="text-xs text-gray-500">安全操作：使该应用全部已签发令牌立即失效</span>
          <el-button
            type="danger"
            plain
            size="small"
            :disabled="(detailClient.active_grant_count ?? 0) === 0"
            @click="handleRevokeAll(detailClient)"
          >
            一键撤销全部授权
          </el-button>
        </div>
      </template>
    </el-drawer>
  </div>
</template>
