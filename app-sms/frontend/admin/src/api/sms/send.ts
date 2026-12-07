import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface SmsSendPayload {
  templateCode: string;
  phone: string;
  variables?: Record<string, string>;
}

export interface SmsBatchSendPayload {
  templateCode: string;
  phones: string[];
  variables?: Record<string, string>;
}

class SmsSendAPI {
  send = (data: SmsSendPayload) => {
    return http.request<Result>("post", "/api/v1/sms/send", { data });
  };

  batchSend = (data: SmsBatchSendPayload) => {
    return http.request<Result>("post", "/api/v1/sms/send/batch", { data });
  };
}

export const smsSendAPI = new SmsSendAPI();
