<script setup lang="ts">
import { nextTick, ref } from "vue";
import type { FormInstance } from "element-plus";
import { scopeLabels, type ClientDraft } from "./client";

const props = defineProps<{ draft: ClientDraft; busy: boolean }>();
const form = ref<FormInstance>();
const advanced = ref<string[]>([]);

function addressError(raw: string, serverOnly = false) {
  const value = raw.trim();
  if (!value) return "请填写地址或移除空行";
  try {
    const url = new URL(value);
    if (/\s/.test(value) || value.includes("#") || url.username || url.password ||
        !/^[a-z][\w+.\-]*:\/\//i.test(value) ||
        ((serverOnly || props.draft.client_type === "confidential") && !/^https?:$/.test(url.protocol))) {
      return "请输入完整地址，不含空格、账号或 # 片段";
    }
  } catch {
    return "请输入完整地址，例如 https://app.example.com/callback";
  }
  return "";
}

function addressRules(items: string[]) {
  return {
    trigger: "blur",
    validator: (_: unknown, value: string, done: (err?: Error) => void) => {
      const error = addressError(value) ||
        (items.filter(item => item.trim() === value.trim()).length > 1 ? "该地址已添加" : "");
      done(error ? new Error(error) : undefined);
    }
  };
}

function validateNotification(_: unknown, value: string, done: (err?: Error) => void) {
  const error = value.trim() && addressError(value, true);
  done(error ? new Error(error) : undefined);
}

function validateScopes(_: unknown, values: string[], done: (err?: Error) => void) {
  if (!values.length) return done(new Error("请至少选择一项授权范围"));
  if (values.some(value => !value.trim() || /\s/.test(value))) {
    return done(new Error("每项范围不能包含空格，请逐项输入"));
  }
  done();
}

async function validate() {
  if (!form.value) return false;
  try {
    await form.value.validate();
    return true;
  } catch (errors) {
    const field = Object.keys(errors as object)[0];
    if (!field) return false;
    if (field.startsWith("post_logout") || field === "backchannel_logout_uri") {
      advanced.value = ["logout"];
    }
    await nextTick();
    form.value.scrollToField(field);
    return false;
  }
}
defineExpose({ validate });
</script>

