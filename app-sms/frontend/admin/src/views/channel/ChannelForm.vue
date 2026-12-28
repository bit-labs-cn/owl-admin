<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { FormInstance } from "element-plus";
import type { SmsProviderRow } from "../../api/sms/provider";
import { CHANNEL_STRATEGY_MAP, type ChannelFormData } from "./types";

const props = defineProps<{
  formInline: ChannelFormData;
  providerOptions: SmsProviderRow[];
  providersLoading?: boolean;
}>();

const ruleFormRef = ref<FormInstance>();
const newFormInline = ref<ChannelFormData>({ ...props.formInline });
const selectedProviderIds = ref<string[]>([]);

const enabledOptions = computed(() =>
  props.providerOptions.filter(p => p.isEnabled)
);
const hasProviders = computed(() => props.providerOptions.length > 0);

const rules = {
  name: [{ required: true, message: "请输入通道名称", trigger: "blur" }],
  providerIds: [
    { required: true, message: "请选择至少一个服务商", trigger: "change" }
  ]
};

const strategyHint = computed(() => {
  const map: Record<string, string> = {
    priority: "按所选服务商顺序优先尝试，失败则切换下一个",
    round_robin: "在多个服务商之间轮询分配",
    random: "每次发送随机选择一个服务商"
  };
  return map[newFormInline.value.strategy] ?? "";
});

function parseProviderIds(raw: string): string[] {
  if (!raw?.trim()) return [];
  return raw
    .split(",")
    .map(s => s.trim())
    .filter(Boolean);
}

function syncProviderIdsToForm() {
  newFormInline.value.providerIds = selectedProviderIds.value.join(",");
}

watch(
  () => props.formInline,
  v => {
    newFormInline.value = { ...v };
    selectedProviderIds.value = parseProviderIds(v.providerIds);
  },
  { deep: true, immediate: true }
);

watch(selectedProviderIds, () => syncProviderIdsToForm(), { deep: true });

function getRef() {
  return ruleFormRef.value;
}

function getFormData() {
  syncProviderIdsToForm();
  return newFormInline.value;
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
    <el-form-item label="通道名称" prop="name">
      <el-input
        v-model="newFormInline.name"
        placeholder="如：主通道-国内短信"
      />
    </el-form-item>
    <el-form-item label="路由策略" prop="strategy">
      <el-select v-model="newFormInline.strategy" class="w-full">
        <el-option
          v-for="(label, key) in CHANNEL_STRATEGY_MAP"
          :key="key"
          :label="label"
          :value="key"
        />
      </el-select>
      <div v-if="strategyHint" class="text-xs text-gray-400 mt-1">
        {{ strategyHint }}
      </div>
    </el-form-item>
    <el-form-item class="full-field" label="关联服务商" prop="providerIds">
      <el-select
        v-model="selectedProviderIds"
        class="w-full"
        multiple
        filterable
        collapse-tags
        collapse-tags-tooltip
        :loading="providersLoading"
        :disabled="!hasProviders && !providersLoading"
        placeholder="请选择已配置的服务商（顺序影响优先级策略）"
      >
        <el-option
          v-for="p in enabledOptions"
          :key="String(p.id)"
          :label="`${p.name} (${p.code})`"
          :value="String(p.id)"
        />
      </el-select>
      <div
        v-if="!providersLoading && !hasProviders"
        class="text-xs text-orange-500 mt-1"
      >
        暂无启用的服务商
      </div>
    </el-form-item>
    <el-form-item label="最大重试次数" prop="retryCount">
      <el-input-number v-model="newFormInline.retryCount" :min="0" :max="10" />
    </el-form-item>
    <el-form-item label="重试间隔(秒)" prop="retryInterval">
      <el-input-number
        v-model="newFormInline.retryInterval"
        :min="1"
        :max="60"
      />
    </el-form-item>
    <el-form-item class="full-field" label="是否启用">
      <el-switch v-model="newFormInline.isEnabled" />
    </el-form-item>
    <el-form-item class="full-field" label="备注">
      <el-input v-model="newFormInline.remark" type="textarea" :rows="2" />
    </el-form-item>
  </el-form>
</template>
