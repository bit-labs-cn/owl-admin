<script setup lang="ts">
import { SMS_PERMS } from "../../permissions";
import { computed } from "vue";
import { useSmsSend } from "./useSmsSend";

defineOptions({ name: "SmsSend" });

const {
  sendMode,
  sending,
  templates,
  phonesText,
  groupOptions,
  groupLoading,
  groupPreview,
  lastResult,
  form,
  selectedTemplate,
  varFields,
  onTemplateChange,
  onSend,
  onClear
} = useSmsSend();

const sendButtonLabel = computed(() => {
  if (sendMode.value === "single") return "发送短信";
  if (sendMode.value === "batch") return "批量发送";
  return "用户组发送";
});
</script>

<template>
  <div class="main">
    <header class="owl-page-heading">
      <div class="owl-page-intro">
        <h2>发送短信</h2>
      </div>
    </header>
    <div class="owl-card-grid">
      <el-card shadow="never">
        <template #header>
          <span class="font-bold">短信内容</span>
        </template>
        <el-form label-position="top" :model="form" class="max-w-[720px]">
          <el-form-item label="发送方式">
            <el-radio-group v-model="sendMode">
              <el-radio value="single">单条发送</el-radio>
              <el-radio value="batch">批量发送</el-radio>
              <el-radio v-perms="SMS_PERMS.groupUsers" value="group"
                >用户组发送</el-radio
              >
            </el-radio-group>
          </el-form-item>
          <el-form-item label="短信模板">
            <el-select
              v-model="form.templateCode"
              placeholder="请选择模板"
              class="w-full"
              filterable
              @change="onTemplateChange"
            >
              <el-option
                v-for="t in templates"
                :key="t.code"
                :label="`${t.name} (${t.code})`"
                :value="t.code"
              />
            </el-select>
          </el-form-item>
          <el-form-item v-if="selectedTemplate" label="模板内容">
            <div class="p-2 bg-gray-50 rounded text-sm text-gray-600">
              {{ selectedTemplate.content }}
            </div>
          </el-form-item>

          <el-form-item v-if="sendMode === 'single'" label="手机号" prop="phone">
            <el-input v-model="form.phone" placeholder="如：13800138000" />
          </el-form-item>

          <el-form-item
            v-else-if="sendMode === 'batch'"
            label="手机号"
            prop="phones"
          >
            <el-input
              v-model="phonesText"
              type="textarea"
              :rows="4"
              placeholder="每行一个手机号，最多 100 个"
            />
          </el-form-item>

          <template v-else>
            <el-form-item label="用户组" prop="groupId">
              <el-select
                v-model="form.groupId"
                class="w-full"
                filterable
                clearable
                :loading="groupLoading"
                placeholder="请选择用户组"
              >
                <el-option
                  v-for="g in groupOptions"
                  :key="g.id"
                  :label="g.name"
                  :value="g.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item v-if="groupPreview" label="发送预览">
              <div class="w-full text-sm space-y-2">
                <div class="text-gray-600">
                  组内共 <b>{{ groupPreview.totalUsers }}</b> 人
                  <template v-if="!groupPreview.isComplete"
                    >（预期
                    {{ groupPreview.expectedTotal }} 人，未取全）</template
                  >
                  ，有效手机号
                  <b class="text-primary">{{
                    groupPreview.validPhones.length
                  }}</b>
                  个
                </div>
                <el-alert
                  v-if="!groupPreview.isComplete"
                  type="error"
                  :closable="false"
                  show-icon
                  :title="
                    groupPreview.truncatedReason ||
                    '用户组成员列表未取全，发送前请确认'
                  "
                />
                <el-alert
                  v-if="groupPreview.noPhoneUsers.length"
                  type="warning"
                  :closable="false"
                  show-icon
                >
                  <template #title>
                    {{ groupPreview.noPhoneUsers.length }}
                    人无有效手机号，将跳过发送
                  </template>
                  <template #default>
                    <div class="text-xs mt-1 text-gray-500">
                      {{ groupPreview.noPhoneUsers.map(u => u.label).join("、") }}
                    </div>
                  </template>
                </el-alert>
                <el-input
                  v-if="groupPreview.validPhones.length"
                  :model-value="groupPreview.validPhones.join('\n')"
                  type="textarea"
                  :rows="4"
                  readonly
                  placeholder="将发送至以下号码"
                />
              </div>
            </el-form-item>
          </template>

          <el-form-item v-if="varFields.length > 0" label="模板变量">
            <div class="w-full space-y-2">
              <div
                v-for="key in varFields"
                :key="key"
                class="flex items-center gap-2"
              >
                <span class="text-sm text-gray-500 w-24">{{ key }}</span>
                <el-input
                  v-model="form.variables[key]"
                  :placeholder="'请输入' + key"
                  class="flex-1"
                />
              </div>
            </div>
          </el-form-item>
          <el-form-item>
            <OwlButton
              intent="send"
              type="primary"
              :loading="sending"
              :disabled="sendMode === 'group' && groupLoading"
              v-perms="
                sendMode === 'single'
                  ? SMS_PERMS.send.send
                  : SMS_PERMS.send.batchSend
              "
              :key="sendMode"
              @click="onSend"
            >
              {{ sendButtonLabel }}
            </OwlButton>
            <OwlButton intent="clear" @click="onClear">清空</OwlButton>
          </el-form-item>
        </el-form>
      </el-card>

      <el-card shadow="never">
        <template #header>
          <span class="font-bold">发送结果</span>
        </template>
        <div v-if="lastResult" class="p-2 space-y-3">
          <el-alert
            :type="
              lastResult.alertType ?? (lastResult.success ? 'success' : 'error')
            "
            :closable="false"
            show-icon
          >
            <template #title>{{ lastResult.msg }}</template>
            <template v-if="lastResult.data" #default>
              <div class="text-sm mt-1">
                <span>消息 ID: {{ lastResult.data.id }}</span>
                <span class="ml-4">状态: {{ lastResult.data.status }}</span>
                <span class="ml-4"
                  >服务商: {{ lastResult.data.providerCode }}</span
                >
              </div>
            </template>
          </el-alert>
          <div
            v-if="lastResult.batchSummary?.abnormalItems?.length"
            class="text-xs border rounded p-2 space-y-1 bg-gray-50"
          >
            <div class="font-medium text-gray-700">异常 / 待核对明细：</div>
            <div
              v-for="item in lastResult.batchSummary.abnormalItems"
              :key="`${item.index}-${item.phone}`"
              class="flex gap-2 text-gray-600"
            >
              <span>#{{ item.index + 1 }}</span>
              <span class="font-mono">{{ item.phone }}</span>
              <span>[{{ item.status }}]</span>
              <span class="text-red-600">{{
                item.errorMsg || "发送未受理"
              }}</span>
            </div>
          </div>
        </div>
        <el-empty v-else description="暂无发送记录" />
      </el-card>
    </div>
  </div>
</template>