<template>
  <el-form ref="form" class="client-form" :model="draft" label-position="top"
    :disabled="busy" :scroll-into-view-options="{ block: 'center' }" @submit.prevent>
    <div class="name-row">
      <el-form-item label="应用名称" prop="name"
        :rules="[{ required: true, whitespace: true, message: '请填写应用名称', trigger: 'blur' }]">
        <el-input v-model="draft.name" maxlength="128" placeholder="授权时向用户展示的名称" clearable />
      </el-form-item>
      <el-form-item label="启用应用">
        <el-switch v-model="draft.status" :active-value="1" :inactive-value="0" />
        <span class="state">{{ draft.status ? "已启用" : "已禁用" }}</span>
      </el-form-item>
    </div>
    <el-form-item label="客户端类型">
      <el-radio-group v-model="draft.client_type" class="type-grid"
        @change="draft.id_token_signed_response_alg = 'RS256'">
        <el-radio value="confidential" border>
          服务端应用
          <small>服务器保管客户端密钥</small>
        </el-radio>
        <el-radio value="public" border>
          公开应用
          <small>单页应用或命令行，使用 PKCE</small>
        </el-radio>
      </el-radio-group>
    </el-form-item>
    <div class="field-head">
      <strong><i>*</i> 登录回调地址</strong>
      <OwlButton intent="add" type="primary" link @click="draft.redirect_uris.push('')">添加地址</OwlButton>
    </div>
    <el-form-item v-for="(_, i) in draft.redirect_uris" :key="i"
      :prop="'redirect_uris.' + i" :rules="addressRules(draft.redirect_uris)">
      <el-input v-model="draft.redirect_uris[i]" :aria-label="'登录回调地址 ' + (i + 1)"
        placeholder="https://app.example.com/oauth2/owl/callback" />
      <OwlButton intent="remove" v-if="draft.redirect_uris.length > 1" text type="danger"
        @click="draft.redirect_uris.splice(i, 1); form?.clearValidate()">移除</OwlButton>
    </el-form-item>
    <el-form-item label="允许访问的范围" prop="allowed_scopes"
      :rules="[{ validator: validateScopes, trigger: 'change' }]">
      <el-select v-model="draft.allowed_scopes" multiple filterable allow-create default-first-option
        placeholder="选择权限或输入自定义 Scope 后按回车">
        <el-option v-for="(label, key) in scopeLabels" :key="key" :value="key" :label="label">
          {{ label }} · {{ key }}
        </el-option>
      </el-select>
    </el-form-item>
    <div class="consent">
      <div><strong>跳过授权确认</strong><small>开启后用户登录即可授权，仅建议用于可信的内部应用。</small></div>
      <el-switch v-model="draft.skip_consent" aria-label="跳过授权确认" />
    </div>
    <el-collapse v-model="advanced">
      <el-collapse-item title="登出回调与签名设置" name="logout">
        <div class="field-head">
          <strong>登出后跳转地址</strong>
          <OwlButton intent="add" type="primary" link @click="draft.post_logout_redirect_uris.push('')">添加地址</OwlButton>
        </div>
        <el-form-item v-for="(_, i) in draft.post_logout_redirect_uris" :key="i"
          :prop="'post_logout_redirect_uris.' + i" :rules="addressRules(draft.post_logout_redirect_uris)">
          <el-input v-model="draft.post_logout_redirect_uris[i]" :aria-label="'登出后跳转地址 ' + (i + 1)"
            placeholder="https://app.example.com/signed-out" />
          <OwlButton intent="remove" text type="danger" @click="draft.post_logout_redirect_uris.splice(i, 1); form?.clearValidate()">移除</OwlButton>
        </el-form-item>
        <el-form-item label="后端登出通知地址" prop="backchannel_logout_uri"
          :rules="[{ validator: validateNotification, trigger: 'blur' }]">
          <el-input v-model="draft.backchannel_logout_uri" placeholder="可选，接收 logout_token 的服务端地址" />
        </el-form-item>
        <el-form-item label="身份令牌签名算法">
          <el-radio-group v-model="draft.id_token_signed_response_alg">
            <el-radio value="RS256">RS256 · 公钥验签（推荐）</el-radio>
            <el-radio value="HS256" :disabled="draft.client_type === 'public'">HS256 · 共享密钥</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-collapse-item>
    </el-collapse>
  </el-form>
</template>

<style scoped>
.client-form { color: var(--el-text-color-primary); }
.name-row, .type-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; width: 100%; }
.name-row { grid-template-columns: minmax(0,1fr) auto; gap: 24px; }
.state { margin-left: 8px; color: var(--el-text-color-secondary); }
.client-form :deep(.el-form-item__label), strong { font-size: 14px; font-weight: 500; color: var(--el-text-color-primary); }
.client-form :deep(.el-form-item__content) { flex-wrap: nowrap; }
.client-form :deep(.el-form-item:has(.type-grid) .el-form-item__content) { display: block; }
.client-form :deep(.el-form-item__error) { line-height: 1.25; }
.type-grid .el-radio { width: 100%; height: auto; min-height: 64px; margin: 0; padding: 10px 12px; border-radius: 8px; white-space: normal; }
.type-grid .el-radio.is-checked { background: var(--el-color-primary-light-9); border-color: var(--el-color-primary); }
.type-grid :deep(.el-radio__label) { color: var(--el-text-color-primary); line-height: 1.4; }
small { display: block; font-size: 12px; line-height: 1.5; margin-top: 4px; color: var(--el-text-color-regular); }
.field-head, .consent { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
.field-head i { color: var(--el-color-danger); font-style: normal; }
.consent { padding: 12px 14px; background: var(--el-fill-color-light); border-radius: 8px; margin-bottom: 16px; }
.client-form :deep(.el-collapse-item__header) { font-size: 14px; font-weight: 500; }
.client-form :deep(.el-collapse-item__content) { padding: 6px 0 0; }
@media (max-width: 540px) {
  .type-grid { grid-template-columns: 1fr; gap: 8px; }
  .name-row { gap: 10px; }
  .state { display: none; }
  .client-form :deep(.el-form-item__error) { position: static; width: 100%; }
  .client-form :deep(.el-input) { flex: 1; min-width: 0; }
  .client-form :deep(.el-form-item__content) { flex-wrap: wrap; }
}
</style>
