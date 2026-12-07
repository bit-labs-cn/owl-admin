import { computed, onMounted, ref, watch } from "vue";
import { ElMessage } from "element-plus";
import { userGroupAPI, type UserGroupOption } from "../../api/admin/userGroup";
import { smsSendAPI } from "../../api/sms/send";
import { smsTemplateAPI, type SmsTemplateRow } from "../../api/sms/template";
import { pickData, pickPageList } from "../../utils/page";
import {
  buildGroupPhonePreview,
  chunkArray,
  fetchAllUsersByGroupId,
  type GroupPhonePreview
} from "../../utils/userGroupPhones";
import { defaultSendForm, type SendMode, type SmsSendForm } from "./types";

const BATCH_SIZE = 100;

export function useSmsSend() {
  const sendMode = ref<SendMode>("single");
  const sending = ref(false);
  const templates = ref<SmsTemplateRow[]>([]);
  const phonesText = ref("");
  const groupOptions = ref<UserGroupOption[]>([]);
  const groupLoading = ref(false);
  const groupPreview = ref<GroupPhonePreview | null>(null);
  const lastResult = ref<{ success?: boolean; msg?: string; data?: Record<string, unknown> } | null>(null);
  const form = ref<SmsSendForm>(defaultSendForm());

  const selectedTemplate = computed(() => templates.value.find(t => t.code === form.value.templateCode));

  const varFields = computed(() => {
    const content = selectedTemplate.value?.content;
    if (!content) return [] as string[];
    const matches = content.match(/\$\{(\w+)\}/g) ?? [];
    return matches.map(m => m.slice(2, -1));
  });

  async function loadTemplates() {
    const res = await smsTemplateAPI.list({ page: 1, pageSize: 100, status: "active" });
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
      ElMessage.error("加载用户组失败");
    } finally {
      groupLoading.value = false;
    }
  }

  async function refreshGroupPreview() {
    const groupId = form.value.groupId?.trim();
    if (!groupId) {
      groupPreview.value = null;
      return;
    }
    groupLoading.value = true;
    try {
      const users = await fetchAllUsersByGroupId(groupId);
      groupPreview.value = buildGroupPhonePreview(users);
    } catch {
      groupPreview.value = null;
      ElMessage.error("加载用户组成员失败");
    } finally {
      groupLoading.value = false;
    }
  }

  function onTemplateChange() {
    form.value.variables = {};
  }

  async function sendByPhones(phones: string[]) {
    const chunks = chunkArray(phones, BATCH_SIZE);
    let sentCount = 0;
    for (const chunk of chunks) {
      const res = await smsSendAPI.batchSend({
        templateCode: form.value.templateCode,
        phones: chunk,
        variables: form.value.variables
      });
      sentCount += chunk.length;
      if (chunks.length === 1) {
        lastResult.value = res as typeof lastResult.value;
        return;
      }
    }
    lastResult.value = {
      success: true,
      msg: `已向 ${sentCount} 个号码发起发送${chunks.length > 1 ? `（分 ${chunks.length} 批）` : ""}`
    };
  }

  async function onSend() {
    if (!form.value.templateCode) {
      ElMessage.warning("请选择模板");
      return;
    }
    sending.value = true;
    try {
      if (sendMode.value === "single") {
        if (!form.value.phone) {
          ElMessage.warning("请输入手机号");
          return;
        }
        lastResult.value = await smsSendAPI.send({
          templateCode: form.value.templateCode,
          phone: form.value.phone,
          variables: form.value.variables
        });
      } else if (sendMode.value === "batch") {
        const phones = phonesText.value
          .split("\n")
          .map(p => p.trim())
          .filter(Boolean);
        if (!phones.length) {
          ElMessage.warning("请输入手机号");
          return;
        }
        if (phones.length > BATCH_SIZE) {
          ElMessage.warning(`单次最多 ${BATCH_SIZE} 个手机号，当前 ${phones.length} 个`);
          return;
        }
        await sendByPhones(phones);
      } else {
        if (!form.value.groupId) {
          ElMessage.warning("请选择用户组");
          return;
        }
        if (!groupPreview.value) {
          await refreshGroupPreview();
        }
        const phones = groupPreview.value?.validPhones ?? [];
        if (!phones.length) {
          ElMessage.warning("该用户组内没有有效手机号的用户");
          return;
        }
        await sendByPhones(phones);
      }
    } catch (e: unknown) {
      const err = e as { message?: string };
      lastResult.value = { success: false, msg: err?.message ?? "发送失败" };
    } finally {
      sending.value = false;
    }
  }

  function onClear() {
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
    void loadTemplates();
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
