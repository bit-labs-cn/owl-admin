import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { computed, onMounted, ref, watch } from "vue";
import { notify, confirmation } from "@bit-labs.cn/owl-ui/ui";
import { userGroupAPI, type UserGroupOption } from "../../api/admin/userGroup";
import { smsSendAPI } from "../../api/sms/send";
import { smsTemplateAPI, type SmsTemplateRow } from "../../api/sms/template";
import { pickData, pickPageList } from "../../utils/page";
import {
  buildGroupPhonePreview,
  chunkArray,
  fetchAllUsersWithMeta,
  type GroupPhonePreview
} from "../../utils/userGroupPhones";
import { defaultSendForm, type SendMode, type SmsSendForm } from "./types";

const BATCH_SIZE = 100;

export interface BatchItemResultView {
  index: number;
  phone: string;
  created: boolean;
  messageId?: string;
  status: string;
  errorCode?: string;
  errorMsg?: string;
}

export interface BatchSummaryView {
  total: number;
  created: number;
  accepted: number;
  failed: number;
  pendingCheck: number;
  abnormalItems: BatchItemResultView[];
}

export interface SendResultView {
  success?: boolean;
  alertType?: "success" | "warning" | "error";
  msg?: string;
  data?: Record<string, unknown>;
  batchSummary?: BatchSummaryView;
}

interface BackendBatchResult {
  total?: number;
  created?: number;
  accepted?: number;
  failed?: number;
  pendingCheck?: number;
  items?: BatchItemResultView[];
}

