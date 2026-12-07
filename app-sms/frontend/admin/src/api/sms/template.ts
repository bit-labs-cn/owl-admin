import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface SmsTemplateRow {
  id: string;
  name: string;
  code: string;
  content: string;
  variables: string;
  providerTplMap: string;
  category: string;
  status: string;
  channelId: string | null;
  remark: string;
}

export interface SmsTemplateFormPayload {
  id?: string;
  name: string;
  code: string;
  content: string;
  providerTplMap: string;
  category: string;
  status: string;
  channelId?: string | null;
  remark: string;
}

class SmsTemplateAPI {
  list = (data?: object) => {
    return http.request<ResultTable>("post", "/api/v1/sms/templates/list", { data: data ?? {} }, { silentMessage: true });
  };

  create = (data: SmsTemplateFormPayload) => {
    return http.request<Result>("post", "/api/v1/sms/templates", { data });
  };

  update = (id: string | number, data: SmsTemplateFormPayload) => {
    return http.request<Result>("put", `/api/v1/sms/templates/${id}`, { data });
  };

  remove = (id: string | number) => {
    return http.request<Result>("delete", `/api/v1/sms/templates/${id}`);
  };

  detail = (id: string | number) => {
    return http.request<Result>("get", `/api/v1/sms/templates/${id}`);
  };
}

export const smsTemplateAPI = new SmsTemplateAPI();
