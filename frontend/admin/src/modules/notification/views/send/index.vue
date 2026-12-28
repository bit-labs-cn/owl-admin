<script setup lang="ts">
import PreviewIcon from "@iconify-icons/ri/eye-line";
import TimeIcon from "@iconify-icons/ri/time-line";
import ChannelIcon from "@iconify-icons/ri/send-plane-line";
import Article from "@iconify-icons/ri/article-line";
import Recipients from "@iconify-icons/ri/group-line";
import { computed, h, ref } from "vue";
import { message, useDialog } from "@bit-labs.cn/owl-ui/ui";
import { channelOptions, labelOf } from "../../labels";
import { ChannelInApp, ChannelSMS, ChannelWeCom, KindTodo } from "../../constants";
import { NOTIFY_PERMS } from "../../../../permissions";
import RichTextEditor from "../../components/RichTextEditor.vue";
import PreviewPanel from "./PreviewPanel.vue";
import RecipientPicker from "./RecipientPicker.vue";
import {
  delayPresets,
  useManualSend,
  type AudienceMode,
  type AudienceOption
} from "./useManualSend";

const dialogService = useDialog();

defineOptions({ name: "NotifySend" });

const {
  formRef,
  form,
  rules,
  kind,
  typeChannels,
  effectiveChannels,
  updateChannels,
  estimate,
  estimateLoading,
  estimateError,
  sending,
  recipients,
  typeOptions,
  channelCapabilities,
  audience,
  audienceMode,
  recipientLabel,
  applyTargets,
  removeExternal,
  audienceCount,
  applyDelay,
  applyTomorrowMorning,
  disablePastDate,
  reset,
  submit
} = useManualSend();

const isTodo = computed(() => kind.value === KindTodo);
const isScheduled = computed(() => form.sendMode === "scheduled");
const selectedTypeName = computed(
  () => typeOptions.value.find(item => item.code === form.typeCode)?.name
);

const audienceModes: { value: AudienceMode; label: string }[] = [
  { value: "user", label: "指定用户" },
  { value: "role", label: "按角色" },
  { value: "dept", label: "按部门" },
  { value: "group", label: "按用户组" }
];

const channelRows = computed(() => channelCapabilities.value);

const totalText = computed(() => estimate.value.total.toLocaleString("zh-CN"));

const lockedChannels = computed(() => new Set(typeChannels.value));

const includesInbox = computed(() =>
  !effectiveChannels.value.length || effectiveChannels.value.includes(ChannelInApp)
);
const unavailable = computed(() =>
  channelRows.value
    .filter(item => effectiveChannels.value.includes(item.value) && !item.connected)
    .map(item => item.label)
    .join("、")
);
const audienceHintText = computed(() => {
  if (estimateError.value) return estimateError.value;
  if (estimateLoading.value) return "";
  if (form.externals.some(item => !item.email && item.phone))
    return "未填邮箱的外部人员将被跳过";
  if (audienceCount() > 0 && !estimate.value.total) return "没有匹配的有效接收人";
  return "";
});

interface AudienceChip {
  key: string;
  label: string;
  remove: () => void;
}

function flattenDepts(nodes: AudienceOption[], out: AudienceOption[] = []) {
  for (const node of nodes) {
    out.push(node);
    if (node.children?.length) flattenDepts(node.children, out);
  }
  return out;
}

const deptFlat = computed(() => flattenDepts(audience.depts));

/** 接收人目标：站内用户 + 外部人员，显示在选择框里。 */
const targetChips = computed<AudienceChip[]>(() => {
  const chips: AudienceChip[] = [];

  for (const id of form.userIds) {
    chips.push({
      key: `user-${id}`,
      label: recipientLabel(id),
      remove: () => {
        form.userIds = form.userIds.filter(item => item !== id);
      }
    });
  }

  form.externals.forEach((item, index) => {
    if (!item.email && !item.phone) return;
    chips.push({
      key: `external-${index}`,
      label: `外部：${item.name || item.email || item.phone}`,
      remove: () => removeExternal(index)
    });
  });

  return chips;
});

