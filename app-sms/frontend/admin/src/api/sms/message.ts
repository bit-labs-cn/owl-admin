import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface SmsMessageRow {
  id: string | number;
  batchNo: string;
  phone: string;
  templateCode: string;
  finalContent: string;
  providerCode: string;
  providerMsgId?: string;
  status: string;
  errorMsg: string;
  cost: number;
  retryCount?: number;
  sentAt: string;
  createdAt: string;
  ip?: string;
}

class SmsMessageAPI {
  list = (data?: object) => {
    return http.request<ResultTable>("post", "/api/v1/sms/messages/list", { data: data ?? {} }, { silentMessage: true });
  };

  detail = (id: string | number) => {
    return http.request<Result>("get", `/api/v1/sms/messages/${id}`);
  };

  remove = (id: string | number) => {
    return http.request<Result>("delete", `/api/v1/sms/messages/${id}`);
  };

  resend = (id: string | number) => {
    return http.request<Result>("post", `/api/v1/sms/messages/${id}/resend`);
  };
}

export const smsMessageAPI = new SmsMessageAPI();