export function useSmsSend() {
  const sendMode = ref<SendMode>("single");
  const sending = ref(false);
  const templates = ref<SmsTemplateRow[]>([]);
  const phonesText = ref("");
  const groupOptions = ref<UserGroupOption[]>([]);
  const groupLoading = ref(false);
  const groupPreview = ref<GroupPhonePreview | null>(null);
  const lastResult = ref<SendResultView | null>(null);
  const form = ref<SmsSendForm>(defaultSendForm());

  const selectedTemplate = computed(() =>
    templates.value.find(t => t.code === form.value.templateCode)
  );

  const varFields = computed(() => {
    const content = selectedTemplate.value?.content;
    if (!content) return [] as string[];
    const matches = content.match(/\$\{(\w+)\}/g) ?? [];
    return matches.map(m => m.slice(2, -1));
  });

  async function loadTemplates() {
    const res = await smsTemplateAPI.list({
      page: 1,
      pageSize: 100,
      status: "active"
    });
    const { list } = pickPageList<SmsTemplateRow>(res);
    templates.value = list;
  }

  async function loadGroupOptions() {
    groupLoading.value = true;
    try {
      const res = await userGroupAPI.getOptions();
      const list = pickData<UserGroupOption[]>(res) ?? [];
      groupOptions.value = list.map(g => ({ id: String(g.id), name: g.name }));
    } catch {
      groupOptions.value = [];
      notify.error("加载用户组失败");
    } finally {
      groupLoading.value = false;
    }
  }

  let previewSequence = 0;
  let previewGroup = "";
  async function refreshGroupPreview() {
    const sequence = ++previewSequence;
    previewGroup = "";
    groupPreview.value = null;
    const groupId = form.value.groupId?.trim() ?? "";
    if (!groupId) {
      groupLoading.value = false;
      return;
    }
    groupLoading.value = true;
    try {
      const res = await fetchAllUsersWithMeta(groupId, {
        shouldContinue: () =>
          sequence === previewSequence &&
          (form.value.groupId?.trim() ?? "") === groupId
      });
      if (
        sequence !== previewSequence ||
        groupId !== (form.value.groupId?.trim() ?? "")
      )
        return;
      previewGroup = groupId;
      groupPreview.value = buildGroupPhonePreview(res.users, {
        expectedTotal: res.expectedTotal,
        isComplete: res.isComplete,
        truncatedReason: res.truncatedReason
      });
    } catch {
      if (sequence !== previewSequence) return;
      groupPreview.value = null;
      notify.error("加载用户组成员失败");
    } finally {
      if (sequence === previewSequence) groupLoading.value = false;
    }
  }

  function onTemplateChange() {
    form.value.variables = {};
  }

  async function sendByPhones(
    phones: string[],
    templateCode: string,
    variables: Record<string, string>
  ) {
    const phoneSnapshot = [...phones];
    const chunks = chunkArray(phoneSnapshot, BATCH_SIZE);
    const summary: BatchSummaryView = {
      total: phoneSnapshot.length,
      created: 0,
      accepted: 0,
      failed: 0,
      pendingCheck: 0,
      abnormalItems: []
    };

    let offset = 0;
    for (const chunk of chunks) {
      const res = await smsSendAPI.batchSend({
        templateCode,
        phones: chunk,
        variables
      });
      const payload = pickData<BackendBatchResult>(res);
      if (payload && Array.isArray(payload.items)) {
        summary.created += payload.created ?? 0;
        summary.accepted += payload.accepted ?? 0;
        summary.failed += payload.failed ?? 0;
        summary.pendingCheck += payload.pendingCheck ?? 0;
        for (const item of payload.items) {
          if (item.status !== "sent" && item.status !== "delivered") {
            summary.abnormalItems.push({
              ...item,
              index: offset + item.index
            });
          }
        }
      } else {
        const rows =
          pickData<
            Array<{
              id?: string;
              phone?: string;
              status: string;
              errorMsg?: string;
            }>
          >(res) ?? [];
        summary.created += rows.length;
        for (let i = 0; i < chunk.length; i++) {
          const row = rows[i];
          if (!row) {
            summary.failed++;
            summary.abnormalItems.push({
              index: offset + i,
              phone: chunk[i],
              created: false,
              status: "failed",
              errorMsg: "未返回建单记录"
            });
            continue;
          }
          if (row.status === "sent" || row.status === "delivered") {
            summary.accepted++;
          } else if (row.status === "unknown") {
            summary.pendingCheck++;
            summary.abnormalItems.push({
              index: offset + i,
              phone: row.phone ?? chunk[i],
              created: true,
              messageId: row.id,
              status: row.status,
              errorMsg: row.errorMsg
            });
          } else {
            summary.failed++;
            summary.abnormalItems.push({
              index: offset + i,
              phone: row.phone ?? chunk[i],
              created: true,
              messageId: row.id,
              status: row.status,
              errorMsg: row.errorMsg
            });
          }
        }
      }
      offset += chunk.length;
    }

    const allOk =
      summary.accepted === summary.total &&
      summary.failed === 0 &&
      summary.pendingCheck === 0;
    const alertType: SendResultView["alertType"] = allOk
      ? "success"
      : summary.accepted > 0 || summary.pendingCheck > 0
        ? "warning"
        : "error";

    lastResult.value = {
      success: allOk,
      alertType,
      msg: `请求 ${summary.total} 个，建单 ${summary.created} 个，已受理 ${summary.accepted} 个，待核对 ${summary.pendingCheck} 个，失败 ${summary.failed} 个`,
      batchSummary: summary
    };
  }

  async function onSend() {
    if (!form.value.templateCode) {
      notify.warning("请选择模板");
      return;
    }
    const templateCode = form.value.templateCode;
    const variables = { ...form.value.variables };

    sending.value = true;
    try {
      if (sendMode.value === "single") {
        if (!form.value.phone) {
          notify.warning("请输入手机号");
          return;
        }
        const res = await smsSendAPI.send({
          templateCode,
          phone: form.value.phone,
          variables
        });
        const msgData = pickData<Record<string, unknown>>(res);
        const unknown = msgData?.status === "unknown";
        lastResult.value = {
          ...(res as SendResultView),
          alertType: unknown
            ? "warning"
            : (res as SendResultView)?.success
              ? "success"
              : "error"
        };
      } else if (sendMode.value === "batch") {
        const phones = phonesText.value
          .split("\n")
          .map(p => p.trim())
          .filter(Boolean);
        if (!phones.length) {
          notify.warning("请输入手机号");
          return;
        }
        if (phones.length > BATCH_SIZE) {
          notify.warning(
            `单次最多 ${BATCH_SIZE} 个手机号，当前 ${phones.length} 个`
          );
          return;
        }
        await sendByPhones(phones, templateCode, variables);
      } else {
        const currentGroupId = form.value.groupId?.trim() ?? "";
        if (!currentGroupId) {
          notify.warning("请选择用户组");
          return;
        }
        if (
          groupLoading.value ||
          previewGroup !== currentGroupId ||
          !groupPreview.value
        ) {
          notify.warning("请等待所选用户组预览完成");
          return;
        }
        const previewSnapshot = groupPreview.value;
        if (!previewSnapshot.isComplete) {
          try {
            await confirmation.confirm(
              `${previewSnapshot.truncatedReason || "成员列表未取全"}，确认仅向已加载的 ${previewSnapshot.validPhones.length} 个号码发送吗？`,
              "成员列表不完整",
              {
                type: "warning",
                confirmButtonText: "继续发送",
                cancelButtonText: "取消"
              }
            );
          } catch {
            return;
          }
        }
        const phones = [...(previewSnapshot.validPhones ?? [])];
        if (!phones.length) {
          notify.warning("该用户组内没有有效手机号的用户");
          return;
        }
        await sendByPhones(phones, templateCode, variables);
      }
    } catch (e: unknown) {
      const err = e as { message?: string };
      lastResult.value = {
        success: false,
        alertType: "error",
        msg: err?.message ?? "发送失败"
      };
    } finally {
      sending.value = false;
    }
  }

  function onClear() {
    previewSequence++;
    previewGroup = "";
    groupLoading.value = false;
    form.value = defaultSendForm();
    phonesText.value = "";
    groupPreview.value = null;
    lastResult.value = null;
  }

  watch(
    () => form.value.groupId,
    () => {
      void refreshGroupPreview();
    }
  );

  watch(sendMode, mode => {
    if (mode === "group" && !groupOptions.value.length) {
      void loadGroupOptions();
    }
  });

  onMounted(() => {
    if (hasPerms(SMS_PERMS.template.list)) void loadTemplates();
  });

  return {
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
  };
}
