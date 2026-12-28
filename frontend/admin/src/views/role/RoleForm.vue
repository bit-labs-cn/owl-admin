<script setup lang="ts">
import { ref } from "vue";
import { formRules } from "./rules";
import type { RoleFormData } from "./types";

const props = withDefaults(defineProps<{ formInline: RoleFormData }>(), {
  formInline: () => ({
    id: "0",
    name: "",
    code: "",
    remark: ""
  })
});

const ruleFormRef = ref();
const newFormInline = ref(props.formInline);

function getRef() {
  return ruleFormRef.value;
}

defineExpose({ getRef });
</script>

<template>
  <el-form
    ref="ruleFormRef"
    :model="newFormInline"
    :rules="formRules"
    label-position="top"
  >
    <div class="owl-field-grid">
      <el-form-item label="角色名称" prop="name">
        <el-input
          v-model="newFormInline.name"
          clearable
          placeholder="请输入角色名称"
        />
      </el-form-item>

      <el-form-item label="角色标识" prop="code">
        <el-input
          v-model="newFormInline.code"
          clearable
          placeholder="请输入角色标识"
        />
      </el-form-item>

      <el-form-item class="full-field" label="备注">
        <el-input
          v-model="newFormInline.remark"
          placeholder="请输入备注信息"
          type="textarea"
          :rows="3"
        />
      </el-form-item>
    </div>
  </el-form>
</template>