/** 圈选条件：角色、部门、用户组，显示在汇总区。 */
const conditionChips = computed<AudienceChip[]>(() => {
  const chips: AudienceChip[] = [];

  for (const id of form.roleIds) {
    const name = audience.roles.find(item => item.id === id)?.name;
    chips.push({
      key: `role-${id}`,
      label: `角色：${name || `未知角色(${id})`}`,
      remove: () => {
        form.roleIds = form.roleIds.filter(item => item !== id);
      }
    });
  }

  for (const id of form.deptIds) {
    const name = deptFlat.value.find(item => item.id === id)?.name;
    chips.push({
      key: `dept-${id}`,
      label: `部门：${name || `未知部门(${id})`}`,
      remove: () => {
        form.deptIds = form.deptIds.filter(item => item !== id);
      }
    });
  }

  if (form.deptIds.length > 0 && form.includeDeptChild) {
    chips.push({
      key: "dept-child",
      label: "含下级部门",
      remove: () => {
        form.includeDeptChild = false;
      }
    });
  }

  for (const id of form.groupIds) {
    const name = audience.groups.find(item => item.id === id)?.name;
    chips.push({
      key: `group-${id}`,
      label: `用户组：${name || `未知用户组(${id})`}`,
      remove: () => {
        form.groupIds = form.groupIds.filter(item => item !== id);
      }
    });
  }

  return chips;
});

/** 定时发送时间离现在多久，帮人确认自己选的是不是想要的那一刻。 */
const planHint = computed(() => {
  if (!form.planAt) return "";
  const target = new Date(form.planAt.replace(" ", "T")).getTime();
  if (Number.isNaN(target)) return "";
  const diff = target - Date.now();
  if (diff <= 0) return "这个时间已经过去了，请重新选择";
  const minutes = Math.round(diff / 60000);
  if (minutes < 60) return `将在约 ${minutes} 分钟后发送`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `将在约 ${hours} 小时后发送`;
  return `将在约 ${Math.round(hours / 24)} 天后发送`;
});

const recipientPickerRef = ref();

/**
 * 接收人选择走弹窗：弹窗里能筛选、翻页勾选、导入外部人员，一套动作拿到最终目标。
 * 弹窗自己不做发送，确认后把选择结果回填到表单。
 */
function openRecipientPicker() {
  dialogService.open({
    title: "选择接收人",
    width: "960px",
    draggable: true,
    closeOnClickModal: false,
    closeOnPressEscape: false,
    alignCenter: true,
    appendToBody: true,
    props: {
      selectedUserIds: form.userIds,
      externals: form.externals,
      depts: audience.depts,
      knownUsers: recipients.value
    },
    contentRenderer: ({ options }) =>
      h(RecipientPicker, {
        ref: recipientPickerRef,
        selectedUserIds: options.props.selectedUserIds,
        externals: options.props.externals,
        depts: options.props.depts,
        knownUsers: options.props.knownUsers
      }),
    beforeSure: done => {
      const picker = recipientPickerRef.value;
      const error = picker?.validate?.() ?? "";
      if (error) {
        message(error, { type: "warning" });
        return;
      }
      applyTargets(picker.getSelection());
      done();
    }
  });
}
</script>

