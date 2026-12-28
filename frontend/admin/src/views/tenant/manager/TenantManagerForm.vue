<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { userManageAPI } from "@bit-labs.cn/owl-admin-ui/api/user";
import type { TenantManagerOptionTenant } from "@bit-labs.cn/owl-admin-ui/api/tenant";
import type { TenantManagerFormData } from "./types";

interface UserOption {
  id: string;
  username: string;
  nickname?: string;
}

const props = defineProps<{
  isEdit?: boolean;
  initialData?: Partial<TenantManagerFormData>;
  tenantOptions: TenantManagerOptionTenant[];
  readonlyUsername?: string;
}>();

const ruleFormRef = ref();
const userLoading = ref(false);
const userOptions = ref<UserOption[]>([]);

const formData = ref<TenantManagerFormData>({
  mode: props.initialData?.mode ?? "existing",
  userId: props.initialData?.userId ?? "",
  username: props.initialData?.username ?? "",
  password: "",
  nickname: props.initialData?.nickname ?? "",
  phone: props.initialData?.phone ?? "",
  email: props.initialData?.email ?? "",
  tenantCodes: [...(props.initialData?.tenantCodes ?? [])],
  status: props.initialData?.status ?? 1,
  remark: props.initialData?.remark ?? ""
});

async function searchUsers(query = "") {
  if (props.isEdit) return;
  userLoading.value = true;
  try {
    const res = await userManageAPI.getUserList({
      page: 1,
      pageSize: 30,
      ...(query.trim() ? { username: query.trim() } : {})
    });
    const list = res?.data?.list ?? [];
    userOptions.value = list
      .filter((u: any) => !u.isSuperAdmin)
      .map((u: any) => ({
        id: String(u.id),
        username: u.username,
        nickname: u.nickname
      }));
  } finally {
    userLoading.value = false;
  }
}

onMounted(() => {
  void searchUsers("");
});

const rules = computed(() => ({
  userId:
    !props.isEdit && formData.value.mode === "existing"
      ? [{ required: true, message: "请选择要授权的用户", trigger: "change" }]
      : [],
  username:
    !props.isEdit && formData.value.mode === "create"
      ? [
          { required: true, message: "请输入运维登录账号", trigger: "blur" },
          { min: 2, max: 32, message: "账号长度为2-32个字符", trigger: "blur" }
        ]
      : [],
  password:
    !props.isEdit && formData.value.mode === "create"
      ? [
          { required: true, message: "请输入登录密码", trigger: "blur" },
          { min: 6, max: 64, message: "密码长度为6-64个字符", trigger: "blur" }
        ]
      : [],
  tenantCodes: [
    {
      type: "array",
      required: true,
      min: 1,
      message: "请至少选择一个可管理组织",
      trigger: "change"
    }
  ]
}));

function handleModeChange(mode: "existing" | "create") {
  formData.value.mode = mode;
  if (mode === "existing") {
    formData.value.username = "";
    formData.value.password = "";
    formData.value.nickname = "";
    formData.value.phone = "";
    formData.value.email = "";
  } else {
    formData.value.userId = "";
  }
  ruleFormRef.value?.clearValidate();
}

function getRef() {
  return ruleFormRef.value;
}

function getFormData(): TenantManagerFormData {
  return formData.value;
}

defineExpose({ getRef, getFormData });
</script>

<template>
  <el-form
    class="owl-field-grid"
    ref="ruleFormRef"
    :model="formData"
    :rules="rules"
    label-position="top"
  >
    <el-alert
      type="info"
      :closable="false"
      show-icon
      class="!mb-4"
      title="授权后可作为超管进入所选组织，不新增组织成员。操作将记录在日志中。"
    />

    <template v-if="isEdit">
      <el-form-item class="full-field" label="授权用户">
        <el-input :model-value="readonlyUsername" disabled />
      </el-form-item>
    </template>
    <template v-else>
      <el-form-item class="full-field" label="账号方式">
        <el-radio-group v-model="formData.mode" @change="handleModeChange">
          <el-radio value="existing">选择已有全局用户</el-radio>
          <el-radio value="create">新建运维账号</el-radio>
        </el-radio-group>
      </el-form-item>

      <el-form-item class="full-field"
        v-if="formData.mode === 'existing'"
        label="目标用户"
        prop="userId"
      >
        <el-select
          v-model="formData.userId"
          filterable
          remote
          :remote-method="searchUsers"
          :loading="userLoading"
          placeholder="输入用户名搜索并选择（不含内置平台超管）"
          class="w-full"
        >
          <el-option
            v-for="u in userOptions"
            :key="u.id"
            :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
            :value="u.id"
          />
        </el-select>
      </el-form-item>

      <template v-else>
        <el-form-item label="运维账号" prop="username">
          <el-input
            v-model="formData.username"
            placeholder="全局账号（不加入任何目标租户）"
          />
        </el-form-item>
        <el-form-item label="初始密码" prop="password">
          <el-input
            v-model="formData.password"
            type="password"
            show-password
            placeholder="请输入6-64位初始密码"
          />
        </el-form-item>
        <el-form-item label="用户昵称" prop="nickname">
          <el-input
            v-model="formData.nickname"
            placeholder="选填，默认同账号名"
          />
        </el-form-item>
        <el-form-item label="手机号" prop="phone">
          <el-input v-model="formData.phone" placeholder="选填" />
        </el-form-item>
      </template>
    </template>

    <el-form-item class="full-field" label="可管理组织" prop="tenantCodes">
      <el-select
        v-model="formData.tenantCodes"
        multiple
        filterable
        collapse-tags
        collapse-tags-tooltip
        placeholder="请选择可切换超管管理的组织"
        class="w-full"
      >
        <el-option
          v-for="item in tenantOptions"
          :key="item.code"
          :label="`${item.name} (${item.code})`"
          :value="item.code"
        />
      </el-select>
    </el-form-item>

    <el-form-item class="full-field" label="授权状态" prop="status">
      <el-radio-group v-model="formData.status">
        <el-radio :value="1">启用</el-radio>
        <el-radio :value="2">停用</el-radio>
      </el-radio-group>
    </el-form-item>

    <el-form-item class="full-field" label="备注" prop="remark">
      <el-input
        v-model="formData.remark"
        type="textarea"
        :rows="2"
        placeholder="如：华东大区维保运维人员"
      />
    </el-form-item>
  </el-form>
</template>
