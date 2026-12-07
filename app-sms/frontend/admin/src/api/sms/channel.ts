import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface SmsChannelRow {
  id: string;
  name: string;
  strategy: string;
  providerIds: string;
  retryCount: number;
  retryInterval: number;
  isEnabled: boolean;
  remark: string;
}

export interface SmsChannelFormPayload {
  id?: string;
  name: string;
  strategy: string;
  providerIds: string;
  retryCount: number;
  retryInterval: number;
  isEnabled: boolean;
  remark: string;
}

class SmsChannelAPI {
  list = (data?: object) => {
    return http.request<ResultTable>("post", "/api/v1/sms/channels/list", { data: data ?? {} }, { silentMessage: true });
  };

  create = (data: SmsChannelFormPayload) => {
    return http.request<Result>("post", "/api/v1/sms/channels", { data });
  };

  update = (id: string | number, data: SmsChannelFormPayload) => {
    return http.request<Result>("put", `/api/v1/sms/channels/${id}`, { data });
  };

  remove = (id: string | number) => {
    return http.request<Result>("delete", `/api/v1/sms/channels/${id}`);
  };

  detail = (id: string | number) => {
    return http.request<Result>("get", `/api/v1/sms/channels/${id}`);
  };
}

export const smsChannelAPI = new SmsChannelAPI();
