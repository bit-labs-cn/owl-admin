<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  tenantAPI,
  type TenantItem
} from "@bit-labs.cn/owl-admin-ui/api/tenant";

interface UserOption {
  id: string;
  username: string;
  nickname?: string;
}

export interface TenantAdminFormData {
  mode: "existing" | "create";
  userId: string;
  username: string;
  password: string;
}

const props = defineProps<{
  tenant: TenantItem;
}>();

const ruleFormRef = ref();
const userLoading = ref(false);
const userOptions = ref<UserOption[]>([]);

const formData = ref<TenantAdminFormData>({
  mode: "existing",
  userId: props.tenant?.adminUserId ?? "",
  username: "",
  password: ""
});

async function searchUsers(query = "") {
  if (!props.tenant?.code) return;
  userLoading.value = true;
  try {
    const res = await tenantAPI.getTenantMembers(props.tenant.code, {
      page: 1,
      pageSize: 20,
      ...(query.trim() ? { username: query.trim() } : {})
    });
    const list = res?.data?.list ?? [];
    userOptions.value = list
      .filter((u: any) => u.status === 1)
      .map((u: any) => ({
        id: String(u.userId),
        username: u.username,
        nickname: u.nickname
      }));
  } finally {
    userLoading.value = false;
  }
}

onMounted(() => {
  searchUsers("");
});

const rules = computed(() => ({
  userId:
    formData.value.mode === "existing"
      ? [{ required: true, message: "请选择租户超级管理员用户", trigger: "change" }]
      : [],
  username:
    formData.value.mode === "create"
      ? [
          { required: true, message: "请输入管理员账号", trigger: "blur" },
          { min: 2, max: 32, message: "账号长度为2-32个字符", trigger: "blur" }
        ]
      : [],
  password:
    formData.value.mode === "create"
      ? [
          { required: true, message: "请输入管理员初始密码", trigger: "blur" },
          { min: 6, max: 64, message: "密码长度为6-64个字符", trigger: "blur" }
        ]
      : []
}));

function handleModeChange(mode: "existing" | "create") {
  if (mode === "existing") {
    formData.value.username = "";
    formData.value.password = "";
    if (userOptions.value.length === 0) {
      searchUsers("");
    }
  } else {
    formData.value.userId = "";
  }
  ruleFormRef.value?.clearValidate(["userId", "username", "password"]);
}

function getRef() {
  return ruleFormRef.value;
}

defineExpose({ getRef, getFormData: () => formData.value });
</script>

<template>
  <div>
    <el-alert
      type="info"
      :closable="false"
      show-icon
      class="mb-4"
      title="新超管将替换原超管，原账号失去超管权限。"
    />
    <el-form
      class="owl-field-grid"
      label-position="top"
      ref="ruleFormRef"
      :model="formData"
      :rules="rules"
    >
      <el-form-item label="当前租户">
        <span>{{ tenant.name }}（{{ tenant.code }}）</span>
      </el-form-item>
      <el-form-item v-if="tenant.adminUsername" label="现任超管">
        <span>
          {{
            tenant.adminNickname
              ? `${tenant.adminNickname} (${tenant.adminUsername})`
              : tenant.adminUsername
          }}
        </span>
      </el-form-item>
      <el-form-item class="full-field" label="指定方式" prop="mode">
        <el-radio-group
          v-model="formData.mode"
          @change="val => handleModeChange(val as 'existing' | 'create')"
        >
          <el-radio value="existing">选择已有用户</el-radio>
          <el-radio value="create">新建管理员账号</el-radio>
        </el-radio-group>
      </el-form-item>

      <el-form-item class="full-field"
        v-if="formData.mode === 'existing'"
        label="选择用户"
        prop="userId"
      >
        <el-select
          v-model="formData.userId"
          filterable
          remote
          clearable
          reserve-keyword
          :remote-method="searchUsers"
          :loading="userLoading"
          placeholder="输入用户名搜索并选择"
          class="w-full"
        >
          <el-option
            v-for="user in userOptions"
            :key="user.id"
            :label="
              user.nickname
                ? `${user.username}（${user.nickname}）`
                : user.username
            "
            :value="user.id"
          />
        </el-select>
      </el-form-item>

      <template v-else>
        <el-form-item label="管理员账号" prop="username">
          <el-input
            v-model="formData.username"
            clearable
            placeholder="请输入2-32位管理员账号"
          />
        </el-form-item>
        <el-form-item label="初始密码" prop="password">
          <el-input
            v-model="formData.password"
            type="password"
            show-password
            clearable
            placeholder="请输入6-64位初始密码"
          />
        </el-form-item>
      </template>
    </el-form>
  </div>
</template>
