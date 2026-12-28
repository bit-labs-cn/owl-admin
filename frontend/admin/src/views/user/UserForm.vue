<script setup lang="ts">
import Shield from "@iconify-icons/ri/shield-keyhole-line";
import Profile from "@iconify-icons/ri/contacts-line";
import Account from "@iconify-icons/ri/user-line";
import Key from "@iconify-icons/ri/lock-2-line";
import Phone from "@iconify-icons/ri/phone-line";
import Email from "@iconify-icons/ri/mail-line";
import { ref } from "vue";
import { formRules } from "./rules";
import { UserSex, UserStatus, type UserFormData } from "./types";
import { usePublicHooks } from "../hooks";
import { defaultAvatar, useRenderIcon } from "@bit-labs.cn/owl-ui/ui";

const props = withDefaults(defineProps<{ formInline: UserFormData }>(), {
  formInline: () => ({
    title: "新增",
    higherDeptOptions: [],
    parentId: 0,
    nickname: "",
    username: "",
    password: "",
    phone: "",
    email: "",
    sex: "",
    status: UserStatus.Enabled,
    avatar: "",
    remark: ""
  })
});

const sexOptions = [
  { value: UserSex.Male, label: "男" },
  { value: UserSex.Female, label: "女" }
];
const ruleFormRef = ref();
const { switchStyle } = usePublicHooks();
const newFormInline = ref(props.formInline);
const creating = props.formInline.title === "新增";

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
    class="account-form"
  >
    <section class="owl-form-section">
      <header>
        <IconifyIconOffline :icon="Shield" />
        <h3>账号与登录</h3>
        <label v-if="creating" class="account-state"
          >账号状态
          <el-switch
            aria-label="用户状态"
            v-model="newFormInline.status"
            inline-prompt
            :active-value="UserStatus.Enabled"
            :inactive-value="UserStatus.Disabled"
            active-text="启用"
            inactive-text="停用"
            :style="switchStyle"
        /></label>
      </header>
      <div class="owl-field-grid">
        <el-form-item label="登录账号" prop="username">
          <el-input
            :prefix-icon="useRenderIcon(Account)"
            v-model="newFormInline.username"
            clearable
            placeholder="请输入账号"
          /> </el-form-item
        ><el-form-item v-if="creating" label="初始密码" prop="password">
          <el-input
            type="password"
            show-password
            autocomplete="new-password"
            :prefix-icon="useRenderIcon(Key)"
            v-model="newFormInline.password"
            clearable
            placeholder="设置初始密码"
          /> </el-form-item
        ><el-form-item v-else label="头像">
          <div class="flex items-center gap-3">
            <el-image
              :src="newFormInline.avatar || defaultAvatar()"
              class="w-10 h-10 rounded-full border border-gray-200 object-cover"
              fit="cover"
            />
            <OwlButton
              intent="avatar"
              plain
              size="small"
              @click="
                newFormInline.openCropDialog?.(
                  newFormInline.avatar || '',
                  url => (newFormInline.avatar = url)
                )
              "
            >
              更换头像
            </OwlButton>
          </div>
        </el-form-item>
      </div>
    </section>
    <section class="owl-form-section">
      <header>
        <IconifyIconOffline :icon="Profile" />
        <h3>个人资料</h3>
      </header>
      <div class="owl-field-grid">
        <el-form-item label="用户昵称" prop="nickname">
          <el-input
            v-model="newFormInline.nickname"
            clearable
            placeholder="填写用户显示名称"
          />
        </el-form-item>
        <el-form-item label="归属部门">
          <el-cascader
            v-model="newFormInline.parentId"
            class="w-full"
            :options="newFormInline.higherDeptOptions"
            :props="{
              value: 'id',
              label: 'name',
              emitPath: false,
              checkStrictly: true
            }"
            clearable
            filterable
            placeholder="请选择归属部门"
          >
            <template #default="{ node, data }">
              <span>{{ data.name }}</span>
              <span v-if="!node.isLeaf"> ({{ data.children.length }}) </span>
            </template>
          </el-cascader>
        </el-form-item>
        <el-form-item label="手机号码" prop="phone">
          <el-input
            :prefix-icon="useRenderIcon(Phone)"
            v-model="newFormInline.phone"
            clearable
            placeholder="请输入手机号"
          />
        </el-form-item>
        <el-form-item label="电子邮箱" prop="email">
          <el-input
            :prefix-icon="useRenderIcon(Email)"
            v-model="newFormInline.email"
            clearable
            placeholder="请输入邮箱"
          />
        </el-form-item>
        <el-form-item label="性别">
          <el-select
            v-model="newFormInline.sex"
            placeholder="请选择用户性别"
            class="w-full"
            clearable
          >
            <el-option
              v-for="(item, index) in sexOptions"
              :key="index"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="备注">
          <el-input
            v-model="newFormInline.remark"
            placeholder="可选"
            type="textarea"
            :autosize="{ minRows: 1, maxRows: 3 }"
          />
        </el-form-item>
      </div>
    </section>
  </el-form>
</template>

<style scoped>
.account-state {
  display: inline-flex;
  align-items: center;
  margin-left: auto;
  gap: 10px;
  color: var(--el-text-color-secondary);
  font-weight: 400;
  font-size: 14px;
}
</style>
