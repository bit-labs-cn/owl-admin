<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { FormInstance } from "element-plus";
import type { SmsProviderTypeInfo } from "../../api/sms/provider";
import { buildConfigJson, mergeConfigValues } from "./configUtils";
import type { ProviderFormData } from "./types";

const props = defineProps<{
  formInline: ProviderFormData;
  isEdit?: boolean;
  providerTypes: SmsProviderTypeInfo[];
  existingCodes?: string[];
}>();

const ruleFormRef = ref<FormInstance>();
const newFormInline = ref<ProviderFormData>({
  ...props.formInline,
  config: { ...props.formInline.config }
});

const currentType = computed(() =>
  props.providerTypes.find(t => t.code === newFormInline.value.code)
);
const currentFields = computed(() => currentType.value?.fields ?? []);
const codeAlreadyUsed = computed(
  () =>
    !props.isEdit &&
    !!newFormInline.value.code &&
    (props.existingCodes ?? []).includes(newFormInline.value.code)
);

const formModel = computed(() => ({
  name: newFormInline.value.name,
  code: newFormInline.value.code,
  isEnabled: newFormInline.value.isEnabled,
  remark: newFormInline.value.remark,
  config: newFormInline.value.config
}));

const rules = computed(() => {
  const base: Record<string, unknown[]> = {
    name: [{ required: true, message: "请输入服务商名称", trigger: "blur" }],
    code: [{ required: true, message: "请选择服务商类型", trigger: "change" }]
  };
  for (const f of currentFields.value) {
    if (f.required) {
      base[`config.${f.key}`] = [
        { required: true, message: `请填写${f.label}`, trigger: "blur" }
      ];
    }
  }
  return base;
});

function syncConfigForCode(code: string, existing?: Record<string, string>) {
  const type = props.providerTypes.find(t => t.code === code);
  newFormInline.value.config = mergeConfigValues(type?.fields ?? [], existing);
}

watch(
  () => props.formInline,
  v => {
    newFormInline.value = { ...v, config: { ...v.config } };
    syncConfigForCode(v.code, v.config);
  },
  { deep: true, immediate: true }
);

function onCodeChange(code: string) {
  const type = props.providerTypes.find(t => t.code === code);
  if (type && !props.isEdit && !newFormInline.value.name.trim()) {
    newFormInline.value.name = type.name;
  }
  syncConfigForCode(code, {});
}

function getRef() {
  return ruleFormRef.value;
}

function getFormData() {
  return {
    id: newFormInline.value.id,
    name: newFormInline.value.name,
    code: newFormInline.value.code,
    configJson: buildConfigJson(
      currentFields.value,
      newFormInline.value.config
    ),
    isEnabled: newFormInline.value.isEnabled,
    remark: newFormInline.value.remark
  };
}

defineExpose({ getRef, getFormData });
</script>

<template>
  <el-form
    ref="ruleFormRef"
    :model="formModel"
    :rules="rules"
    label-position="top"
  >
    <el-form-item label="服务商类型" prop="code">
      <el-select
        v-model="newFormInline.code"
        class="w-full"
        placeholder="请选择短信服务商"
        :disabled="isEdit"
        filterable
        @change="onCodeChange"
      >
        <el-option
          v-for="t in providerTypes"
          :key="t.code"
          :label="`${t.name} (${t.code})`"
          :value="t.code"
        />
      </el-select>
    </el-form-item>
    <el-alert
      v-if="codeAlreadyUsed"
      class="mb-3"
      type="warning"
      :closable="false"
      show-icon
      title="该服务商类型已配置"
      description="每种类型限一条记录，请编辑已有配置。"
    />
    <el-form-item label="显示名称" prop="name">
      <el-input
        v-model="newFormInline.name"
        placeholder="如：阿里云短信-生产环境"
      />
    </el-form-item>

    <template v-if="currentFields.length">
      <el-divider content-position="left">连接配置</el-divider>
      <el-form-item
        v-for="field in currentFields"
        :key="field.key"
        :label="field.label"
        :prop="`config.${field.key}`"
      >
        <el-input
          v-model="newFormInline.config[field.key]"
          :type="field.type === 'password' ? 'password' : 'text'"
          :placeholder="field.placeholder"
          :show-password="field.type === 'password'"
          clearable
        />
        <div v-if="field.hint" class="text-xs text-gray-400 mt-1">
          {{ field.hint }}
        </div>
      </el-form-item>
    </template>
    <el-alert
      v-else-if="newFormInline.code"
      type="warning"
      :closable="false"
      show-icon
      title="未找到该类型的配置项定义"
    />

    <el-form-item label="是否启用" prop="isEnabled">
      <el-switch v-model="newFormInline.isEnabled" />
    </el-form-item>
    <el-form-item label="备注" prop="remark">
      <el-input v-model="newFormInline.remark" type="textarea" :rows="2" />
    </el-form-item>
  </el-form>
</template>
