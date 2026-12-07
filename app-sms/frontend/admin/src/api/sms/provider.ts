import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface SmsProviderRow {
  id: string;
  name: string;
  code: string;
  isEnabled: boolean;
  remark: string;
  createdAt: string;
  updatedAt: string;
}

export interface SmsProviderTypeField {
  key: string;
  label: string;
  type: "text" | "password" | "url";
  required: boolean;
  placeholder?: string;
  default?: string;
  hint?: string;
}

export interface SmsProviderTypeInfo {
  code: string;
  name: string;
  fields: SmsProviderTypeField[];
}

export interface SmsProviderDetail {
  id: string;
  name: string;
  code: string;
  config: Record<string, string>;
  isEnabled: boolean;
  remark: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface SmsProviderFormPayload {
  id?: string;
  name: string;
  code: string;
  configJson: string;
  isEnabled: boolean;
  remark: string;
}

class SmsProviderAPI {
  listTypes = () => {
    return http.request<{ list: SmsProviderTypeInfo[] }>(
      "get",
      "/api/v1/sms/providers/types",
      undefined,
      { silentMessage: true }
    );
  };

  list = (data?: object) => {
    return http.request<ResultTable>("post", "/api/v1/sms/providers/list", { data: data ?? {} }, { silentMessage: true });
  };

  create = (data: SmsProviderFormPayload) => {
    return http.request<Result>("post", "/api/v1/sms/providers", { data });
  };

  update = (id: string | number, data: SmsProviderFormPayload) => {
    return http.request<Result>("put", `/api/v1/sms/providers/${id}`, { data });
  };

  remove = (id: string | number) => {
    return http.request<Result>("delete", `/api/v1/sms/providers/${id}`);
  };

  detail = (id: string | number) => {
    return http.request<Result>("get", `/api/v1/sms/providers/${id}`, undefined, { silentMessage: true });
  };
}

export const smsProviderAPI = new SmsProviderAPI();
