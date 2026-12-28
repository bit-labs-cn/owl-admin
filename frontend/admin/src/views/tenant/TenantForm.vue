<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { userManageAPI } from "@bit-labs.cn/owl-admin-ui/api/user";
import type { TenantFormData } from "./types";

interface UserOption {
  id: string;
  username: string;
  nickname?: string;
}

const props = defineProps<{
  formInline: TenantFormData;
}>();

const ruleFormRef = ref();
const userLoading = ref(false);
const userOptions = ref<UserOption[]>([]);

const newFormInline = ref<TenantFormData>({
  isEdit: props.formInline?.isEdit ?? false,
  code: props.formInline?.code ?? "",
  name: props.formInline?.name ?? "",
  status: props.formInline?.status ?? 1,
  isPlatform: props.formInline?.isPlatform ?? false,
  contactName: props.formInline?.contactName ?? "",
  contactPhone: props.formInline?.contactPhone ?? "",
  remark: props.formInline?.remark ?? "",
  adminMode: props.formInline?.adminMode ?? "create",
  adminUserId: props.formInline?.adminUserId ?? "",
  adminUsername: props.formInline?.adminUsername ?? "",
  adminPassword: props.formInline?.adminPassword ?? ""
});

const isEdit = computed(() => Boolean(newFormInline.value.isEdit));

async function searchUsers(query = "") {
  userLoading.value = true;
  try {
    const res = await userManageAPI.getUserList({
      page: 1,
      pageSize: 20,
      ...(query.trim() ? { username: query.trim() } : {})
    });
    const list = res?.data?.list ?? [];
    userOptions.value = list
      .filter((u: any) => !u.isSuperAdmin && u.status === 1)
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
  if (!isEdit.value) {
    searchUsers("");
  }
});

const rules = computed(() => ({
  code: isEdit.value
    ? []
    : [
        { required: true, message: "请输入租户编码", trigger: "blur" },
        {
          pattern: /^[a-zA-Z0-9]{2,64}$/,
          message: "租户编码仅支持2-64位字母或数字",
          trigger: "blur"
        }
      ],
  name: [
    { required: true, message: "请输入租户名称", trigger: "blur" },
    { min: 2, max: 128, message: "租户名称长度为2-128个字符", trigger: "blur" }
  ],
  adminUserId:
    !isEdit.value && newFormInline.value.adminMode === "existing"
      ? [{ required: true, message: "请选择已有管理员用户", trigger: "change" }]
      : [],
  adminUsername:
    !isEdit.value && newFormInline.value.adminMode === "create"
      ? [
          { required: true, message: "请输入初始管理员账号", trigger: "blur" },
          { min: 2, max: 32, message: "账号长度为2-32个字符", trigger: "blur" }
        ]
      : [],
  adminPassword:
    !isEdit.value && newFormInline.value.adminMode === "create"
      ? [
          { required: true, message: "请输入初始管理员密码", trigger: "blur" },
          { min: 6, max: 64, message: "密码长度为6-64个字符", trigger: "blur" }
        ]
      : []
}));

function handleAdminModeChange(mode: "create" | "existing") {
  if (mode === "create") {
    newFormInline.value.adminUserId = "";
  } else {
    newFormInline.value.adminPassword = "";
    if (userOptions.value.length === 0) {
      searchUsers("");
    }
  }
  ruleFormRef.value?.clearValidate([
    "adminUserId",
    "adminUsername",
    "adminPassword"
  ]);
}

function getRef() {
  return ruleFormRef.value;
}

defineExpose({ getRef, getFormData: () => newFormInline.value });
</script>

<template>
  <el-form
    class="owl-field-grid"
    ref="ruleFormRef"
    :model="newFormInline"
    :rules="rules"
    label-position="top"
  >
    <h3>租户资料</h3>
    <el-form-item label="租户编码" prop="code">
      <el-input
        v-model="newFormInline.code"
        clearable
        :disabled="isEdit"
        placeholder="请输入租户编码（字母或数字，如 acme）"
      />
    </el-form-item>
    <el-form-item label="租户名称" prop="name">
      <el-input
        v-model="newFormInline.name"
        clearable
        placeholder="请输入租户名称"
      />
    </el-form-item>
    <el-form-item label="联系人" prop="contactName">
      <el-input
        v-model="newFormInline.contactName"
        clearable
        placeholder="请输入联系人姓名"
      />
    </el-form-item>
    <el-form-item label="联系电话" prop="contactPhone">
      <el-input
        v-model="newFormInline.contactPhone"
        clearable
        placeholder="请输入联系电话"
      />
    </el-form-item>
    <el-form-item class="full-field" label="状态" prop="status">
      <el-radio-group
        v-model="newFormInline.status"
        :disabled="Boolean(newFormInline.isPlatform)"
      >
        <el-radio :value="1">启用</el-radio>
        <el-radio :value="2">停用</el-radio>
      </el-radio-group>
    </el-form-item>
    <el-form-item class="full-field" label="备注" prop="remark">
      <el-input
        v-model="newFormInline.remark"
        type="textarea"
        :rows="2"
        clearable
        placeholder="请输入备注"
      />
    </el-form-item>

    <template v-if="!isEdit">
      <h3>初始管理员</h3>
      <el-form-item class="full-field" label="绑定方式" prop="adminMode">
        <el-radio-group
          v-model="newFormInline.adminMode"
          @change="val => handleAdminModeChange(val as 'create' | 'existing')"
        >
          <el-radio value="create">新建管理员账号</el-radio>
          <el-radio value="existing">绑定已有用户</el-radio>
        </el-radio-group>
      </el-form-item>

      <template v-if="newFormInline.adminMode === 'create'">
        <el-form-item label="管理员账号" prop="adminUsername">
          <el-input
            v-model="newFormInline.adminUsername"
            clearable
            placeholder="请输入未使用的管理员账号"
          />
        </el-form-item>
        <el-form-item label="初始密码" prop="adminPassword">
          <el-input
            v-model="newFormInline.adminPassword"
            type="password"
            show-password
            clearable
            placeholder="请输入6-64位初始密码"
          />
        </el-form-item>
      </template>

      <el-form-item class="full-field" v-else label="选择用户" prop="adminUserId">
        <el-select
          v-model="newFormInline.adminUserId"
          filterable
          remote
          clearable
          reserve-keyword
          :remote-method="searchUsers"
          :loading="userLoading"
          placeholder="输入用户名搜索并选择已有用户"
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
    </template>
  </el-form>
</template>
