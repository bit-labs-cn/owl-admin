export const TEMPLATE_STATUS_MAP: Record<string, string> = {
  draft: "草稿",
  active: "已启用",
  disabled: "已禁用"
};

export const TEMPLATE_CATEGORY_MAP: Record<string, string> = {
  verification: "验证码",
  notification: "通知",
  marketing: "营销"
};

export function templateStatusTag(status: string) {
  return ({ draft: "info", active: "success", disabled: "danger" } as const)[status as "draft"] ?? "info";
}

/** 模板弹窗表单（providerTplMap 在提交时由 providerTplByCode 序列化） */
export interface TemplateFormData {
  id?: string;
  name: string;
  code: string;
  content: string;
  category: string;
  status: string;
  channelId: string | null;
  remark: string;
  providerTplByCode: Record<string, string>;
}

export function defaultTemplateForm(): TemplateFormData {
  return {
    name: "",
    code: "",
    content: "",
    category: "notification",
    status: "draft",
    channelId: null,
    remark: "",
    providerTplByCode: {}
  };
}
