<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { FormInstance } from "element-plus";
import type { SmsChannelRow } from "../../api/sms/channel";
import type { SmsProviderRow } from "../../api/sms/provider";
import {
  buildProviderTplMap,
  mergeProviderTplByCode
} from "./providerTplMapUtils";
import {
  TEMPLATE_CATEGORY_MAP,
  TEMPLATE_STATUS_MAP,
  type TemplateFormData
} from "./types";

const props = defineProps<{
  formInline: TemplateFormData;
  isEdit?: boolean;
  providerOptions: SmsProviderRow[];
  channelOptions: SmsChannelRow[];
  optionsLoading?: boolean;
}>();

const ruleFormRef = ref<FormInstance>();
const newFormInline = ref<TemplateFormData>({
  ...props.formInline,
  providerTplByCode: { ...props.formInline.providerTplByCode }
});

const enabledProviders = computed(() =>
  props.providerOptions.filter(p => p.isEnabled)
);
const hasProviders = computed(() => enabledProviders.value.length > 0);

const rules = {
  name: [{ required: true, message: "请输入模板名称", trigger: "blur" }],
  code: [{ required: true, message: "请输入模板编码", trigger: "blur" }],
  content: [{ required: true, message: "请输入模板内容", trigger: "blur" }]
};

function syncProviderTplFields() {
  newFormInline.value.providerTplByCode = mergeProviderTplByCode(
    enabledProviders.value,
    newFormInline.value.providerTplByCode
  );
}

watch(
  () => props.formInline,
  v => {
    newFormInline.value = {
      ...v,
      channelId: v.channelId ? String(v.channelId) : null,
      providerTplByCode: { ...v.providerTplByCode }
    };
    syncProviderTplFields();
  },
  { deep: true, immediate: true }
);

watch(enabledProviders, () => syncProviderTplFields(), { deep: true });

function getRef() {
  return ruleFormRef.value;
}

function getFormData() {
  const { providerTplByCode, ...rest } = newFormInline.value;
  return {
    ...rest,
    channelId: rest.channelId || null,
    providerTplMap: buildProviderTplMap(providerTplByCode)
  };
}

defineExpose({ getRef, getFormData });
</script>

<template>
  <el-form
    class="owl-field-grid"
    ref="ruleFormRef"
    :model="newFormInline"
    :rules="rules"
    label-position="top"
  >
    <el-form-item label="模板名称" prop="name">
      <el-input v-model="newFormInline.name" placeholder="如：登录验证码" />
    </el-form-item>
    <el-form-item label="模板编码" prop="code">
      <el-input
        v-model="newFormInline.code"
        placeholder="如：LOGIN_VERIFY"
        :disabled="isEdit"
      />
    </el-form-item>
    <el-form-item class="full-field" label="模板内容" prop="content">
      <el-input
        v-model="newFormInline.content"
        type="textarea"
        :rows="3"
        placeholder="如：您的验证码是${code}，有效期${expire}分钟"
      />
      <div class="text-xs text-gray-400 mt-1">
        变量格式：${'{变量名}'}，发送时按变量名填写
      </div>
    </el-form-item>

    <el-divider content-position="left">服务商侧模板 ID</el-divider>
    <div v-loading="optionsLoading" class="provider-tpl-map">
      <template v-if="hasProviders">
        <el-form-item
          v-for="p in enabledProviders"
          :key="p.code"
          :label="p.name"
          class="provider-tpl-item"
        >
          <el-input
            v-model="newFormInline.providerTplByCode[p.code]"
            :placeholder="`请输入 ${p.code} 平台审核通过的模板 ID`"
            clearable
          >
            <template #prepend>{{ p.code }}</template>
          </el-input>
        </el-form-item>
        <div class="text-xs text-gray-400 mb-3">
          填写各平台审核通过的模板编号，如 SMS_xxx。
        </div>
      </template>
      <el-alert
        v-else-if="!optionsLoading"
        type="info"
        :closable="false"
        show-icon
        title="暂无已启用的服务商"
      />
    </div>

    <el-form-item class="full-field" label="短信通道" prop="channelId">
      <el-select
        v-model="newFormInline.channelId"
        class="w-full"
        clearable
        filterable
        :loading="optionsLoading"
        placeholder="系统默认通道"
      >
        <el-option
          v-for="c in channelOptions"
          :key="String(c.id)"
          :label="c.name"
          :value="String(c.id)"
        />
      </el-select>
      <div class="text-xs text-gray-400 mt-1">
        绑定后仅使用此通道。
      </div>
    </el-form-item>
    <el-form-item label="分类" prop="category">
      <el-select v-model="newFormInline.category" class="w-full">
        <el-option
          v-for="(label, key) in TEMPLATE_CATEGORY_MAP"
          :key="key"
          :label="label"
          :value="key"
        />
      </el-select>
    </el-form-item>
    <el-form-item label="状态" prop="status">
      <el-select v-model="newFormInline.status" class="w-full">
        <el-option
          v-for="(label, key) in TEMPLATE_STATUS_MAP"
          :key="key"
          :label="label"
          :value="key"
        />
      </el-select>
    </el-form-item>
    <el-form-item class="full-field" label="备注">
      <el-input v-model="newFormInline.remark" type="textarea" :rows="2" />
    </el-form-item>
  </el-form>
</template>

<style scoped>
.provider-tpl-map {
  min-height: 48px;
}
.provider-tpl-item :deep(.el-form-item__label) {
  max-width: 110px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
