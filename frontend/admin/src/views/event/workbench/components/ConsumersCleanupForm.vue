<script setup lang="ts">
import { ref } from "vue";

const props = defineProps<{
  formInline: { idleDays: number };
}>();

const ruleFormRef = ref();
const newFormInline = ref({
  idleDays: props.formInline?.idleDays ?? 7
});

const rules = {
  idleDays: [
    { required: true, message: "请输入空闲天数", trigger: "blur" },
    {
      type: "number",
      min: 1,
      max: 365,
      message: "空闲天数需在 1～365 之间",
      trigger: "blur"
    }
  ]
};

function getRef() {
  return ruleFormRef.value;
}

defineExpose({ getRef, getFormData: () => newFormInline.value });
</script>

<template>
  <el-form
    ref="ruleFormRef"
    :model="newFormInline"
    :rules="rules"
    label-position="top"
  >
    <el-form-item label="空闲天数" prop="idleDays">
      <el-input-number
        v-model="newFormInline.idleDays"
        :min="1"
        :max="365"
        controls-position="right"
        class="!w-[160px]"
      />
    </el-form-item>
    <el-alert
      title="只移除超过空闲期限且无待确认消息的消费者，保留消息。"
      type="warning"
      :closable="false"
      show-icon
      class="mt-2"
    />
  </el-form>
</template>