<template>
  <div class="owl-sticky-page">
    <header class="owl-page-heading">
      <div class="owl-page-intro">
        <h2>发送通知</h2>
      </div>
    </header>
    <div class="workbench-grid">
      <section class="stack">
        <el-card shadow="never" class="panel">
          <template #header>
            <div class="panel-head">
              <div class="panel-title">
                <span class="panel-icon"
                  ><IconifyIconOffline :icon="Recipients" width="18" /></span
                >接收范围
              </div>
              <span v-if="audienceCount() && !estimateLoading && !estimateError" class="hint" title="按有效账号去重，排除停用账号">
                站内 {{ estimate.userCount }} · 外部 {{ estimate.externalCount }}
              </span>
            </div>
          </template>

          <div class="audience-toolbar">
            <div class="mode-tabs">
              <button
                v-for="item in audienceModes"
                :key="item.value"
                type="button"
                class="mode-tab"
                :aria-pressed="audienceMode === item.value"
                :class="{ 'is-active': audienceMode === item.value }"
                @click="audienceMode = item.value"
              >
                {{ item.label }}
              </button>
            </div>
            <OwlButton
              intent="members"
              v-if="audienceMode === 'user'"
              @click="openRecipientPicker"
            >
              选择接收人
            </OwlButton>
          </div>
          <div v-if="audienceMode !== 'user'" class="audience-body">
            <template v-if="audienceMode === 'role'">
              <el-select
                v-model="form.roleIds"
                multiple
                filterable
                collapse-tags
                class="w-full"
                placeholder="选择角色"
              >
                <el-option
                  v-for="item in audience.roles"
                  :key="item.id"
                  :label="item.name"
                  :value="item.id"
                  :disabled="item.disabled"
                />
              </el-select>
            </template>

            <template v-else-if="audienceMode === 'dept'">
              <el-tree-select
                v-model="form.deptIds"
                :data="audience.depts"
                node-key="id"
                multiple
                show-checkbox
                check-strictly
                collapse-tags
                collapse-tags-tooltip
                :props="{
                  label: 'name',
                  children: 'children',
                  disabled: 'disabled'
                }"
                class="w-full"
                placeholder="选择部门"
              />
              <el-checkbox v-model="form.includeDeptChild" class="include-child"
                >同时发送给下级部门</el-checkbox
              >
            </template>

            <template v-else-if="audienceMode === 'group'">
              <el-select
                v-model="form.groupIds"
                multiple
                filterable
                collapse-tags
                class="w-full"
                placeholder="选择用户组"
              >
                <el-option
                  v-for="item in audience.groups"
                  :key="item.id"
                  :label="item.name"
                  :value="item.id"
                  :disabled="item.disabled"
                />
              </el-select>
            </template>
          </div>

          <div v-if="targetChips.length || conditionChips.length" class="chips picker-chips">
            <span v-for="chip in [...targetChips, ...conditionChips]" :key="chip.key" class="chip">
              {{ chip.label }}
              <button type="button" :aria-label="'移除' + chip.label" @click="chip.remove()">×</button>
            </span>
          </div>
          <p v-if="audienceHintText" class="form-note" role="status">{{ audienceHintText }}</p>
        </el-card>

        <el-card shadow="never" class="panel">
          <template #header>
            <div class="panel-head">
              <div class="panel-title">
                <span class="panel-icon"
                  ><IconifyIconOffline :icon="Article" width="18" /></span
                >通知内容
              </div>
            </div>
          </template>

          <el-form
            label-position="top"
            ref="formRef"
            :model="form"
            :rules="rules"
            class="content-form"
          >
            <el-form-item label="消息类型" prop="typeCode">
              <el-select
                v-model="form.typeCode"
                clearable
                filterable
                placeholder="不选则按普通通知发送"
                class="w-full"
              >
                <el-option
                  v-for="item in typeOptions"
                  :key="item.code"
                  :label="item.name"
                  :value="item.code"
                >
                  <span>{{ item.name }}</span>
                  <span v-if="item.kind === KindTodo" class="option-side"
                    >待办</span
                  >
                  <span
                    v-else-if="item.defaultChannels.length > 0"
                    class="option-side"
                  >
                    {{
                      item.defaultChannels
                        .map(code => labelOf(channelOptions, code))
                        .join("、")
                    }}
                  </span>
                </el-option>
              </el-select>
              <p v-if="form.typeCode" class="form-note">使用本次填写的正文，不套用模板。</p>
            </el-form-item>

            <el-form-item label="标题" prop="title">
              <el-input
                v-model="form.title"
                maxlength="255"
                show-word-limit
                clearable
                placeholder="通知标题"
              />
            </el-form-item>

            <el-form-item label="正文" prop="content">
              <RichTextEditor v-model="form.content" :height="320" />
              <p v-if="effectiveChannels.some(code => [ChannelWeCom, ChannelSMS].includes(code))" class="form-note">
                企业微信和短信仅发送纯文本。
              </p>
            </el-form-item>

            <el-form-item label="跳转链接" prop="link">
              <el-input
                v-model="form.link"
                clearable
                placeholder="例如 /system/notify/inbox/index"
              />
            </el-form-item>

            <el-form-item v-if="isTodo" label="截止时间" prop="dueAt">
              <el-date-picker
                v-model="form.dueAt"
                type="datetime"
                value-format="YYYY-MM-DD HH:mm:ss"
                placeholder="选择截止时间"
                class="w-full"
              />
            </el-form-item>
          </el-form>
        </el-card>
      </section>

      <aside class="stack">
        <el-card shadow="never" class="panel">
          <template #header>
            <div class="panel-head">
              <div class="panel-title">
                <span class="panel-icon"
                  ><IconifyIconOffline :icon="ChannelIcon" width="18" /></span
                >发送渠道
              </div>
              <span class="hint" v-if="!effectiveChannels.length">默认站内信</span>
            </div>
          </template>

          <el-checkbox-group
            :model-value="effectiveChannels"
            class="channel-list"
            @update:model-value="updateChannels"
          >
            <el-checkbox
              v-for="item in channelRows"
              :key="item.value"
              :value="item.value"
              :disabled="lockedChannels.has(item.value)"
              class="channel"
              :class="{ 'is-selected': effectiveChannels.includes(item.value) }"
              :title="item.desc"
              :aria-description="item.desc"
            >
              <span class="channel-main">
                <span class="channel-name">{{ item.label }}</span>
              </span>
              <span
                v-if="lockedChannels.has(item.value)"
                class="channel-tag is-locked"
                >类型默认</span
              >
              <span
                v-else-if="!item.connected"
                class="channel-tag is-muted"
                >{{ item.tag }}</span
              >
            </el-checkbox>
          </el-checkbox-group>

          <p v-if="unavailable" class="channel-warning" role="status">
            {{ unavailable }}不可用，发送时将跳过。
          </p>
        </el-card>

        <el-card shadow="never" class="panel">
          <template #header>
            <div class="panel-head">
              <div class="panel-title">
                <span class="panel-icon"
                  ><IconifyIconOffline :icon="TimeIcon" width="18" /></span
                >发送时间
              </div>
            </div>
          </template>

          <el-radio-group v-model="form.sendMode" class="radio-row">
            <el-radio value="now" border class="radio-card">
              <strong>立即发送</strong>
            </el-radio>
            <el-radio value="scheduled" border class="radio-card">
              <strong>定时发送</strong>
            </el-radio>
          </el-radio-group>

          <div v-if="isScheduled" class="plan-box">
            <el-date-picker
              v-model="form.planAt"
              type="datetime"
              value-format="YYYY-MM-DD HH:mm:ss"
              placeholder="选择日期和时间"
              :disabled-date="disablePastDate"
              class="w-full"
            />
            <div class="preset-row">
              <OwlButton
                intent="time"
                v-for="item in delayPresets"
                :key="item.minutes"
                link
                type="primary"
                size="small"
                @click="applyDelay(item.minutes)"
              >
                {{ item.label }}
              </OwlButton>
              <OwlButton
                intent="time"
                link
                type="primary"
                size="small"
                @click="applyTomorrowMorning"
                >明天 9:00</OwlButton
              >
            </div>
            <p v-if="planHint" class="form-note">{{ planHint }}</p>
            <p v-if="conditionChips.length" class="form-note">按发送时的组织成员名单投递。</p>
          </div>
        </el-card>

        <el-card shadow="never" class="panel">
          <template #header>
            <div class="panel-head">
              <div class="panel-title">
                <span class="panel-icon"
                  ><IconifyIconOffline :icon="PreviewIcon" width="18" /></span
                >实时预览
              </div>
            </div>
          </template>
          <PreviewPanel
            :form="form"
            :channels="effectiveChannels"
            :kind="kind"
            :type-name="selectedTypeName"
            :recipient-count="estimate.total"
          />
        </el-card>
      </aside>
    </div>

    <footer class="send-footer">
      <div class="footer-left">
        <span v-if="!estimateError" aria-live="polite">
          {{ estimateLoading ? "正在估算…" : `预计接收 ${totalText} 人` }}
        </span>
        <span v-if="isScheduled && form.planAt">{{ form.planAt }}</span>
        <span v-if="includesInbox" class="send-warning">站内信送达后不可撤回</span>
      </div>
      <div class="footer-actions">
        <OwlButton intent="clear" text :disabled="sending" @click="reset">清空</OwlButton>
        <Perms :value="NOTIFY_PERMS.send.send">
          <OwlButton
            :intent="isScheduled ? 'schedule' : 'send'"
            type="primary"
            :loading="sending"
            @click="submit"
          >
            {{ isScheduled ? "定时发送" : "立即发送" }}
          </OwlButton>
        </Perms>
      </div>
    </footer>
  </div>
