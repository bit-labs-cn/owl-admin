import type { SmsChannelFormPayload } from "../../api/sms/channel";

export type ChannelFormData = SmsChannelFormPayload;

export const CHANNEL_STRATEGY_MAP: Record<string, string> = {
  priority: "优先级",
  round_robin: "轮询",
  random: "随机"
};

export function defaultChannelForm(): ChannelFormData {
  return {
    name: "",
    strategy: "priority",
    providerIds: "",
    retryCount: 3,
    retryInterval: 5,
    isEnabled: true,
    remark: ""
  };
}