</template>

<style lang="scss" scoped>
.workbench-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.65fr) minmax(340px, 0.75fr);
  gap: 16px;
  align-items: start;
}

.stack {
  display: grid;
  gap: 16px;
  min-width: 0;
}

.panel {
  border-color: var(--owl-border-color, rgba(0, 0, 0, 0.06));

  :deep(.el-card__header) {
    padding: 14px 18px;
  }

  :deep(.el-card__body) {
    padding: 18px;
  }
}

.panel-head {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  justify-content: space-between;
}

.panel-title {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 15px;
  font-weight: 700;
  color: var(--el-text-color-primary);
}

.panel-icon {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  font-size: 13px;
  font-weight: 700;
}

.hint {
  display: inline-flex;
  align-items: center;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.audience-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.mode-tabs {
  display: flex;
  gap: 6px;
  width: max-content;
  max-width: 100%;
  padding: 4px;
  overflow: auto;
  border-radius: 9px;
  background: var(--el-fill-color-light);
}

.mode-tab {
  height: 32px;
  padding: 0 14px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--el-text-color-regular);
  font-size: 13px;
  white-space: nowrap;
  cursor: pointer;
  transition: all 0.15s ease;

  &:hover {
    color: var(--el-color-primary);
  }

  &.is-active {
    background: var(--el-bg-color);
    color: var(--el-color-primary);
    font-weight: 700;
    box-shadow: 0 1px 4px rgba(16, 24, 40, 0.1);
  }
}

.audience-body {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.include-child {
  margin-left: 0;
}

.picker-chips {
  margin-top: 10px;
  max-height: 96px;
  overflow-y: auto;
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: 10px;
}

.chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 9px;
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: 999px;
  background: var(--el-bg-color);
  color: var(--el-text-color-regular);
  font-size: 12px;

  button {
    padding: 0;
    border: 0;
    background: none;
    color: var(--el-text-color-secondary);
    font-size: 13px;
    line-height: 1;
    cursor: pointer;

    &:hover {
      color: var(--el-color-danger);
    }
  }
}

.content-form {
  :deep(.el-form-item) {
    margin-bottom: 18px;
  }

  :deep(.el-form-item__label) {
    color: var(--el-text-color-primary);
    font-weight: 600;
  }
}

.form-note {
  margin: 6px 0 0;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.5;
}

.option-side {
  float: right;
  margin-left: 12px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.channel-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 172px), 1fr));
  gap: 8px;
}

.channel {
  display: flex;
  align-items: center;
  width: 100%;
  height: auto;
  margin-right: 0;
  padding: 9px 10px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 9px;
  transition: all 0.15s ease;

  &:hover {
    border-color: var(--el-color-primary-light-5);
  }

  // 类型自带的渠道勾选框被禁用，但要看起来是「已锁定」而不是「不可用」
  &.is-disabled, &.is-selected {
    border-color: var(--el-color-primary-light-8);
    background: var(--el-color-primary-light-9);

    &:hover {
      border-color: var(--el-color-primary-light-8);
    }

    .channel-name {
      color: var(--el-text-color-primary);
    }
  }

  :deep(.el-checkbox__input) {
    margin-top: 0;
  }

  :deep(.el-checkbox__label) {
    display: flex;
    flex: 1;
    align-items: flex-start;
    gap: 8px;
    min-width: 0;
    padding-left: 10px;
    white-space: normal;
  }
}

.channel-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.channel-name {
  color: var(--el-text-color-primary);
  font-size: 13px;
  font-weight: 600;
}

.channel-warning, .send-warning {
  color: var(--el-color-warning);
  font-size: var(--owl-text-sm);
}
.channel-warning { margin-top: 10px; }

.channel-tag {
  flex: 0 0 auto;
  padding: 2px 7px;
  border-radius: 5px;
  background: var(--el-color-success-light-9);
  color: var(--el-color-success);
  font-size: 11px;
  white-space: nowrap;

  &.is-locked {
    background: var(--el-color-primary-light-8);
    color: var(--el-color-primary);
  }

  &.is-muted {
    background: var(--el-fill-color-light);
    color: var(--el-text-color-secondary);
  }
}

.radio-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 9px;
  margin-bottom: 0;
}

.radio-card {
  height: auto;
  margin-right: 0;
  padding: 11px 12px;
  align-items: flex-start;

  :deep(.el-radio__label) {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 13px;
    line-height: 1.4;
  }

  strong {
    font-size: 13px;
    font-weight: 600;
  }

}

.plan-box {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 12px;
}

.preset-row {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

// 发送条固定贴住视口底部，不随内容滚动。
.send-footer {
  position: sticky;
  bottom: 8px;
  z-index: 10;
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  padding: 14px 20px;
  margin-top: 12px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 14px;
  background: var(--el-bg-color);
  box-shadow: 0 -4px 20px rgb(0 0 0 / 5%);
}

.footer-left {
  display: flex;
  flex-wrap: wrap;
  gap: 22px;
  color: var(--el-text-color-secondary);
  font-size: 12px;

  b {
    color: var(--el-text-color-primary);
  }
}

.footer-actions {
  display: flex;
  gap: 9px;
}

@media (max-width: 1180px) {
  .workbench-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 700px) {
  .footer-actions {
    width: 100%;
  }

  .footer-actions :deep(.el-button) {
    flex: 1;
  }

  .mode-tabs { width: 100%; }
  .mode-tab { flex: 1; padding-inline: 6px; }
  .audience-toolbar { gap: 8px; }
  .audience-toolbar > .el-button { width: 100%; }
  .send-footer {
    flex-direction: column;
    align-items: stretch;
  }

  .footer-left {
    justify-content: space-between;
    gap: 12px;
  }
}
</style>
